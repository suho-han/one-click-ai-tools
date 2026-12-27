import XCTest

@testable import OctMenubarApp

private func makeUpdateScript(_ body: String) throws -> URL {
    let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-updater-\(UUID())")
    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
    let executable = directory.appendingPathComponent("oct")
    try body.write(to: executable, atomically: true, encoding: .utf8)
    try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: executable.path)
    return executable
}

final class ReleaseUpdateTests: XCTestCase {
    @MainActor
    func testAutomaticUpdateCheckToggleHidesReleaseAndPersists() async throws {
        let suite = "oct-release-monitor-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let executable = try makeUpdateScript("""
        #!/bin/sh
        if [ "$*" != "update --check --json" ]; then exit 2; fi
        printf '%s\\n' '{"available":true,"latest":"v0.1.7-beta.2"}'
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let service = OctCLIService(executableURL: executable)
        let monitor = ReleaseUpdateMonitor(currentVersion: "0.1.7-beta.1", service: service, defaults: defaults)
        monitor.setAutomaticallyInstallUpdates(false)
        await monitor.checkNow()
        XCTAssertEqual(monitor.availableUpdate?.tag, "v0.1.7-beta.2")

        monitor.setAutomaticallyChecksForUpdates(false)
        XCTAssertFalse(monitor.automaticallyChecksForUpdates)
        XCTAssertNil(monitor.availableUpdate)
        await monitor.checkNow()
        XCTAssertNil(monitor.availableUpdate)

        let reopened = ReleaseUpdateMonitor(currentVersion: "0.1.7-beta.1", service: service, defaults: defaults)
        XCTAssertFalse(reopened.automaticallyChecksForUpdates)
        reopened.setAutomaticallyChecksForUpdates(true)
        await reopened.checkNow()
        XCTAssertEqual(reopened.availableUpdate?.tag, "v0.1.7-beta.2")
    }

    @MainActor
    func testAutomaticInstallDefaultsOnAndPersists() {
        let suite = "oct-auto-install-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }

        let monitor = ReleaseUpdateMonitor(currentVersion: "0.1.8", defaults: defaults)
        XCTAssertTrue(monitor.automaticallyInstallUpdates)

        monitor.setAutomaticallyInstallUpdates(false)
        XCTAssertFalse(monitor.automaticallyInstallUpdates)

        let reopened = ReleaseUpdateMonitor(currentVersion: "0.1.8", defaults: defaults)
        XCTAssertFalse(reopened.automaticallyInstallUpdates)
    }

    @MainActor
    func testAutoInstallAttemptsOncePerTagAndHonorsToggle() {
        let suite = "oct-auto-install-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }

        let monitor = ReleaseUpdateMonitor(currentVersion: "0.1.8", defaults: defaults)
        let update = ReleaseUpdate(tag: "v0.1.9")

        // Opt-in default (Y): the first sight of a tag auto-installs, and the
        // same tag never retries within the session.
        XCTAssertTrue(monitor.shouldAttemptAutoInstall(for: update))
        XCTAssertFalse(monitor.shouldAttemptAutoInstall(for: update))

        // Opted out: no attempt for a different tag either.
        monitor.setAutomaticallyInstallUpdates(false)
        let next = ReleaseUpdate(tag: "v0.1.10")
        XCTAssertFalse(monitor.shouldAttemptAutoInstall(for: next))
    }

