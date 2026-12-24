import SwiftUI

struct HeaderView: View {
    let snapshot: UsageSnapshot
    let isRefreshing: Bool
    @ObservedObject var releaseMonitor: ReleaseUpdateMonitor
    @ObservedObject private var installer: ReleaseUpdateInstaller

    init(snapshot: UsageSnapshot, isRefreshing: Bool, releaseMonitor: ReleaseUpdateMonitor) {
        self.snapshot = snapshot
        self.isRefreshing = isRefreshing
        self.releaseMonitor = releaseMonitor
        self.installer = releaseMonitor.installer
    }

    var body: some View {
        HStack(spacing: 6) {
            Image(nsImage: OctStatusIcon.headerImage)
                .accessibilityHidden(true)
            HStack(alignment: .firstTextBaseline, spacing: 6) {
                Text(snapshot.title)
                    .font(.system(size: 19, weight: .semibold))
                Text(Self.versionLabel)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(.secondary)
                Link(destination: ProjectLinks.repository) {
                    Image(systemName: "star")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(.secondary)
                }
                .buttonStyle(.plain)
                .help("Star one-click-ai-tools on GitHub")
                .accessibilityLabel("Star one-click-ai-tools on GitHub")
                if let update = releaseMonitor.availableUpdate {
                    updateButton(update)
                }
            }
            Spacer()
            if snapshot.statusItemTitle != "oct" {
                statusPill
            }
            if !snapshot.isPlaceholder {
                VStack(alignment: .trailing, spacing: 2) {
                    if snapshot.lastRefreshLabel != "-" {
                        Text("Last refresh \(snapshot.lastRefreshLabel)")
                    }
                    HStack(spacing: 4) {
                        if isRefreshing {
                            ProgressView().controlSize(.mini)
                        } else {
                            Image(systemName: "clock")
                        }
                        Text(snapshot.autoRefreshLabel)
                    }
                    .accessibilityElement(children: .ignore)
                    .accessibilityLabel("Auto refresh every \(snapshot.autoRefreshLabel)")
                    .accessibilityValue(isRefreshing ? "Refreshing" : "")
                }
                .font(.system(size: 11))
                .monospacedDigit()
                .foregroundStyle(.secondary)
                .lineLimit(1)
            }
        }
    }

    /// The running helper's version, shown small beside the title so the
    /// panel doubles as the "which release am I on" answer.
    private static var versionLabel: String {
        let raw = MenubarBuildVersion.version
        return raw == "dev" || raw.hasPrefix("v") ? raw : "v\(raw)"
    }

    private func updateButton(_ update: ReleaseUpdate) -> some View {
        Button {
            installer.requestUpdate(to: update)
        } label: {
            Text("⬇️ update")
                .font(.system(size: 11, weight: .semibold))
                .padding(.horizontal, 8)
                .padding(.vertical, 3)
                .background(Capsule().fill(Color.accentColor.opacity(0.18)))
        }
        .buttonStyle(.plain)
        .disabled(installer.isUpdating)
        .help(installer.isUpdating ? "oct update is running" : "A newer oct release (\(update.tag)) is available — confirm oct update")
        .accessibilityLabel("Update available; confirm oct update")
    }

    private var statusPill: some View {
        Text(snapshot.statusItemTitle.replacingOccurrences(of: "oct", with: "").trimmingCharacters(in: .whitespaces))
            .font(.system(size: 11, weight: .bold, design: .rounded))
            .foregroundStyle(.secondary)
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(
                Capsule().fill(Color(nsColor: .quaternaryLabelColor).opacity(0.15))
            )
    }

}
