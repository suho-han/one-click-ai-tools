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
        XCTAssertLessThan(OctDialogView.detailsHeight("one line"), 40)
        let long = Array(repeating: "npm error 404 not found", count: 200).joined(separator: "\n")
        XCTAssertEqual(OctDialogView.detailsHeight(long), OctDialogView.maxDetailsHeight)

        let view = NSHostingView(rootView: OctDialogView(dialog: .failure(title: "Failed", details: long)) { _ in })
        XCTAssertEqual(view.fittingSize.width, OctDialogView.width)
        XCTAssertLessThan(view.fittingSize.height, 300)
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
