import SwiftUI

/// Accounts card inside the Providers tab: lists the extra usage accounts
/// (codex, kimi, qwen, grok) from the shared settings draft, with add/edit/
/// remove plus Terminal reconnect for providers the CLI can re-login.
struct SettingsAccountsSection: View {
    @Binding var configDraft: ConfigurationDraft?
    let savedAccounts: [ConfigAccount]
    let onDraftChange: () -> Void
    let onReconnect: (ConfigAccount) -> Void

    @State private var editorSeed: AccountEditorSeed?

    var body: some View {
        let accounts = configDraft?.accounts ?? []
        SettingsSectionCard(
            title: "Accounts",
            systemImage: "person.crop.rectangle",
            description: "Manage extra usage accounts (codex, kimi, qwen, grok). Each account reads its own credential directory; saved credentials stay on disk when removed."
        ) {
            VStack(alignment: .leading, spacing: 8) {
                if accounts.isEmpty {
                    Text("No extra accounts registered.")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                } else {
                    ForEach(Array(accounts.enumerated()), id: \.element.id) { index, account in
                        accountRow(account)
                        if index < accounts.count - 1 {
                            Divider()
                        }
                    }
                }

                if !accounts.isEmpty {
                    Divider()
                }

                HStack(spacing: 8) {
                    Button {
                        editorSeed = AccountEditorSeed(original: nil)
                    } label: {
                        Label("Add account", systemImage: "plus")
                    }
                    .buttonStyle(.bordered)
                    .accessibilityLabel("Add usage account")

                    Spacer(minLength: 0)

                    Text("Saved with Save changes.")
                        .font(.system(size: 10.5))
                        .foregroundStyle(.secondary)
                }
            }
        }
        .sheet(item: $editorSeed) { seed in
            AccountEditorSheet(
                original: seed.original,
                existingAccounts: configDraft?.accounts ?? [],
                onSave: { account in
                    configDraft?.upsertAccount(account, replacing: seed.original)
                    onDraftChange()
                }
            )
        }
    }

    private func accountRow(_ account: ConfigAccount) -> some View {
        HStack(spacing: 10) {
            Image(systemName: "person.crop.circle")
                .font(.system(size: 14))
                .foregroundStyle(.secondary)

            VStack(alignment: .leading, spacing: 1) {
                Text(account.label)
                    .font(.system(size: 12, weight: .medium))
                Text(account.home)
                    .font(.system(size: 10.5))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .textSelection(.enabled)
            }

            Spacer(minLength: 8)

            if account.supportsReconnect {
                let isSaved = savedAccounts.contains(account)
                Button {
                    onReconnect(account)
                } label: {
                    Image(systemName: "arrow.clockwise")
                        .font(.system(size: 11, weight: .medium))
                }
                .buttonStyle(.borderless)
                .disabled(!isSaved)
                .help(isSaved
                    ? "Reconnect \(account.label) in Terminal"
                    : "Save changes before reconnecting \(account.label)")
                .accessibilityLabel("Reconnect \(account.label)")
            }

            Button {
                editorSeed = AccountEditorSeed(original: account)
            } label: {
                Image(systemName: "pencil")
                    .font(.system(size: 11, weight: .medium))
            }
            .buttonStyle(.borderless)
            .help("Edit \(account.label)")
            .accessibilityLabel("Edit \(account.label)")

            Button(role: .destructive) {
                configDraft?.removeAccount(id: account.id)
                onDraftChange()
            } label: {
                Image(systemName: "trash")
                    .font(.system(size: 11, weight: .medium))
            }
            .buttonStyle(.borderless)
            .help("Remove \(account.label) from config (saved credentials stay on disk)")
            .accessibilityLabel("Remove \(account.label)")
        }
    }
}

private struct AccountEditorSeed: Identifiable {
    let id = UUID()
    let original: ConfigAccount?
}

private struct AccountEditorSheet: View {
    let original: ConfigAccount?
    let existingAccounts: [ConfigAccount]
    let onSave: (ConfigAccount) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var provider: String
    @State private var name: String
    @State private var home: String
    @State private var errorMessage: String?

    init(original: ConfigAccount?, existingAccounts: [ConfigAccount], onSave: @escaping (ConfigAccount) -> Void) {
        self.original = original
        self.existingAccounts = existingAccounts
        self.onSave = onSave
        _provider = State(initialValue: original?.provider ?? "codex")
        _name = State(initialValue: original?.name ?? "")
        _home = State(initialValue: original?.home ?? "")
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 8) {
                Image(systemName: original == nil ? "person.crop.circle.badge.plus" : "person.crop.circle")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Color.accentColor)
                Text(original == nil ? "Add Account" : "Edit Account")
                    .font(.system(size: 15, weight: .semibold))
            }

            VStack(alignment: .leading, spacing: 10) {
                LabeledContent("Provider") {
                    Picker("Provider", selection: $provider) {
                        ForEach(ConfigAccount.supportedProviders, id: \.self) { value in
                            Text(ConfigAccount.providerLabels[value] ?? value).tag(value)
                        }
                    }
                    .labelsHidden()
                    .frame(width: 220)
                }

                LabeledContent("Name") {
                    TextField("work", text: $name)
                        .textFieldStyle(.roundedBorder)
                        .frame(width: 220)
                }

                LabeledContent("Home directory") {
                    TextField(ConfigAccount.suggestedHome(provider: provider, name: name), text: $home)
                        .textFieldStyle(.roundedBorder)
                        .frame(width: 220)
                }
            }

            Text("Leave Home empty to use \(ConfigAccount.suggestedHome(provider: provider, name: name)). Account names use lowercase letters, digits, '*', '-', '_' or '.' up to 32 characters.")
                .font(.system(size: 10.5))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)

            if let errorMessage {
                SettingsFeedbackMessage(feedback: .error(errorMessage), compact: true)
            }

            HStack(spacing: 8) {
                Spacer(minLength: 0)
                Button("Cancel", role: .cancel) {
                    dismiss()
                }
                .keyboardShortcut(.cancelAction)

                Button(original == nil ? "Add Account" : "Save Account") {
                    commit()
                }
                .keyboardShortcut(.defaultAction)
            }
        }
        .padding(18)
        .frame(width: 440)
    }

    private func commit() {
        if let error = ConfigAccount.validationError(
            provider: provider,
            name: name,
            home: home,
            existing: existingAccounts,
            replacing: original
        ) {
            errorMessage = error
            return
        }
        let account = ConfigAccount.normalized(provider: provider, name: name, home: home)
        onSave(account)
        dismiss()
    }
}
