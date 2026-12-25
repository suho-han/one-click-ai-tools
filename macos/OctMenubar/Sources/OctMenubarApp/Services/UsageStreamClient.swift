import Darwin
import Foundation

/// Long-lived client for `oct usage --json --watch`. The Go helper emits one
/// single-line JSON snapshot per refresh and stays resident, so the menubar
/// no longer spawns a fresh `oct` every minute. Launch failures, stalls, or
/// an unexpected exit surface through `onTermination`; the view model then
/// falls back to the one-shot `fetchUsageSnapshot` path.
@MainActor
final class UsageStreamClient {
    var onSnapshot: ((UsageResponse) -> Void)?
    var onTermination: ((String) -> Void)?

    private let executableURL: URL
    private let searchedPaths: [String]
    private let arguments: [String]
    private let stallTimeout: TimeInterval
    private let environment: [String: String]

    private var process: Process?
    private var stdinPipe: Pipe?
    private var stdoutPipe: Pipe?
    private var stderrPipe: Pipe?
    private let lineBuffer = LockedLineBuffer()
    private let stderrBuffer = LockedBuffer()
    private var stallTask: Task<Void, Never>?
    private var awaitingSnapshot = false
    private var isStopping = false
    private var didReportTermination = false

    init(
        executableURL: URL,
        searchedPaths: [String] = [],
        arguments: [String] = OctCLIService.usageStreamArguments,
        stallTimeout: TimeInterval = 90,
        environment: [String: String] = ProcessInfo.processInfo.environment
    ) {
        self.executableURL = executableURL
        self.searchedPaths = searchedPaths
        self.arguments = arguments
        self.stallTimeout = stallTimeout
        var environment = environment
        environment["OCT_TELEMETRY_SOURCE"] = "menubar"
        self.environment = environment
    }

    func start() throws {
        guard FileManager.default.isExecutableFile(atPath: executableURL.path) else {
            throw OctCLIServiceError.missingExecutable(path: executableURL.path, searchedPaths: searchedPaths)
        }

        let process = Process()
        process.executableURL = executableURL
        process.arguments = arguments
        process.environment = environment

        let stdinPipe = Pipe()
        let stdoutPipe = Pipe()
        let stderrPipe = Pipe()
        process.standardInput = stdinPipe
        process.standardOutput = stdoutPipe
        process.standardError = stderrPipe

        // The line buffer is shared by reference with the pipe thread; lines
        // hop to the main actor for decoding (UsageResponse is main-actor
        // state, so it never crosses a concurrency boundary).
        let lineBuffer = self.lineBuffer
        stdoutPipe.fileHandleForReading.readabilityHandler = { [weak self] handle in
            let chunk = handle.availableData
            if chunk.isEmpty {
                handle.readabilityHandler = nil
                for line in lineBuffer.flush() {
                    Task { @MainActor [weak self] in self?.handle(line: line) }
                }
                return
            }
            for line in lineBuffer.append(chunk) {
                Task { @MainActor [weak self] in self?.handle(line: line) }
            }
        }
        let stderrBuffer = self.stderrBuffer
        stderrPipe.fileHandleForReading.readabilityHandler = { handle in
            let chunk = handle.availableData
            if chunk.isEmpty {
                handle.readabilityHandler = nil
                return
            }
            stderrBuffer.append(chunk)
        }
        process.terminationHandler = { [weak self] process in
            let status = process.terminationStatus
            Task { @MainActor [weak self] in self?.handleProcessExit(status: status) }
        }

        do {
            try process.run()
        } catch {
            stdoutPipe.fileHandleForReading.readabilityHandler = nil
            stderrPipe.fileHandleForReading.readabilityHandler = nil
            throw OctCLIServiceError.launchFailed(path: executableURL.path, underlying: error)
        }

        self.process = process
        self.stdinPipe = stdinPipe
        self.stdoutPipe = stdoutPipe
        self.stderrPipe = stderrPipe
        isStopping = false
        didReportTermination = false
        awaitingSnapshot = true
        armStallWatchdog()
    }

