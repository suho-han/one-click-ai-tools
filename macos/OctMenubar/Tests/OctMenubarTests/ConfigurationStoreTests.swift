import XCTest
@testable import OctMenubarApp

@MainActor
final class ConfigurationStoreTests: XCTestCase {
    func testMenubarRefreshRateSaveAndRevert() throws {
        let store = ConfigurationStore(snapshot: Self.sampleSnapshot)
        store.draft = ConfigurationDraft(snapshot: Self.sampleSnapshot)
        for rate in ["1m", "5m", "10m", "30m", "1h", "90s"] {
            store.draft?.menubarRefreshInterval = rate
            XCTAssertEqual(store.hasUnsavedChanges, rate != "1m")
            let data = try JSONEncoder().encode(store.draft?.updatePayload())
            let json = try XCTUnwrap(JSONSerialization.jsonObject(with: data) as? [String: Any])
            XCTAssertEqual(json["menubar_refresh_interval"] as? String, rate)
        }
        XCTAssertEqual(DurationFormatter.label(for: 3600), "1h")
        store.revertDraft()
        XCTAssertEqual(store.draft?.menubarRefreshInterval, "1m")
    }

    func testHasUnsavedChangesTracksDraftAgainstSnapshot() {
        let store = ConfigurationStore(snapshot: Self.sampleSnapshot)
        XCTAssertFalse(store.hasUnsavedChanges, "A store without a draft must not report unsaved changes.")

        store.draft = ConfigurationDraft(snapshot: Self.sampleSnapshot)
        XCTAssertFalse(store.hasUnsavedChanges, "A draft matching the snapshot is not an unsaved change.")

        store.draft?.sessionRefreshEnabled.toggle()
        XCTAssertTrue(store.hasUnsavedChanges, "Any draft edit must be reported as an unsaved change.")

        store.draft = ConfigurationDraft(snapshot: Self.sampleSnapshot)
        XCTAssertFalse(store.hasUnsavedChanges, "Reverting the draft back to the snapshot clears the flag.")

        store.draft?.telemetryEnabled = false
        XCTAssertTrue(store.hasUnsavedChanges, "Telemetry changes must activate Save/Revert.")
    }

    func testHasUnsavedChangesDetectsEveryDraftField() {
        let store = ConfigurationStore(snapshot: Self.sampleSnapshot)
        let baseline = ConfigurationDraft(snapshot: Self.sampleSnapshot)

        var draft = baseline
        draft.menubarTitleMode = .compact
        store.draft = draft
        XCTAssertTrue(store.hasUnsavedChanges)

        draft = baseline
        draft.tools[0].enabled = false
        store.draft = draft
        XCTAssertTrue(store.hasUnsavedChanges)

        draft = baseline
        draft.alert.thresholdPercent = 70
        store.draft = draft
        XCTAssertTrue(store.hasUnsavedChanges)
    }

    func testTelemetryOptOutSurvivesSaveAndReload() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-telemetry-config-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let cli = directory.appendingPathComponent("oct")
        let payloadFile = directory.appendingPathComponent("payload.json")
        let initial = #"{"config_file":"/tmp/oct-config.json","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[{"name":"Codex","binary_name":"codex","enabled":true}]}"#
        let saved = #"{"config_file":"/tmp/oct-config.json","telemetry_enabled":false,"session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[{"name":"Codex","binary_name":"codex","enabled":true}]}"#
        let script = """
        #!/bin/sh
        if [ "$1" = "config" ] && [ "$2" = "update" ]; then
            printf '%s' "$4" > '\(payloadFile.path)'
            exit 0
        fi
        if [ -f '\(payloadFile.path)' ]; then
            printf '%s\\n' '\(saved)'
        else
            printf '%s\\n' '\(initial)'
        fi
        """
        try script.write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        await store.loadDraft()
        XCTAssertTrue(store.draft?.telemetryEnabled == true)
        store.draft?.telemetryEnabled = false
        XCTAssertTrue(store.hasUnsavedChanges)
        store.revertDraft()
        XCTAssertTrue(store.draft?.telemetryEnabled == true)
        store.draft?.telemetryEnabled = false
        await store.saveDraft()

