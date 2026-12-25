import Darwin
import XCTest

@testable import OctMenubarApp

@MainActor
final class UsageStreamClientTests: XCTestCase {
    private func writeExecutableStub(_ body: String) throws -> URL {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("oct-stream-test-\(UUID().uuidString)")
            .appendingPathExtension("sh")
        try "#!/bin/sh\n\(body)\n".write(to: url, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: url.path)
        addTeardownBlock { try? FileManager.default.removeItem(at: url) }
        return url
    }

    private static func usageLine(provider: String, used: String) -> String {
        #"{"summary":{"total":1,"ok":1,"warn":0,"error":0},"results":[{"provider":"\#(provider)","status":"ok","used":"\#(used)","unit":"percent","buckets":{"5h":"\#(used)"}}]}"#
    }

    private func waitFor(_ seconds: TimeInterval, _ condition: () -> Bool) async -> Bool {
        let deadline = Date().addingTimeInterval(seconds)
        while Date() < deadline {
            if condition() { return true }
            try? await Task.sleep(nanoseconds: 50_000_000)
        }
        return condition()
    }

    func testStreamEmitsInitialSnapshotAndRefreshesViaStdin() async throws {
        let first = Self.usageLine(provider: "codex", used: "10")
        let second = Self.usageLine(provider: "codex", used: "25")
        let stub = try writeExecutableStub("""
        echo '\(first)'
        while IFS= read -r line; do
            if [ "$line" = "refresh" ]; then
                echo '\(second)'
            fi
        done
        """)
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 5)
        var snapshots: [UsageResponse] = []
        var terminations: [String] = []
        client.onSnapshot = { snapshots.append($0) }
        client.onTermination = { terminations.append($0) }
        try client.start()
        addTeardownBlock { @MainActor in client.stop() }

        let initial = await waitFor(3) { snapshots.count >= 1 }
        XCTAssertTrue(initial, "initial NDJSON snapshot must land")
        XCTAssertEqual(snapshots.first?.results.first?.used, "10")

        client.requestRefresh()
        let refreshed = await waitFor(3) { snapshots.count >= 2 }
        XCTAssertTrue(refreshed, "stdin refresh must trigger a second snapshot")
        XCTAssertEqual(snapshots.last?.results.first?.used, "25")

