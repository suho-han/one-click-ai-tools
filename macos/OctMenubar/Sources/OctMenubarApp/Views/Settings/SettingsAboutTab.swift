import SwiftUI

struct SettingsAboutTab: View {
    @ObservedObject var releaseMonitor: ReleaseUpdateMonitor
    @ObservedObject var feedbackStore: FeedbackStore
    @ObservedObject private var installer: ReleaseUpdateInstaller

    private static let sponsorURL = URL(string: "https://github.com/sponsors/suho-han")!

    init(releaseMonitor: ReleaseUpdateMonitor, feedbackStore: FeedbackStore) {
        self.releaseMonitor = releaseMonitor
        self.feedbackStore = feedbackStore
        self.installer = releaseMonitor.installer
    }

    var body: some View {
        SettingsSectionCard(
            title: "one-click-tools",
            systemImage: "info.circle",
            description: "AI CLI usage, updates, and alerts from your menu bar."
        ) {
            LabeledContent("App version") {
                HStack(spacing: 8) {
                    Text(Self.versionLabel)
                        .textSelection(.enabled)
                    Link(destination: ProjectLinks.repository) {
                        Label("Star", systemImage: "star")
                            .font(.system(size: 11, weight: .medium))
                    }
                    .help("Star one-click-ai-tools on GitHub")
                    .accessibilityLabel("Star one-click-ai-tools on GitHub")
                }
            }
        }

        SettingsSectionCard(
            title: "Updates",
            systemImage: "arrow.down.circle",
            description: "Control how this app checks for and installs releases."
        ) {
            Toggle("Automatically check for updates", isOn: Binding(
                get: { releaseMonitor.automaticallyChecksForUpdates },
                set: { releaseMonitor.setAutomaticallyChecksForUpdates($0) }
            ))
            Toggle("Automatically install updates", isOn: Binding(
                get: { releaseMonitor.automaticallyInstallUpdates },
                set: { releaseMonitor.setAutomaticallyInstallUpdates($0) }
            ))
            Text("Checks GitHub Releases every 6 hours. With automatic install, a newer release runs oct update on its own; otherwise the update prompt asks before anything runs.")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
            Divider()
            HStack(spacing: 8) {
                Button {
                    Task { await releaseMonitor.checkNow(manual: true) }
                } label: {
                    HStack(spacing: 6) {
                        if releaseMonitor.isChecking {
                            ProgressView().controlSize(.small)
                        } else {
                            Image(systemName: "arrow.clockwise")
                        }
                        Text(releaseMonitor.isChecking ? "Checking…" : "Check for updates")
                    }
                }
                .buttonStyle(.bordered)
                .disabled(!releaseMonitor.canCheckForUpdates || releaseMonitor.isChecking || installer.isUpdating)

                if let update = releaseMonitor.availableUpdate {
                    Button {
                        installer.requestUpdate(to: update)
                    } label: {
                        Label("Update to \(update.tag)…", systemImage: "arrow.down.circle")
                    }
                    .buttonStyle(.bordered)
                    .disabled(installer.isUpdating || releaseMonitor.isChecking)
                }
                Spacer(minLength: 0)
            }
            updateCheckStatus
        }

        SettingsSectionCard(
            title: "Project",
            systemImage: "link",
            description: "Source code and ways to support development."
        ) {
            Link(destination: ProjectLinks.repository) {
                Label("GitHub repository", systemImage: "chevron.left.forwardslash.chevron.right")
            }
            Link(destination: Self.sponsorURL) {
                Label("Sponsor on GitHub", systemImage: "heart")
            }
            Divider()
            Text("Feedback")
                .font(.headline)
            Text("Only the text you submit is sent and retained for 90 days. Usage analytics settings do not affect feedback. Do not include passwords, API keys, or personal information.")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
            TextEditor(text: $feedbackStore.message)
                .font(.body)
                .frame(minHeight: 100)
                .overlay(RoundedRectangle(cornerRadius: 4).stroke(.separator))
                .accessibilityLabel("Feedback message")
                .disabled(feedbackStore.isSubmitting)
            HStack {
                Text("\(feedbackStore.messageByteCount) / 4000 bytes")
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
                Spacer()
                Button {
                    Task { await feedbackStore.submit() }
                } label: {
                    HStack {
                        if feedbackStore.isSubmitting {
                            ProgressView().controlSize(.small)
                        }
                        Text(feedbackStore.isSubmitting ? "Sending…" : "Send feedback")
                    }
                }
                .disabled(!feedbackStore.canSubmit)
            }
            if !feedbackStore.isAvailable {
                SettingsFeedbackMessage(
                    feedback: .informational("Feedback is unavailable in this build."),
                    compact: true
                )
            } else if feedbackStore.messageByteCount > 4000 {
                SettingsFeedbackMessage(
                    feedback: .warning("Feedback must be 4000 UTF-8 bytes or fewer."),
                    compact: true
                )
            }
            if let status = feedbackStore.status {
                SettingsFeedbackMessage(feedback: status, compact: true)
            }
        }
    }

    @ViewBuilder
    private var updateCheckStatus: some View {
        if !releaseMonitor.canCheckForUpdates {
            Text("Update checks are unavailable in dev builds.")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        } else if releaseMonitor.isChecking {
            Text("Checking GitHub Releases…")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        } else if let update = releaseMonitor.availableUpdate {
            Label("A newer release (\(update.tag)) is available.", systemImage: "arrow.down.circle.fill")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Color.accentColor)
            if let error = releaseMonitor.lastCheckError {
                SettingsFeedbackMessage(
                    feedback: .warning("Last check failed: \(error)"),
                    compact: true
                )
            }
        } else if let error = releaseMonitor.lastCheckError {
            SettingsFeedbackMessage(
                feedback: .error("Update check failed: \(error)"),
                compact: true
            )
        } else if releaseMonitor.lastCheckedAt != nil {
            Label("This app is up to date.", systemImage: "checkmark.circle.fill")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(ReadableTint(Color(nsColor: .systemGreen)))
        } else if !releaseMonitor.automaticallyChecksForUpdates {
            Text("Automatic checks are off. Use Check for updates to check now.")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        } else {
            Text("Not checked yet.")
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
        }
    }

    private static var versionLabel: String {
        let raw = MenubarBuildVersion.version
        return raw == "dev" || raw.hasPrefix("v") ? raw : "v\(raw)"
    }
}
