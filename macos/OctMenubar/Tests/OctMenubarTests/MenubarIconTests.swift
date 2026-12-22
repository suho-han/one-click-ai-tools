import AppKit
import XCTest
@testable import OctMenubarApp

final class MenubarIconTests: XCTestCase {
    private func card(_ name: String, _ metrics: [(String, Double?)] = [("7d", 50)]) -> ProviderCard {
        ProviderCard(
            name: name,
            status: .ok,
            metrics: metrics.map { UsageMetric(label: $0.0, value: "-", percent: $0.1) },
            message: nil
        )
    }

    private func image(_ cards: [ProviderCard], mode: MenubarTitleMode = .compact, usesColor: Bool = false) -> NSImage {
        MenubarIcon.image(from: cards, mode: mode, previous: nil, usesColor: usesColor, isDark: false)
    }

    func testGaugeMetricFallbacks() {
        func gauge(_ name: String, _ metrics: [(String, Double?)]) -> String? {
            card(name, metrics).gaugeMetric?.label
        }
        XCTAssertEqual(gauge("claude-code", [("5h", 10), ("7d", 87)]), "7d")
        XCTAssertEqual(gauge("antigravity", [("Gemini 7d", 80), ("Claude 7d", 25)]), "Claude 7d")
        XCTAssertEqual(gauge("copilot", [("quota", 80)]), "quota")
        XCTAssertEqual(gauge("claude-code", [("5h", 10), ("7d", nil)]), "5h")
        XCTAssertNil(gauge("kimi", [("quota", nil)]))
        XCTAssertNil(gauge("codex", []))
    }

    func testShownCardsPerMode() {
        let cards = [card("kimi"), card("codex"), card("claude-code", []), card("copilot", [("quota", 80)])]
        func shown(_ mode: MenubarTitleMode) -> [String] {
            MenubarIcon.shownCards(from: cards, mode: mode, previous: "codex").map(\.name)
        }
        XCTAssertEqual(shown(.compact), ["kimi", "codex", "copilot"])
        XCTAssertEqual(shown(.oct), ["codex"])
    }

    func testRowSizeFollowsIconCount() {
        let cards = [card("codex"), card("kimi"), card("zai")]
        XCTAssertEqual(image(cards).size, NSSize(width: 62, height: 18))
        XCTAssertEqual(image(Array(cards.prefix(1))).size, NSSize(width: 18, height: 18))
        XCTAssertEqual(image(cards, mode: .oct).size, NSSize(width: 18, height: 18))
    }

    func testTemplateFlagFollowsColor() {
        let cards = [card("codex"), card("kimi")]
        for (usesColor, isTemplate) in [(false, true), (true, false)] {
            let row = image(cards, usesColor: usesColor)
            // The drawing handler is lazy; rasterize so it actually runs.
            XCTAssertNotNil(row.tiffRepresentation)
            XCTAssertEqual(row.isTemplate, isTemplate)
        }
    }

    func testNothingToShowFallsBackToOctIcon() {
        for mode in MenubarTitleMode.allCases {
            XCTAssertTrue(image([], mode: mode) === OctStatusIcon.image)
            XCTAssertTrue(image([card("codex", [])], mode: mode) === OctStatusIcon.image)
        }
    }
}
