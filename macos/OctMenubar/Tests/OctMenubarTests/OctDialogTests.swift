import AppKit
import SwiftUI
import XCTest

@testable import OctMenubarApp

@MainActor
final class OctDialogTests: XCTestCase {
    func testCancelIndexIsTheCancelOrTheLoneButton() {
        let question = OctDialog(title: "Install?", buttons: [
            .init(title: "Install", role: .primary),
            .init(title: "Cancel", role: .cancel),
        ])
        XCTAssertEqual(question.cancelIndex, 1)
        XCTAssertEqual(OctDialog.failure(title: "Failed", details: "x").cancelIndex, 0)
    }

    func testLongDetailsScrollInsteadOfGrowingTheDialog() {
        func size(_ details: String) -> NSSize {
            NSHostingView(rootView: OctDialogView(dialog: .failure(title: "Failed", details: details)) { _ in }).fittingSize
        }
        let line = "npm error 404 not found"
        let short = size(line)
        let long = size(Array(repeating: line, count: 200).joined(separator: "\n"))

        XCTAssertEqual(short.width, OctDialogView.width)
        XCTAssertEqual(long.width, OctDialogView.width)
        XCTAssertGreaterThan(long.height, short.height)
        XCTAssertLessThan(long.height, short.height + OctDialogView.maxDetailsHeight)
    }

    func testPanelSitsInTheTopTrailingCornerOfItsScreen() {
        let origin = OctDialogPresenter.origin(
            for: NSSize(width: 380, height: 200),
            in: NSRect(x: 1000, y: 100, width: 1200, height: 800)
        )
        XCTAssertEqual(origin, NSPoint(x: 1808, y: 688))
    }

    func testNewerDialogCancelsTheOpenOne() async {
        _ = NSApplication.shared
        let presenter = OctDialogPresenter()
        func dialog(_ title: String) -> OctDialog {
            OctDialog(title: title, buttons: [
                .init(title: "OK", role: .primary),
                .init(title: "Cancel", role: .cancel),
            ])
        }
        let first = Task { await presenter.present(dialog("first"), activating: false) }
        await Task.yield()
        let second = Task { await presenter.present(dialog("second"), activating: false) }
        let firstChoice = await first.value
        XCTAssertEqual(firstChoice, 1)
        presenter.cancel()
        let secondChoice = await second.value
        XCTAssertEqual(secondChoice, 1)
    }
}

final class FailureReportTests: XCTestCase {
    func testAdviceNamesTheNextStep() {
        XCTAssertTrue(FailureAdvice.text(for: "oct exited with status 1: checksum mismatch for oct.tar.gz").contains("not installed"))
        XCTAssertTrue(FailureAdvice.text(for: "dial tcp: lookup api.github.com: no such host").contains("internet connection"))
        XCTAssertTrue(FailureAdvice.text(for: "replace /usr/local/bin/oct: permission denied").contains("permissions"))
        XCTAssertTrue(FailureAdvice.text(for: "exit status 7").contains("send feedback"))
    }

    func testReportMasksPersonalValues() {
        let report = FailureReport.text(
            title: "oct couldn't be updated",
            details: """
            open /Users/jane/.oct/config.json: denied
            /Users/other/x and /home/bob/y
            mail jane.doe@example.com
            Authorization: Bearer abcdef1234567890
            OPENAI_API_KEY=plainvalue123
            {"access_token":"tokenvalue"}
            Cookie: session=cookievalue; other=second
            key sk-abcdefghijklmnop1234
            https://alice:hunter2@proxy.test/path
            account 123e4567-e89b-12d3-a456-426614174000
            """,
            version: "v1.2.3",
            system: "Version 26.5 (Build 1)",
            home: "/Users/jane"
        )
        for secret in [
            "jane", "other/x", "bob", "example.com", "abcdef1234567890", "plainvalue123", "tokenvalue",
            "cookievalue", "second", "sk-abc", "alice", "hunter2", "123e4567",
        ] {
            XCTAssertFalse(report.contains(secret), "\(secret) leaked:\n\(report)")
        }
        XCTAssertTrue(report.hasPrefix("oct couldn't be updated"))
        XCTAssertTrue(report.contains("~/.oct/config.json: denied"), report)
        XCTAssertTrue(report.contains("v1.2.3, macOS 26.5 (Build 1)"))
    }

    @MainActor
    func testLongReportKeepsBothEndsAndCanBeSent() {
        let details = "first line\n" + String(repeating: "진행 중\n", count: 2000) + "last line"
        let report = FailureReport.text(title: "Failed", details: details)
        XCTAssertTrue(FeedbackService.validMessage(report))
        XCTAssertTrue(report.contains("first line"))
        XCTAssertTrue(report.contains("last line"))
    }
}