        client.stop()
        XCTAssertTrue(terminations.isEmpty, "a deliberate stop must not report termination")
    }

    func testStreamIgnoresNonJSONLinesBeforeValidSnapshot() async throws {
        let valid = Self.usageLine(provider: "claude-code", used: "40")
        let stub = try writeExecutableStub("""
        echo 'starting watch helper'
        echo 'not json at all'
        echo '\(valid)'
        while IFS= read -r line; do :; done
        """)
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 5)
        var snapshots: [UsageResponse] = []
        client.onSnapshot = { snapshots.append($0) }
        try client.start()
        addTeardownBlock { @MainActor in client.stop() }

        let loaded = await waitFor(3) { snapshots.count == 1 }
        XCTAssertTrue(loaded)
        XCTAssertEqual(snapshots.first?.results.first?.provider, "claude-code")
    }

    func testUnexpectedExitReportsTerminationWithStderr() async throws {
        let stub = try writeExecutableStub("""
        echo 'unknown flag: --watch' >&2
        exit 2
        """)
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 5)
        var terminations: [String] = []
        client.onTermination = { terminations.append($0) }
        try client.start()

        let exited = await waitFor(3) { terminations.count == 1 }
        XCTAssertTrue(exited, "an unexpected exit must surface through onTermination")
        XCTAssertTrue(terminations[0].contains("status 2"), terminations[0])
        XCTAssertTrue(terminations[0].contains("unknown flag: --watch"), terminations[0])
    }

    func testStalledStreamReportsTermination() async throws {
        let stub = try writeExecutableStub("while IFS= read -r line; do :; done")
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 0.3)
        var terminations: [String] = []
        client.onTermination = { terminations.append($0) }
        try client.start()

        let stalled = await waitFor(3) { terminations.count == 1 }
        XCTAssertTrue(stalled, "a helper that never emits must hit the stall watchdog")
        XCTAssertTrue(terminations[0].contains("no output"), terminations[0])
    }

    func testTeardownKillsHelperThatIgnoresSIGTERM() async throws {
        // No stdin dependency: closing the pipe must not be what ends it.
        let stub = try writeExecutableStub("""
        trap '' TERM
        echo $$ > "$0-pid"
        while :; do sleep 1; done
        """)
        let pidURL = URL(fileURLWithPath: stub.path + "-pid")
        let readPID: @Sendable () -> pid_t? = {
            (try? String(contentsOf: pidURL, encoding: .utf8))
                .flatMap { pid_t($0.trimmingCharacters(in: .whitespacesAndNewlines)) }
        }
        addTeardownBlock {
            if let pid = readPID(), pid > 0 { kill(pid, SIGKILL) }
            try? FileManager.default.removeItem(at: pidURL)
        }
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 1)
        var terminations: [String] = []
        client.onTermination = { terminations.append($0) }
        try client.start()

        let started = await waitFor(1) { readPID() != nil }
        XCTAssertTrue(started, "the stub must record its pid before the watchdog fires")
        let pid = try XCTUnwrap(readPID())

        let stalled = await waitFor(3) { terminations.count == 1 }
        XCTAssertTrue(stalled, "a helper that never emits must hit the stall watchdog")
        XCTAssertEqual(kill(pid, 0), 0, "the stub must survive SIGTERM")

        let killed = await waitFor(6) { kill(pid, 0) != 0 }
        XCTAssertTrue(killed, "a helper ignoring SIGTERM must be SIGKILLed")
    }

    func testStreamStaysAliveWhileIdleBeyondStallTimeout() async throws {
        let line = Self.usageLine(provider: "codex", used: "10")
        let stub = try writeExecutableStub("""
        echo '\(line)'
        while IFS= read -r request; do
            if [ "$request" = "refresh" ]; then
                echo '\(line)'
            fi
        done
        """)
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 1)
        var snapshots: [UsageResponse] = []
        var terminations: [String] = []
        client.onSnapshot = { snapshots.append($0) }
        client.onTermination = { terminations.append($0) }
        try client.start()
        addTeardownBlock { @MainActor in client.stop() }

        let loaded = await waitFor(3) { snapshots.count == 1 }
        XCTAssertTrue(loaded)
        try? await Task.sleep(nanoseconds: 1_500_000_000)
        XCTAssertTrue(terminations.isEmpty, "normal idle between refreshes must not trip the watchdog")

        client.requestRefresh()
        let refreshed = await waitFor(3) { snapshots.count == 2 }
        XCTAssertTrue(refreshed, "refresh after an idle period must still produce a snapshot")
        XCTAssertTrue(terminations.isEmpty)
    }

    func testStalledRefreshRequestReportsTermination() async throws {
        let line = Self.usageLine(provider: "codex", used: "10")
        let stub = try writeExecutableStub("""
        echo '\(line)'
        while IFS= read -r request; do
            if [ "$request" = "refresh" ]; then
                sleep 5
            fi
        done
        """)
        let client = UsageStreamClient(executableURL: stub, stallTimeout: 1)
        var snapshots: [UsageResponse] = []
        var terminations: [String] = []
        client.onSnapshot = { snapshots.append($0) }
        client.onTermination = { terminations.append($0) }
        try client.start()
        addTeardownBlock { @MainActor in client.stop() }

        let loaded = await waitFor(3) { snapshots.count == 1 }
        XCTAssertTrue(loaded)
        client.requestRefresh()
        let stalled = await waitFor(3) { terminations.count == 1 }
        XCTAssertTrue(stalled, "a refresh request with no output must hit the stall watchdog")
        XCTAssertTrue(terminations[0].contains("no output"), terminations[0])
    }

    func testViewModelUsesStreamAndRequestsRefreshThroughStdin() async throws {
        let first = Self.usageLine(provider: "codex", used: "10")
        let second = Self.usageLine(provider: "codex", used: "80")
        let stub = try writeExecutableStub("""
        log="$0-emits"
        echo '\(first)'
        echo emit >> "$log"
        while IFS= read -r line; do
            if [ "$line" = "refresh" ]; then
                echo '\(second)'
                echo emit >> "$log"
            fi
        done
        """)
        let logURL = URL(fileURLWithPath: stub.path + "-emits")
        addTeardownBlock { try? FileManager.default.removeItem(at: logURL) }
        let service = OctCLIService(executableURL: stub, processTimeout: 5)
        let viewModel = UsageViewModel(service: service, configurationStore: ConfigurationStore())
        addTeardownBlock { @MainActor in viewModel.stopUsageStream() }

        let loaded = await waitFor(5) {
            !viewModel.isRefreshing && viewModel.snapshot.providers.first?.name == "codex"
        }
        XCTAssertTrue(loaded, "the stream's first snapshot must populate the view model")
        let firstMetrics = viewModel.snapshot.providers.first?.metrics

        viewModel.refresh()
        let refreshed = await waitFor(5) {
            !viewModel.isRefreshing
                && viewModel.snapshot.providers.first?.metrics != firstMetrics
        }
        XCTAssertTrue(refreshed, "manual refresh must flow through the resident stream")
        let emits = (try? String(contentsOf: logURL, encoding: .utf8))?
            .split(separator: "\n").count ?? 0
        XCTAssertEqual(emits, 2, "one initial fetch plus one stdin refresh request")
    }
}
