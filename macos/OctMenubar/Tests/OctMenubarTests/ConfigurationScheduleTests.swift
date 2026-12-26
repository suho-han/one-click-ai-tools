import Foundation
import XCTest

@testable import OctMenubarApp

final class ConfigurationScheduleTests: XCTestCase {
    private let fullSnapshotJSON = """
    {
      "config_file": "/Users/x/.oct/config.yaml",
      "menubar_title_mode": "oct",
      "menubar_refresh_interval": "1m",
      "session_refresh_enabled": true,
      "session_refresh_interval": "daily",
      "session_refresh_hour": 9,
      "agent_update_schedule": { "enabled": true, "interval": "daily", "hour": 8 },
      "agent_order": ["claude", "codex"],
      "tools": [
        { "name": "Claude Code", "binary_name": "claude", "enabled": true, "version": "2.1.3" },
        { "name": "OpenAI Codex", "binary_name": "codex", "enabled": false, "version": "" }
      ],
      "alert": {}
    }
    """

    func testSnapshotDecodesScheduleAndVersions() throws {
        let snapshot = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(fullSnapshotJSON.utf8))

        XCTAssertEqual(snapshot.agentUpdateSchedule, AgentUpdateSchedule(enabled: true, interval: "daily", hour: 8))
        XCTAssertEqual(snapshot.tools[0].version, "2.1.3")
        // Empty version string means "probed but not installed".
        XCTAssertEqual(snapshot.tools[1].version, "")
    }

    /// Snapshots from an older oct carry neither `agent_update_schedule` nor
    /// per-tool versions; the settings must still load.
    func testSnapshotDecodesWithoutNewKeys() throws {
        let legacyJSON = """
        {
          "config_file": "/Users/x/.oct/config.yaml",
          "session_refresh_enabled": false,
          "session_refresh_interval": "daily",
          "session_refresh_hour": 9,
          "tools": [
            { "name": "Claude Code", "binary_name": "claude", "enabled": true }
          ]
        }
        """
        let snapshot = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(legacyJSON.utf8))

        XCTAssertEqual(snapshot.agentUpdateSchedule, .off)
        XCTAssertNil(snapshot.tools[0].version, "an unprobed tool must not render a version chip")
    }

    func testDraftRoundTripsScheduleThroughPayload() throws {
        let snapshot = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(fullSnapshotJSON.utf8))
        var draft = ConfigurationDraft(snapshot: snapshot)

        // Unchanged draft round-trips the loaded schedule.
        XCTAssertEqual(draft.updatePayload().agentUpdateSchedule, snapshot.agentUpdateSchedule)

        // Picking a new interval enables the schedule with it.
        draft.agentUpdateSchedule.setPickerValue("weekly")
        let payload = draft.updatePayload()
        XCTAssertEqual(payload.agentUpdateSchedule, AgentUpdateSchedule(enabled: true, interval: "weekly", hour: 8))
        XCTAssertEqual(payload.agentUpdateSchedule?.usesHour, true)

        // Picking off disables and resets to the documented default hour.
        draft.agentUpdateSchedule.setPickerValue(AgentUpdateSchedule.offTag)
        XCTAssertEqual(draft.updatePayload().agentUpdateSchedule, .off)
    }

    func testPayloadOmitsSchedulesTheUserDidNotEdit() throws {
        let snapshot = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(fullSnapshotJSON.utf8))
        let loaded = ConfigurationDraft(snapshot: snapshot)
        var draft = loaded
        draft.setMenubarTitleMode(.compact)

        func keys(_ draft: ConfigurationDraft) throws -> Set<String> {
            let data = try JSONEncoder().encode(draft.updatePayload(editedSince: loaded))
            let json = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
            return Set(json.keys).intersection([
                "session_refresh_enabled", "session_refresh_interval", "session_refresh_hour", "agent_update_schedule",
            ])
        }
        XCTAssertEqual(try keys(draft), [])
        draft.sessionRefreshEnabled.toggle()
        draft.agentUpdateSchedule.setPickerValue("weekly")
        XCTAssertEqual(try keys(draft), ["session_refresh_enabled", "agent_update_schedule"])
    }

    func testRebasedDraftKeepsOnlyTheEditedParts() {
        func draft(_ tools: [(String, Bool)], accounts: [String: String]) -> ConfigurationDraft {
            ConfigurationDraft(snapshot: ConfigurationSnapshot(
                configFile: "/tmp/config.yaml",
                menubarTitleMode: .oct,
                sessionRefreshEnabled: false,
                sessionRefreshInterval: "daily",
                sessionRefreshHour: 9,
                tools: tools.map { ConfigTool(name: $0.0, binaryName: $0.0, enabled: $0.1) },
                accounts: accounts.sorted { $0.key < $1.key }.map { ConfigAccount(provider: "codex", name: $0.key, home: $0.value) }
            ))
        }
        var base = draft([("codex", true), ("kimi", true), ("grok", false)], accounts: ["a": "/a", "b": "/b", "c": "/c"])
        base.alert.enabled = true
        base.agentUpdateSchedule = AgentUpdateSchedule(enabled: true, interval: "daily", hour: 8)

        var edited = base
        edited.moveTool("kimi", by: -1)
        edited.setTool("grok", enabled: true)
        edited.alert.cooldownMinutes = base.alert.cooldownMinutes + 30
        edited.agentUpdateSchedule.hour = 5
        edited.removeAccount(id: "codex:a")
        edited.upsertAccount(ConfigAccount(provider: "codex", name: "b", home: "/b2"))

        var fresh = draft([("codex", false), ("kimi", true), ("grok", false)], accounts: ["a": "/a", "b": "/b", "c": "/c2", "d": "/d"])
        fresh.alert.enabled = false
        fresh.agentUpdateSchedule = AgentUpdateSchedule(enabled: false, interval: "", hour: 8)

        let result = edited.rebased(from: base, onto: fresh)
        XCTAssertEqual(result.tools.map(\.binaryName), ["kimi", "codex", "grok"])
        XCTAssertEqual(result.tools.map(\.enabled), [true, false, true])
        XCTAssertFalse(result.alert.enabled)
        XCTAssertEqual(result.alert.cooldownMinutes, edited.alert.cooldownMinutes)
        XCTAssertEqual(result.agentUpdateSchedule, AgentUpdateSchedule(enabled: false, interval: "", hour: 5))
        XCTAssertEqual(result.accounts.map { "\($0.name)=\($0.home)" }, ["b=/b2", "c=/c2", "d=/d"])
    }

    /// The "enabled, interval unknown" state (hand-edited platform schedule)
    /// must round-trip unchanged instead of being rewritten to a guess.
    func testCustomScheduleRoundTrips() throws {
        var schedule = AgentUpdateSchedule(enabled: true, interval: "", hour: 9)

        XCTAssertEqual(schedule.pickerValue, AgentUpdateSchedule.customTag)
        XCTAssertTrue(schedule.isCustom)
        XCTAssertFalse(schedule.usesHour)

        schedule.setPickerValue(AgentUpdateSchedule.customTag)
        XCTAssertEqual(schedule, AgentUpdateSchedule(enabled: true, interval: "", hour: 9))
    }

    func testPayloadEncodingUsesSnakeCaseKeys() throws {
        let snapshot = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(fullSnapshotJSON.utf8))
        let payload = ConfigurationDraft(snapshot: snapshot).updatePayload()

        let data = try JSONEncoder().encode(payload)
        let encoded = String(data: data, encoding: .utf8) ?? ""
        XCTAssertTrue(encoded.contains("\"agent_update_schedule\""))
        XCTAssertTrue(encoded.contains("\"enabled_tools\""))
    }
}
