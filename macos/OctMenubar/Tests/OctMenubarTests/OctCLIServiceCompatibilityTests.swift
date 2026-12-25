import XCTest

@testable import OctMenubarApp

final class OctCLIServiceCompatibilityTests: XCTestCase {
    private static let validUsageJSON =
        #"{"summary":{"total":1,"ok":1,"warn":0,"error":0},"results":[{"provider":"codex","status":"ok","used":"12.5","unit":"percent"}]}"#

    private func writeExecutableStub(_ body: String) throws -> URL {
        let url = FileManager.default.temporaryDirectory
            .appendingPathComponent("oct-cli-compat-test-\(UUID().uuidString)")
            .appendingPathExtension("sh")
        try "#!/bin/sh\n\(body)\n".write(to: url, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: url.path)
        addTeardownBlock { try? FileManager.default.removeItem(at: url) }
        return url
    }

    func testFetchUsageSnapshotPassesNoAlertsToModernCLI() async throws {
        let stub = try writeExecutableStub("""
        echo "call:$*" >> "$0-args"
        echo '\(Self.validUsageJSON)'
        """)
        let logURL = URL(fileURLWithPath: stub.path + "-args")
        addTeardownBlock { try? FileManager.default.removeItem(at: logURL) }
        let service = OctCLIService(executableURL: stub)

        let snapshot = try await service.fetchUsageSnapshot(configuration: nil)

        XCTAssertEqual(snapshot.providers.first?.name, "codex")
        let calls = (try String(contentsOf: logURL, encoding: .utf8))
            .split(separator: "\n").map(String.init)
        XCTAssertEqual(calls, ["call:usage --json --no-alerts"])
    }

    func testFetchUsageSnapshotRetriesWithoutNoAlertsOnLegacyCLI() async throws {
        let stub = try writeExecutableStub("""
        echo "call:$*" >> "$0-args"
        for arg in "$@"; do
            if [ "$arg" = "--no-alerts" ]; then
                echo "oct: unknown flag: --no-alerts" >&2
                exit 1
            fi
        done
        echo '\(Self.validUsageJSON)'
        """)
        let logURL = URL(fileURLWithPath: stub.path + "-args")
        addTeardownBlock { try? FileManager.default.removeItem(at: logURL) }
        let service = OctCLIService(executableURL: stub)

        let snapshot = try await service.fetchUsageSnapshot(configuration: nil)

        XCTAssertEqual(snapshot.providers.first?.name, "codex")
        let calls = (try String(contentsOf: logURL, encoding: .utf8))
            .split(separator: "\n").map(String.init)
        XCTAssertEqual(calls, ["call:usage --json --no-alerts", "call:usage --json"])
    }

    func testFetchUsageSnapshotDoesNotRetryUnrelatedUnknownFlag() async throws {
        let stub = try writeExecutableStub("""
        echo "call:$*" >> "$0-args"
        echo "oct: unknown flag: --something-else" >&2
        exit 1
        """)
        let logURL = URL(fileURLWithPath: stub.path + "-args")
        addTeardownBlock { try? FileManager.default.removeItem(at: logURL) }
        let service = OctCLIService(executableURL: stub)

        do {
            _ = try await service.fetchUsageSnapshot(configuration: nil)
            XCTFail("unrelated unknown flag errors must surface unchanged")
        } catch {
            // Expected: only --no-alerts triggers the legacy retry.
        }
        let calls = (try String(contentsOf: logURL, encoding: .utf8))
            .split(separator: "\n").map(String.init)
        XCTAssertEqual(calls, ["call:usage --json --no-alerts"])
    }
}