    /// Asks the resident helper for an immediate refresh. The request is a
    /// single stdin line so the helper can coalesce it after its current
    /// fetch without spawning anything.
    func requestRefresh() {
        guard let stdinPipe, let process, process.isRunning else { return }
        awaitingSnapshot = true
        armStallWatchdog()
        do {
            try stdinPipe.fileHandleForWriting.write(contentsOf: Data("refresh\n".utf8))
        } catch {
            reportTermination("failed to request usage refresh: \(error.localizedDescription)")
        }
    }

    func stop() {
        isStopping = true
        onSnapshot = nil
        onTermination = nil
        teardownProcess(terminate: true)
    }

    private func handle(line: String) {
        let trimmed = line.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return }
        guard let data = trimmed.data(using: .utf8),
              let response = try? JSONDecoder().decode(UsageResponse.self, from: data) else {
            // Non-JSON output still proves the helper is alive while a
            // snapshot is pending, but must not arm the watchdog while idle.
            if awaitingSnapshot {
                armStallWatchdog()
            }
            return
        }
        // A valid snapshot completes the pending refresh. Between refreshes
        // the helper is intentionally silent (`--interval 0s` plus a 60s
        // menubar timer), so the watchdog only guards requested snapshots.
        awaitingSnapshot = false
        stallTask?.cancel()
        stallTask = nil
        onSnapshot?(response)
    }

    private func armStallWatchdog() {
        stallTask?.cancel()
        stallTask = nil
        guard stallTimeout > 0, awaitingSnapshot else { return }
        let timeout = stallTimeout
        stallTask = Task { [weak self] in
            let nanoseconds = UInt64(max(timeout, 0) * 1_000_000_000)
            try? await Task.sleep(nanoseconds: nanoseconds)
            guard !Task.isCancelled else { return }
            guard let self, self.process != nil, self.awaitingSnapshot else { return }
            self.reportTermination("usage stream produced no output within \(Int(timeout))s")
        }
    }

    private func handleProcessExit(status: Int32) {
        guard process != nil else { return } // already torn down/stopped
        let wasStopping = isStopping
        let alreadyReported = didReportTermination
        let stderrTail = String(data: stderrBuffer.snapshot(), encoding: .utf8)?
            .trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
        teardownProcess(terminate: false)
        guard !wasStopping, !alreadyReported else { return }
        didReportTermination = true
        let message: String
        if stderrTail.isEmpty {
            message = "usage stream exited (status \(status))"
        } else {
            let suffix = stderrTail.count > 240 ? String(stderrTail.suffix(240)) : stderrTail
            message = "usage stream exited (status \(status)): \(suffix)"
        }
        onTermination?(message)
    }

    private func reportTermination(_ message: String) {
        guard !didReportTermination else { return }
        didReportTermination = true
        teardownProcess(terminate: true)
        onTermination?(message)
    }

    private func teardownProcess(terminate: Bool) {
        awaitingSnapshot = false
        stallTask?.cancel()
        stallTask = nil
        stdoutPipe?.fileHandleForReading.readabilityHandler = nil
        stderrPipe?.fileHandleForReading.readabilityHandler = nil
        if let stdinPipe {
            try? stdinPipe.fileHandleForWriting.close()
        }
        if let process {
            process.terminationHandler = nil
            if terminate && process.isRunning {
                process.terminate()
                Self.scheduleKill(of: process)
            }
        }
        process = nil
        stdinPipe = nil
        stdoutPipe = nil
        stderrPipe = nil
    }

    /// SIGKILLs a helper that outlives SIGTERM, so ignored terminations do not
    /// pile up. Holds the `Process` itself because `self.process` is already
    /// nil; nonisolated so the work item does not inherit the main actor.
    private nonisolated static func scheduleKill(of process: Process) {
        let killWorkItem = DispatchWorkItem {
            if process.isRunning {
                kill(process.processIdentifier, SIGKILL)
            }
        }
        DispatchQueue.global().asyncAfter(deadline: .now() + OctCLIService.exitGrace, execute: killWorkItem)
    }
}
