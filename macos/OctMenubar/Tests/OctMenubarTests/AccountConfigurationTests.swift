import XCTest

@testable import OctMenubarApp

@MainActor
final class AccountConfigurationTests: XCTestCase {
    private let accountsSnapshotJSON = """
    {
      "config_file": "/Users/x/.oct/config.yaml",
      "session_refresh_enabled": true,
      "session_refresh_interval": "weekly",
      "session_refresh_hour": 9,
      "tools": [
        { "name": "OpenAI Codex", "binary_name": "codex", "enabled": true }
      ],
      "accounts": [
        { "provider": "codex", "name": "work", "home": "~/.codex-work" },
        { "provider": "kimi", "name": "personal", "home": "~/.kimi-personal" }
      ]
    }
    """

    private func decodeSnapshot() throws -> ConfigurationSnapshot {
        try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(accountsSnapshotJSON.utf8))
    }

    func testSnapshotDecodesAccountsAndDefaultsToEmptyWhenAbsent() throws {
        let snapshot = try decodeSnapshot()
        XCTAssertEqual(snapshot.accounts, [
            ConfigAccount(provider: "codex", name: "work", home: "~/.codex-work"),
            ConfigAccount(provider: "kimi", name: "personal", home: "~/.kimi-personal"),
        ])

        let legacy = """
        {
          "config_file": "/Users/x/.oct/config.yaml",
          "session_refresh_enabled": false,
          "session_refresh_interval": "weekly",
          "session_refresh_hour": 9,
          "tools": []
        }
        """
        let decoded = try JSONDecoder().decode(ConfigurationSnapshot.self, from: Data(legacy.utf8))
        XCTAssertEqual(decoded.accounts, [])
    }

    func testDraftRoundTripsAccountsThroughUpdatePayload() throws {
        let snapshot = try decodeSnapshot()
        var draft = ConfigurationDraft(snapshot: snapshot)

        draft.upsertAccount(ConfigAccount(provider: "qwen", name: "local", home: "~/qwen-local"))
        draft.removeAccount(id: "kimi:personal")

        let payload = draft.updatePayload()
        XCTAssertEqual(payload.accounts, [
            ConfigAccount(provider: "codex", name: "work", home: "~/.codex-work"),
            ConfigAccount(provider: "qwen", name: "local", home: "~/qwen-local"),
        ])

        let encoded = try JSONEncoder().encode(payload)
        let object = try XCTUnwrap(JSONSerialization.jsonObject(with: encoded) as? [String: Any])
        let accounts = try XCTUnwrap(object["accounts"] as? [[String: String]])
        XCTAssertEqual(accounts.first?["provider"], "codex")
        XCTAssertEqual(accounts.first?["name"], "work")
        XCTAssertEqual(accounts.first?["home"], "~/.codex-work")
    }

    func testUpsertReplacingOriginalSwapsIdentityWithoutDuplicates() throws {
        let snapshot = try decodeSnapshot()
        var draft = ConfigurationDraft(snapshot: snapshot)
        let original = snapshot.accounts[0]
        let renamed = ConfigAccount(provider: "codex", name: "office", home: "~/.codex-office")

        draft.upsertAccount(renamed, replacing: original)

        XCTAssertEqual(draft.accounts.map(\.id), ["kimi:personal", "codex:office"])
    }

    func testAccountEditMarksDraftUnsaved() async throws {
        let snapshot = try decodeSnapshot()
        let store = ConfigurationStore(snapshot: snapshot)
        store.draft = ConfigurationDraft(snapshot: snapshot)

        store.draft?.removeAccount(id: "codex:work")
        XCTAssertTrue(store.hasUnsavedChanges)

        store.revertDraft()
        XCTAssertFalse(store.hasUnsavedChanges)
    }

    func testNormalizedDerivesDefaultHomeAndLowercasesIdentity() {
        let derived = ConfigAccount.normalized(provider: " Codex ", name: " Work ", home: "  ")
        XCTAssertEqual(derived, ConfigAccount(provider: "codex", name: "work", home: "~/.codex-work"))

        let explicit = ConfigAccount.normalized(provider: "Kimi", name: "Personal", home: " ~/kimi-alt ")
        XCTAssertEqual(explicit, ConfigAccount(provider: "kimi", name: "personal", home: "~/kimi-alt"))
    }

    func testValidationMirrorsCLIAliasAndProviderRules() {
        let existing = [ConfigAccount(provider: "codex", name: "work", home: "~/.codex-work")]

        XCTAssertNil(ConfigAccount.validationError(
            provider: "codex", name: "work", home: "~/.codex-work",
            existing: [], replacing: nil
        ))
        XCTAssertNotNil(ConfigAccount.validationError(
            provider: "codex", name: "work", home: "~/.codex-other",
            existing: existing, replacing: nil
        ))
        XCTAssertNil(ConfigAccount.validationError(
            provider: "codex", name: "work", home: "~/.codex-work",
            existing: existing, replacing: existing[0]
        ))
        XCTAssertNil(ConfigAccount.validationError(
            provider: "codex", name: "han***o36", home: "~/.codex-masked",
            existing: existing, replacing: nil
        ))
        XCTAssertNotNil(ConfigAccount.validationError(
            provider: "claude", name: "work", home: "~/work",
            existing: existing, replacing: nil
        ))
        XCTAssertNotNil(ConfigAccount.validationError(
            provider: "codex", name: "has space", home: "~/work",
            existing: existing, replacing: nil
        ))
        XCTAssertNotNil(ConfigAccount.validationError(
            provider: "codex", name: "", home: "~/work",
            existing: existing, replacing: nil
        ))
        XCTAssertNotNil(ConfigAccount.validationError(
            provider: "codex", name: "-leading", home: "~/work",
            existing: existing, replacing: nil
        ))
    }

    func testReconnectSupportMatchesCLIProviders() {
        XCTAssertTrue(ConfigAccount(provider: "codex", name: "work", home: "~/a").supportsReconnect)
        XCTAssertTrue(ConfigAccount(provider: "kimi", name: "work", home: "~/a").supportsReconnect)
        XCTAssertTrue(ConfigAccount(provider: "grok", name: "work", home: "~/a").supportsReconnect)
        XCTAssertFalse(ConfigAccount(provider: "qwen", name: "work", home: "~/a").supportsReconnect)
        XCTAssertEqual(Set(ConfigAccount.supportedProviders), ["codex", "kimi", "qwen", "grok"])
    }
}
