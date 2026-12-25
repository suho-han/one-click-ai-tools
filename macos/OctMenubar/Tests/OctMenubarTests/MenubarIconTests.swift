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
        MenubarIcon.image(from: cards, mode: mode, previous: nil, pinned: nil, usesColor: usesColor, isDark: false)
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
            MenubarIcon.shownCards(from: cards, mode: mode, previous: "codex", pinned: nil).map(\.name)
        }
        XCTAssertEqual(shown(.compact), ["kimi", "codex", "copilot"])
        XCTAssertEqual(shown(.oct), ["codex"])
    }

    func testPinnedProvider() {
        let cards = [card("kimi"), card("codex"), card("claude-code", [])]
        func shown(_ pinned: String?, _ mode: MenubarTitleMode = .oct) -> [String] {
            MenubarIcon.shownCards(from: cards, mode: mode, previous: "codex", pinned: pinned).map(\.name)
        }
        XCTAssertEqual(shown("kimi"), ["kimi"])
        XCTAssertEqual(shown("claude-code"), ["claude-code"])
        XCTAssertEqual(shown("zai"), ["codex"])
        XCTAssertEqual(shown(""), ["codex"])
        XCTAssertEqual(shown("claude-code", .compact), ["kimi", "codex"])
    }

    func testRemainingText() {
        func text(_ label: String, _ percent: Double?) -> String? {
            UsageMetric(label: label, value: "-", percent: percent).remainingText
        }
        XCTAssertEqual(text("7d", 84.6), "Week 85%")
        XCTAssertEqual(text("Claude 7d", 25), "Week 25%")
        XCTAssertEqual(text("quota", 81), "Quota 81%")
        XCTAssertEqual(text("5h", 10), "5h 10%")
        XCTAssertEqual(text("1m", 65), "Month 65%")
        XCTAssertNil(text("7d", nil))
    }

    func testToolOwnsItsUsageCards() {
        func tool(_ binaryName: String) -> ConfigTool {
            ConfigTool(name: binaryName, binaryName: binaryName, enabled: true)
        }
        let names = ["claude": "claude-code", "agy": "antigravity", "cursor-agent": "cursor", "mmx": "minimax", "codex": "codex"]
        for (binaryName, cardName) in names {
            XCTAssertTrue(tool(binaryName).ownsCard(named: cardName), binaryName)
            // Timed-out fetches carry the binary name.
            XCTAssertTrue(tool(binaryName).ownsCard(named: binaryName), binaryName)
        }
        XCTAssertTrue(tool("codex").ownsCard(named: "codex:second"))
        XCTAssertFalse(tool("codex").ownsCard(named: "codexfoo"))
        XCTAssertFalse(tool("claude").ownsCard(named: "codex"))
    }

    func testTileUsageText() {
        func metric(_ label: String, _ percent: Double?) -> UsageMetric {
            UsageMetric(label: label, value: "12 requests", percent: percent)
        }
        XCTAssertEqual(metric("7d", 81).windowLabel, "Week")
        XCTAssertEqual(metric("Gemini 7d", 81).windowLabel, "Gemini 7d")
        XCTAssertEqual(metric("5h", 92.6).valueText, "93%")
        XCTAssertEqual(metric("quota", nil).valueText, "12 requests")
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
