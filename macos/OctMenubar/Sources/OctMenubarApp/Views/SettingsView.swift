import SwiftUI

struct SettingsView: View {
    @State private var selectedTab: SettingsTab = .providers
    /// Missing providers that wait for an answer before the update runs.
    @State private var installPromptTools: [ConfigTool]?
    @ObservedObject var configurationStore: ConfigurationStore
    /// Only passed down; the Display tab observes it.
    let usageViewModel: UsageViewModel
    @StateObject private var feedbackStore = FeedbackStore(
        service: FeedbackService(endpoint: FeedbackService.configuredEndpoint())
    )

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            settingsHeader
            settingsTabs
            feedbackFooter
            unsavedChangesFooter
        }
        .navigationTitle(selectedTab.title)
        .padding(16)
        .frame(minWidth: 640, idealWidth: 640, maxWidth: 640, minHeight: 480, alignment: .topLeading)
        .overlay {
            if selectedTab != .about && configurationStore.isLoading && configurationStore.draft == nil {
                VStack(spacing: 8) {
                    DelayedProgressView()
                    Text("Loading configuration…")
                }
            }
        }
        .octDialog(dialog?.content) { dialog?.onChoice($0) }
        .onAppear {
            // Reload-on-open policy: picks up external (CLI) config changes.
            // The draft itself lives in the shared store, so closing and
            // reopening the window never discards unsaved edits. The version
            // check runs alongside it so the per-provider update buttons are
            // ready by the time the Providers rows render.
            Task {
                await configurationStore.loadDraft()
                await configurationStore.checkAgentVersions()
                await configurationStore.loadMenubarDaemonState()
            }
        }
        .onDisappear {
            // The run-outcome chips (Updated!/Latest/Failed) describe the
            // last run for this viewing session: closing the window clears
            // them so the next open starts from plain version strings.
            configurationStore.settingsWindowDidClose()
            installPromptTools = nil
        }
    }

    /// The dialog over the window and what its buttons do.
    private var dialog: (content: OctDialog, onChoice: (Int) -> Void)? {
        if let report = configurationStore.failureReport {
            return (
                .failure(title: report.title, details: report.message),
                { _ in configurationStore.dismissFailureReport() }
            )
        }
        if let tools = installPromptTools {
            return (
                OctDialog(
                    title: "Install missing providers?",
                    message: "These providers are not installed: \(tools.map(\.name).joined(separator: ", ")). Install them with their default method, then update?",
                    buttons: [
                        .init(title: "Install and update", role: .primary),
                        .init(title: "Update installed only", role: .secondary),
                        .init(title: "Cancel", role: .cancel),
                    ]
                ),
                { choice in
                    installPromptTools = nil
                    guard choice < 2 else { return }
                    Task { await configurationStore.runAgentUpdateNow(installMissing: choice == 0) }
                }
            )
        }
        return nil
    }

    private var settingsHeader: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("Settings · \(selectedTab.title)")
                .font(.system(size: 19, weight: .semibold))
            Text(selectedTab.summary)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(.secondary)
        }
    }

    private var settingsTabs: some View {
        VStack(alignment: .leading, spacing: 0) {
            SettingsTabSelector(selection: $selectedTab)

            SettingsConfigurationTab(
                selectedTab: selectedTab,
                usageViewModel: usageViewModel,
                configDraft: $configurationStore.draft,
                installPromptTools: $installPromptTools,
                isLoading: configurationStore.isLoading,
                releaseMonitor: .shared,
                feedbackStore: feedbackStore,
                toolUpdateStates: configurationStore.toolUpdateStates,
                isAgentUpdating: configurationStore.isAgentUpdating,
                singleUpdateBinaries: configurationStore.singleUpdateBinaries,
                agentUpdateProgress: configurationStore.agentUpdateProgress,
                versionChecks: configurationStore.versionChecks,
                onDraftChange: markConfigurationChanged,
                onLoad: { Task { await configurationStore.loadDraft() } },
                onRunAgentUpdate: { installMissing in
                    Task { await configurationStore.runAgentUpdateNow(installMissing: installMissing) }
                },
                onUpdateProvider: { binaryName in
                    Task { await configurationStore.runAgentUpdateNow(installMissing: false, onlyBinary: binaryName) }
                },
                onReconnectAccount: { account in
                    Task { await configurationStore.reconnectAccount(account) }
                },
                savedAccounts: configurationStore.snapshot?.accounts ?? [],
                sessionRefreshProblem: configurationStore.snapshot?.sessionRefreshProblem,
                agentUpdateProblem: configurationStore.snapshot?.agentUpdateProblem,
                menubarDaemonState: configurationStore.menubarDaemonState,
                onMenubarDaemonToggle: { enabled in
                    Task { await configurationStore.setMenubarDaemonEnabled(enabled) }
                }
            )
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
    }

    /// The result of the last action, outside the scrolling tab content so it
    /// is visible wherever that is scrolled to.
    @ViewBuilder
    private var feedbackFooter: some View {
        if let feedback = configurationStore.feedback, selectedTab != .about {
            SettingsFeedbackMessage(feedback: feedback)
                .transition(.opacity)
        }
    }

    /// Pinned to the window bottom (outside the scrolling tab content) and
    /// shown only while the draft differs from the loaded snapshot.
    @ViewBuilder
    private var unsavedChangesFooter: some View {
        if configurationStore.hasUnsavedChanges {
            VStack(spacing: 10) {
                Divider()
                HStack(spacing: 8) {
                    Image(systemName: "pencil.circle")
                        .foregroundStyle(Color.accentColor)
                    Text("Unsaved changes")
                        .font(.system(size: 12, weight: .medium))

                    if configurationStore.isSaving {
                        ProgressView()
                            .controlSize(.small)
                    }

                    Spacer(minLength: 0)

                    Button(action: revertConfiguration) {
                        Label("Revert", systemImage: "arrow.uturn.backward")
                    }
                    .buttonStyle(.bordered)
                    .disabled(configurationStore.isSaving)

                    Button(action: { Task { await configurationStore.saveDraft() } }) {
                        Label("Save changes", systemImage: "checkmark.circle")
                    }
                    .buttonStyle(.borderedProminent)
                    .disabled(configurationStore.isSaving)
                }
            }
        }
    }

    private func revertConfiguration() {
        configurationStore.revertDraft()
    }

    private func markConfigurationChanged() {
        // The pinned footer already says that there are unsaved changes.
        configurationStore.feedback = nil
    }
}
