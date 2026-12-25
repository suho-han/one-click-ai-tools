import XCTest

@testable import OctMenubarApp

final class RestartHelperTests: XCTestCase {
    func testHelperRestartScriptStopsThenStartsDaemon() {
        let script = OctCLIService.helperRestartScript(octPath: "/usr/local/bin/oct")

        XCTAssertTrue(script.contains("'/usr/local/bin/oct' menubar stop"), "restart should stop first")
        XCTAssertTrue(script.contains("menubar --daemon"), "restart should start the detached helper after stopping")
        let stopRange = script.range(of: "menubar stop")!
        let startRange = script.range(of: "menubar --daemon")!
        XCTAssertLessThan(stopRange.lowerBound, startRange.lowerBound, "stop must run before start")
    }

    func testHelperRestartScriptQuotesPathsWithSpaces() {
        let script = OctCLIService.helperRestartScript(octPath: "/Users/some one/tools/oct")

        XCTAssertTrue(script.contains("'/Users/some one/tools/oct'"), "oct path must be shell-quoted")
    }

    func testRestartNeedsAnOctThatRuns() async throws {
        let stub = FileManager.default.temporaryDirectory.appendingPathComponent("oct-restart-\(UUID().uuidString)")
        defer { try? FileManager.default.removeItem(at: stub) }
        func write(_ body: String) throws {
            try "#!/bin/sh\n\(body)\n".write(to: stub, atomically: true, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: stub.path)
        }
        try write("exit 0")
        try await OctCLIService(executableURL: stub).verifyRunnable()
        try write("exit 1")
        do {
            try await OctCLIService(executableURL: stub).verifyRunnable()
            XCTFail("a broken oct must not pass")
        } catch {}
    }

    func testFooterSplitsRowBetweenRestartAndQuit() throws {
        let testFile = URL(fileURLWithPath: #filePath)
        let packageRoot = testFile
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .deletingLastPathComponent()
        let footerPath = packageRoot.appendingPathComponent("Sources/OctMenubarApp/Views/FooterActionsView.swift")
        let footerSource = try String(contentsOf: footerPath, encoding: .utf8)

        XCTAssertTrue(footerSource.contains("Restart oct"), "footer should offer a restart helper action")
        XCTAssertTrue(footerSource.contains("Quit oct"), "footer should keep the quit helper action")
        let restartRange = footerSource.range(of: "Restart oct")!
        let quitRange = footerSource.range(of: "Quit oct")!
        XCTAssertLessThan(restartRange.lowerBound, quitRange.lowerBound, "restart should precede quit in the shared row")
        XCTAssertTrue(footerSource.contains("onRestartHelper"), "restart action should be caller-injected like refresh")
    }
}