    @MainActor
    func testNextCheckIntervalBacksOffAfterFailures() {
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 0), 6 * 60 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 1), 30 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 2), 60 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 3), 2 * 60 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 4), 4 * 60 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 5), 6 * 60 * 60)
        XCTAssertEqual(ReleaseUpdateMonitor.nextCheckInterval(failureCount: 50), 6 * 60 * 60)
    }

    @MainActor
    func testCheckIfStaleRateLimitsPopoverChecks() async throws {
        let suite = "oct-release-stale-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let container = FileManager.default.temporaryDirectory.appendingPathComponent("oct-release-stale-\(UUID())")
        try FileManager.default.createDirectory(at: container, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: container) }
        let executable = container.appendingPathComponent("oct")
        let calls = container.appendingPathComponent("calls")
        let script = """
        #!/bin/sh
        printf 'x\\n' >> '\(calls.path)'
        printf '%s\\n' '{"available":true,"latest":"v0.1.9"}'
        """
        try script.write(to: executable, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: executable.path)

        var current = Date(timeIntervalSince1970: 1_000_000)
        let monitor = ReleaseUpdateMonitor(
            currentVersion: "0.1.8",
            service: OctCLIService(executableURL: executable),
            defaults: defaults,
            now: { current }
        )
        monitor.setAutomaticallyInstallUpdates(false)

        await monitor.checkIfStale()
        XCTAssertEqual(monitor.availableUpdate?.tag, "v0.1.9")
        XCTAssertEqual(try String(contentsOf: calls, encoding: .utf8).split(separator: "\n").count, 1)

        await monitor.checkIfStale()
        XCTAssertEqual(try String(contentsOf: calls, encoding: .utf8).split(separator: "\n").count, 1)

        current = current.addingTimeInterval(ReleaseUpdateMonitor.pollInterval + 1)
        await monitor.checkIfStale()
        XCTAssertEqual(try String(contentsOf: calls, encoding: .utf8).split(separator: "\n").count, 2)
    }

    @MainActor
    func testManualCheckRunsWhileAutomaticChecksAreOff() async throws {
        let suite = "oct-manual-check-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let executable = try makeUpdateScript("""
        #!/bin/sh
        if [ "$*" != "update --check --json" ]; then exit 2; fi
        printf '%s\\n' '{"available":true,"latest":"v0.1.7-beta.2"}'
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let monitor = ReleaseUpdateMonitor(
            currentVersion: "0.1.7-beta.1",
            service: OctCLIService(executableURL: executable),
            defaults: defaults
        )
        monitor.setAutomaticallyInstallUpdates(false)
        monitor.setAutomaticallyChecksForUpdates(false)

        await monitor.checkNow(manual: true)

        XCTAssertEqual(monitor.availableUpdate?.tag, "v0.1.7-beta.2")
        XCTAssertNotNil(monitor.lastCheckedAt)
        XCTAssertNil(monitor.lastCheckError)
        XCTAssertFalse(monitor.isChecking)
        XCTAssertFalse(monitor.automaticallyChecksForUpdates)
    }

    @MainActor
    func testManualCheckReportsFailureAndKeepsPreviousUpdate() async throws {
        let suite = "oct-manual-check-fail-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-manual-fail-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let executable = directory.appendingPathComponent("oct")
        let attempts = directory.appendingPathComponent("attempts")
        let script = """
        #!/bin/sh
        if [ "$*" != "update --check --json" ]; then exit 2; fi
        if [ ! -f '\(attempts.path)' ]; then
            : > '\(attempts.path)'
            printf '%s\\n' '{"available":true,"latest":"v0.1.7-beta.2"}'
        else
            echo "network down" >&2
            exit 1
        fi
        """
        try script.write(to: executable, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: executable.path)
        let monitor = ReleaseUpdateMonitor(
            currentVersion: "0.1.7-beta.1",
            service: OctCLIService(executableURL: executable),
            defaults: defaults
        )
        monitor.setAutomaticallyInstallUpdates(false)

        await monitor.checkNow(manual: true)
        XCTAssertEqual(monitor.availableUpdate?.tag, "v0.1.7-beta.2")
        XCTAssertNil(monitor.lastCheckError)

        await monitor.checkNow(manual: true)
        XCTAssertEqual(monitor.availableUpdate?.tag, "v0.1.7-beta.2")
        XCTAssertTrue(monitor.lastCheckError?.contains("network down") == true)
        XCTAssertNotNil(monitor.lastCheckedAt)
        XCTAssertFalse(monitor.isChecking)
    }

    @MainActor
    func testManualCheckIsUnavailableInDevBuilds() async throws {
        let suite = "oct-manual-check-dev-\(UUID().uuidString)"
        let defaults = UserDefaults(suiteName: suite)!
        defer { defaults.removePersistentDomain(forName: suite) }
        let executable = try makeUpdateScript("""
        #!/bin/sh
        printf '%s\\n' '{"available":false,"latest":""}'
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let monitor = ReleaseUpdateMonitor(
            currentVersion: "dev",
            service: OctCLIService(executableURL: executable),
            defaults: defaults
        )

        XCTAssertFalse(monitor.canCheckForUpdates)
        await monitor.checkNow(manual: true)
        XCTAssertNil(monitor.lastCheckedAt)
        XCTAssertNil(monitor.lastCheckError)
        XCTAssertFalse(monitor.isChecking)
    }
}

@MainActor
final class ReleaseUpdateInstallerTests: XCTestCase {
    func testSelfUpdateFailureReturnsCLIDiagnosticWithoutRetrying() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-self-update-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let executable = directory.appendingPathComponent("oct")
        let attempts = directory.appendingPathComponent("attempts")
        let script = """
        #!/bin/sh
        printf 'attempt\\n' >> '\(attempts.path)'
        if [ "$1" != "update" ] || [ "$2" != "--yes" ] || [ "$#" -ne 2 ]; then
            echo "incorrect update invocation" >&2
            exit 9
        fi
        echo "archive checksum mismatch" >&2
        exit 1
        """
        try script.write(to: executable, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: executable.path)
        let service = OctCLIService(executableURL: executable)

        do {
            _ = try await service.runSelfUpdate()
            XCTFail("a failed oct update must be shown as a failure")
        } catch let error as OctCLIServiceError {
            guard case .nonZeroExit(let status, let stderr) = error else {
                return XCTFail("expected CLI failure, got \(error)")
            }
            XCTAssertEqual(status, 1)
            XCTAssertTrue(stderr.contains("archive checksum mismatch"))
        }
        XCTAssertEqual(try String(contentsOf: attempts, encoding: .utf8), "attempt\n")
    }

    // MARK: performUpdate flow (dialog swapped out: nobody answers it in tests)

    func testPerformUpdatePresentsFailureAndClearsIsUpdating() async throws {
        let executable = try makeUpdateScript("""
        #!/bin/sh
        echo "archive checksum mismatch" >&2
        exit 1
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let installer = ReleaseUpdateInstaller(service: OctCLIService(executableURL: executable))
        var titles: [String] = []
        var buttonTitles: [String] = []
        var restarts = 0
        installer.presentDialog = { dialog, _ in
            titles.append(dialog.title)
            buttonTitles = dialog.buttons.map(\.title)
            // The lone button is index 0 too; a failure must
            // never turn that into a restart.
            return 0
        }
        installer.restartHelper = { restarts += 1 }

        await installer.performUpdate()

        XCTAssertFalse(installer.isUpdating, "a finished update must release the busy flag")
        XCTAssertEqual(titles, ["oct couldn't be updated"])
        XCTAssertFalse(buttonTitles.contains("Restart"), "nothing new to restart into after a failed update")
        XCTAssertEqual(restarts, 0)
    }

    func testPerformUpdatePresentsSuccessWithCLIOutput() async throws {
        let executable = try makeUpdateScript("""
        #!/bin/sh
        echo "oct updated to v0.1.8"
        exit 0
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let installer = ReleaseUpdateInstaller(service: OctCLIService(executableURL: executable))
        var titles: [String] = []
        var buttonTitles: [String] = []
        var restarts = 0
        installer.presentDialog = { dialog, _ in
            titles.append(dialog.title)
            buttonTitles = dialog.buttons.map(\.title)
            return 1
        }
        installer.restartHelper = { restarts += 1 }

        await installer.performUpdate()

        XCTAssertFalse(installer.isUpdating)
        XCTAssertEqual(titles, ["oct update finished"])
        XCTAssertEqual(buttonTitles, ["Restart", "Later"])
        XCTAssertEqual(restarts, 0, "Later keeps the current helper running")
    }

    func testPerformUpdateRestartsWhenChosen() async throws {
        let executable = try makeUpdateScript("""
        #!/bin/sh
        echo "oct updated to v0.1.8"
        exit 0
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let installer = ReleaseUpdateInstaller(service: OctCLIService(executableURL: executable))
        var titles: [String] = []
        var restarts = 0
        installer.presentDialog = { dialog, _ in
            titles.append(dialog.title)
            return 0
        }
        installer.restartHelper = { restarts += 1 }

        await installer.performUpdate()

        XCTAssertEqual(titles, ["oct update finished"])
        XCTAssertEqual(restarts, 1)
    }

    func testPerformUpdateReportsRestartSpawnFailure() async throws {
        let executable = try makeUpdateScript("""
        #!/bin/sh
        exit 0
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let installer = ReleaseUpdateInstaller(service: OctCLIService(executableURL: executable))
        var titles: [String] = []
        var details: [String] = []
        installer.presentDialog = { dialog, _ in
            titles.append(dialog.title)
            details.append(dialog.details)
            return 0
        }
        installer.restartHelper = {
            throw OctCLIServiceError.launchFailed(
                path: "/bin/zsh",
                underlying: NSError(domain: NSPOSIXErrorDomain, code: Int(ENOENT))
            )
        }

        await installer.performUpdate()

        XCTAssertEqual(titles, ["oct update finished", "oct was updated but couldn't restart"])
        XCTAssertTrue(details[1].contains("/bin/zsh"), "the spawn error must reach the user: \(details[1])")
        XCTAssertFalse(installer.isUpdating)
    }

    func testUpdateRunsOnlyAfterConfirmation() async throws {
        let executable = try makeUpdateScript("""
        #!/bin/sh
        echo "oct updated to v0.1.8"
        """)
        defer { try? FileManager.default.removeItem(at: executable.deletingLastPathComponent()) }
        let installer = ReleaseUpdateInstaller(service: OctCLIService(executableURL: executable))
        var shown: [String] = []
        var focus: [Bool] = []
        var answer = 1
        installer.presentDialog = { dialog, activating in
            shown.append(dialog.title)
            focus.append(activating)
            return shown.count > 2 ? 1 : answer
        }
        installer.restartHelper = { XCTFail("Later must not restart") }

        await installer.confirmAndUpdate(to: ReleaseUpdate(tag: "v0.1.8"))
        XCTAssertEqual(shown, ["Update oct to v0.1.8?"])

        answer = 0
        await installer.confirmAndUpdate(to: ReleaseUpdate(tag: "v0.1.8"))
        XCTAssertEqual(shown.dropFirst(), ["Update oct to v0.1.8?", "oct update finished"])
        XCTAssertEqual(focus, [true, true, false], "an outcome must not take the keyboard from another app")
        XCTAssertFalse(installer.isUpdating)
    }
}
