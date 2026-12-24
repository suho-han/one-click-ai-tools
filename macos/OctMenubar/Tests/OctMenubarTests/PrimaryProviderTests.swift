import AppKit
import SwiftUI
import XCTest
@testable import OctMenubarApp

final class PrimaryProviderTests: XCTestCase {
    private func card(_ name: String, activity: Double? = nil, remaining7d: Double? = 50) -> ProviderCard {
        ProviderCard(
            name: name,
            status: .ok,
            metrics: [UsageMetric(label: "7d", value: "-", percent: remaining7d)],
            activity24h: activity,
            message: nil
        )
    }

    private func select(_ cards: [ProviderCard], previous: String? = nil) -> String? {
        PrimaryProvider.select(from: cards, previous: previous)?.name
    }

    // MARK: - Decoding

    func testHistoryDecodesAndToleratesMissingOrMalformedValues() throws {
        let cases: [(String, Double?)] = [
            (#","history":{"activity_24h":4.5}"#, 4.5),
            ("", nil),
            (#","history":null"#, nil),
            (#","history":{}"#, nil),
            (#","history":"bad""#, nil),
            (#","history":[1]"#, nil),
            (#","history":{"activity_24h":"bad"}"#, nil),
        ]
        for (history, expected) in cases {
            let json = #"{"summary":{},"results":[{"provider":"codex""# + history + "}]}"
            let response = try JSONDecoder().decode(UsageResponse.self, from: Data(json.utf8))
            XCTAssertEqual(response.results.first?.activity24h, expected, history)
            let snapshot = UsageSnapshot.from(response: response, refreshDate: .now, refreshInterval: 60)
            XCTAssertEqual(snapshot.providers.first?.activity24h, expected, history)
        }
    }

    // MARK: - Weekly remaining

    func testWeeklyRemainingPercentFallsBackToLowestModelWindow() throws {
        func remaining(_ metrics: [(String, Double?)]) -> Double? {
            ProviderCard(
                name: "antigravity",
                status: .ok,
                metrics: metrics.map { UsageMetric(label: $0.0, value: "-", percent: $0.1) },
                message: nil
            ).weeklyRemainingPercent
        }
        XCTAssertEqual(try XCTUnwrap(remaining([("5h", 10), ("7d", 87)])), 87, accuracy: 0.001)
        XCTAssertEqual(try XCTUnwrap(remaining([("Gemini 7d", 80), ("Claude 7d", 25)])), 25, accuracy: 0.001)
        XCTAssertNil(remaining([("5h", 10), ("quota", 20)]))
        XCTAssertNil(remaining([("7d", nil)]))
    }

    // MARK: - Selection

    func testHighestActivityLeadsAndFirstWinsTies() {
        XCTAssertEqual(select([card("codex", activity: 2), card("claude-code", activity: 5)]), "claude-code")
        XCTAssertEqual(select([card("codex", activity: 5), card("claude-code", activity: 5)]), "codex")
    }

    func testPreviousIsKeptUntilLeaderIsClearlyAhead() {
        let close = [card("codex", activity: 5), card("claude-code", activity: 5.9)]
        XCTAssertEqual(select(close, previous: "codex"), "codex")
        let ahead = [card("codex", activity: 5), card("claude-code", activity: 6)]
        XCTAssertEqual(select(ahead, previous: "codex"), "claude-code")
        let idlePrevious = [card("codex"), card("claude-code", activity: 0.5)]
        XCTAssertEqual(select(idlePrevious, previous: "codex"), "claude-code")
    }

    func testZeroActivityKeepsPreviousElseLowestWeeklyRemaining() {
        let cards = [card("codex", remaining7d: 90), card("claude-code", remaining7d: 20)]
        XCTAssertEqual(select(cards, previous: "codex"), "codex")
        XCTAssertEqual(select(cards), "claude-code")
        XCTAssertEqual(select(cards, previous: "cursor"), "claude-code")
        XCTAssertEqual(select([card("codex", remaining7d: nil), card("cursor", remaining7d: nil)]), "codex")
    }

    func testNoCandidates() {
        XCTAssertNil(select([]))
        XCTAssertNil(select([card("unknown-provider", activity: 9)]))
        XCTAssertNil(select([ProviderCard(name: "codex", status: .loading, metrics: [], message: nil)]))
    }

    // MARK: - Icon

    func testAccountRowUsesParentAccentColor() {
        XCTAssertEqual(
            card("codex:second").accentColor(useProviderAccentColors: true),
            card("codex").accentColor(useProviderAccentColors: true)
        )
        XCTAssertEqual(card("openai").accentColor(useProviderAccentColors: true), .accentColor)
    }

    func testPerimeterTrimming() throws {
        let loop = OctStatusIcon.gaugeLoop
        XCTAssertEqual(loop.first, NSPoint(x: 64, y: 13.2))
        XCTAssertEqual(loop[1], NSPoint(x: 85, y: 13.2), "gauge must run clockwise")
        XCTAssertTrue(OctStatusIcon.trimmedPath(loop, fraction: 0).isEmpty)
        let half = try XCTUnwrap(OctStatusIcon.trimmedPath(loop, fraction: 0.5).last)
        XCTAssertEqual(half.x, 64, accuracy: 0.2)
        XCTAssertEqual(half.y, 114.8, accuracy: 0.2)
        XCTAssertEqual(OctStatusIcon.trimmedPath(loop, fraction: 1), loop)
        XCTAssertEqual(OctStatusIcon.trimmedPath(loop, fraction: 1.5), loop)
    }

    func testProviderImageTemplateFlagAndCachedLogoUntouched() throws {
        let logo = try XCTUnwrap(ProviderLogo.image(for: "codex"))
        let before = logo.tiffRepresentation
        let size = logo.size

        let mono = OctStatusIcon.providerImage(logo: logo, color: nil, remaining: 13, isDark: false)
        let tinted = OctStatusIcon.providerImage(logo: logo, color: .systemRed, remaining: nil, isDark: true)
        // The drawing handler is lazy; rasterize so it actually runs.
        XCTAssertNotNil(mono.tiffRepresentation)
        XCTAssertNotNil(tinted.tiffRepresentation)

        XCTAssertTrue(mono.isTemplate)
        XCTAssertFalse(tinted.isTemplate)
        XCTAssertTrue(logo.isTemplate)
        XCTAssertEqual(logo.size, size)
        XCTAssertEqual(logo.tiffRepresentation, before)
    }
}