        XCTAssertEqual(store.feedback?.message, "Saved.")
        XCTAssertFalse(try XCTUnwrap(store.snapshot).telemetryEnabled)
        XCTAssertFalse(try XCTUnwrap(store.draft).telemetryEnabled)
        XCTAssertFalse(store.hasUnsavedChanges)
        let payloadData = try Data(contentsOf: payloadFile)
        let payload = try JSONSerialization.jsonObject(with: payloadData) as! [String: Any]
        XCTAssertEqual(payload["telemetry_enabled"] as? Bool, false)

        await store.loadDraft()
        XCTAssertFalse(try XCTUnwrap(store.draft).telemetryEnabled)
    }

    func testConfigurationProcessPreservesInheritedEnvironmentAndMarksMenubarSource() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-telemetry-env-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let cli = directory.appendingPathComponent("oct")
        let environmentFile = directory.appendingPathComponent("environment.txt")
        let script = """
        #!/bin/sh
        printf '%s\\n' "$OCT_TELEMETRY_SOURCE" "$HOME" "$PATH" "$DO_NOT_TRACK" "$OCT_TELEMETRY_ENABLED" > '\(environmentFile.path)'
        printf '%s\\n' '{"config_file":"/tmp/oct-config.json","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[]}'
        """
        try script.write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)

        _ = try await OctCLIService(executableURL: cli).fetchConfigurationSnapshot()
        let captured = try String(contentsOf: environmentFile, encoding: .utf8)
            .split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        let parent = ProcessInfo.processInfo.environment
        XCTAssertEqual(Array(captured.prefix(5)), [
            "menubar", parent["HOME"] ?? "", parent["PATH"] ?? "",
            parent["DO_NOT_TRACK"] ?? "", parent["OCT_TELEMETRY_ENABLED"] ?? "",
        ])
    }

    func testReopeningSettingsKeepsUnsavedEditsOnTopOfExternalChanges() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-rebase-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let cli = directory.appendingPathComponent("oct")
        let answer = directory.appendingPathComponent("answer.json")
        func configure(hour: Int, codex: Bool) throws {
            try #"{"config_file":"\#(directory.path)/none","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":\#(hour),"tools":[{"name":"Codex","binary_name":"codex","enabled":\#(codex),"version":"2.0"},{"name":"Kimi","binary_name":"kimi","enabled":true,"version":"1.0"}]}"#
                .write(to: answer, atomically: true, encoding: .utf8)
        }
        try "#!/bin/sh\ncat '\(answer.path)'\n".write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        try configure(hour: 9, codex: true)
        await store.loadDraft()
        store.draft?.telemetryEnabled = false

        try configure(hour: 14, codex: false)
        await store.loadDraft()
        XCTAssertEqual(store.draft?.telemetryEnabled, false, "the unsaved edit survives")
        XCTAssertEqual(store.draft?.sessionRefreshHour, 14, "an untouched field follows the file")
        XCTAssertEqual(store.draft?.tools.map(\.enabled), [false, true])
        XCTAssertTrue(store.hasUnsavedChanges)

        store.draft?.setTool("kimi", enabled: false)
        store.draft?.moveTool("kimi", by: -1)
        try configure(hour: 14, codex: false)
        await store.loadDraft()
        XCTAssertEqual(store.draft?.tools.map(\.binaryName), ["kimi", "codex"])
        XCTAssertEqual(store.draft?.tools.map(\.enabled), [false, false])

        store.revertDraft()
        XCTAssertFalse(store.hasUnsavedChanges)
    }

    func testSaveKeepsChangesMadeSinceTheWindowLoaded() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-save-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let cli = directory.appendingPathComponent("oct")
        let answer = directory.appendingPathComponent("answer.json")
        let payloadFile = directory.appendingPathComponent("payload.json")
        func configure(titleMode: String, codex: Bool) throws {
            try #"{"config_file":"\#(directory.path)/none","menubar_title_mode":"\#(titleMode)","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[{"name":"Codex","binary_name":"codex","enabled":\#(codex)},{"name":"Kimi","binary_name":"kimi","enabled":true}]}"#
                .write(to: answer, atomically: true, encoding: .utf8)
        }
        try "#!/bin/sh\nif [ \"$2\" = update ]; then printf '%s' \"$4\" > '\(payloadFile.path)'; else cat '\(answer.path)'; fi\n"
            .write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        try configure(titleMode: "oct", codex: true)
        await store.loadDraft()
        store.draft?.telemetryEnabled = false
        try configure(titleMode: "compact", codex: false)
        await store.saveDraft()

        let payload = try XCTUnwrap(JSONSerialization.jsonObject(with: Data(contentsOf: payloadFile)) as? [String: Any])
        XCTAssertEqual(payload["telemetry_enabled"] as? Bool, false)
        XCTAssertEqual(payload["menubar_title_mode"] as? String, "compact")
        XCTAssertEqual(payload["enabled_tools"] as? [String], ["kimi"])
    }

    func testReloadSkipsSubprocessWhenConfigFileUnchanged() async throws {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-config-stamp-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        defer { try? FileManager.default.removeItem(at: directory) }
        let configFile = directory.appendingPathComponent("config.yaml")
        try "enabled_tools: [codex]\n".write(to: configFile, atomically: true, encoding: .utf8)
        let invocations = directory.appendingPathComponent("invocations")
        let cli = directory.appendingPathComponent("oct")
        let payload = #"{"config_file":"\#(configFile.path)","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[]}"#
        let script = """
        #!/bin/sh
        printf 'x\\n' >> '\(invocations.path)'
        printf '%s\\n' '\(payload)'
        """
        try script.write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        func invocationCount() -> Int {
            guard let data = try? String(contentsOf: invocations, encoding: .utf8) else { return 0 }
            return data.split(separator: "\n").count
        }

        await store.reload()
        XCTAssertEqual(invocationCount(), 1)
        await store.reload()
        XCTAssertEqual(invocationCount(), 1, "unchanged config file must skip the CLI subprocess")

        try "enabled_tools: [codex, claude]\n".write(to: configFile, atomically: true, encoding: .utf8)
        await store.reload()
        XCTAssertEqual(invocationCount(), 2, "changed config file must trigger a reload")
    }

    func testLoadedFeedbackDisappearsAfterFiveSeconds() async throws {
        let cli = try makeConfigurationCLI()
        defer { try? FileManager.default.removeItem(at: cli.deletingLastPathComponent()) }
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        await store.loadDraft()
        XCTAssertEqual(store.feedback?.message, "Loaded configuration.")
        try await Task.sleep(for: .seconds(5.3))
        XCTAssertNil(store.feedback)
        XCTAssertNotNil(store.draft)
    }

    func testLoadedFeedbackTimeoutDoesNotDismissNewerFeedback() async throws {
        let cli = try makeConfigurationCLI()
        defer { try? FileManager.default.removeItem(at: cli.deletingLastPathComponent()) }
        let store = ConfigurationStore(service: OctCLIService(executableURL: cli, processTimeout: 5))

        await store.loadDraft()
        try await Task.sleep(for: .seconds(2))
        store.revertDraft()
        try await Task.sleep(for: .seconds(3.3))
        XCTAssertEqual(store.feedback?.message, "Reverted to the last loaded configuration.")
    }

    private func makeConfigurationCLI() throws -> URL {
        let directory = FileManager.default.temporaryDirectory.appendingPathComponent("oct-feedback-\(UUID())")
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let cli = directory.appendingPathComponent("oct")
        let script = #"""
        #!/bin/sh
        printf '%s\n' '{"config_file":"/tmp/oct-config.json","session_refresh_enabled":false,"session_refresh_interval":"daily","session_refresh_hour":9,"tools":[{"name":"Codex","binary_name":"codex","enabled":true}]}'
        """#
        try script.write(to: cli, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: cli.path)
        return cli
    }

    private static let sampleSnapshot = ConfigurationSnapshot(
        configFile: "/tmp/oct-config.json",
        menubarTitleMode: .oct,
        sessionRefreshEnabled: false,
        sessionRefreshInterval: "daily",
        sessionRefreshHour: 9,
        tools: [ConfigTool(name: "Claude", binaryName: "claude", enabled: true)]
    )
}
