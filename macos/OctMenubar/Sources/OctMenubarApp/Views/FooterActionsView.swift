import AppKit
import SwiftUI

struct FooterActionsView: View {
    let isRefreshing: Bool
    let isRestarting: Bool
    let onRefresh: () -> Void
    let onRestartHelper: () -> Void

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(spacing: 10) {
                actionButton(title: isRefreshing ? "Refreshing…" : "Refresh now", systemImage: "arrow.clockwise", emphasized: true, disabled: isRefreshing) {
                    onRefresh()
                }
                SettingsLink {
                    actionLabel(title: "Settings", systemImage: "gearshape", emphasized: false)
                }
                .buttonStyle(.plain)
            }

            HStack(spacing: 10) {
                actionButton(title: isRestarting ? "Restarting…" : "Restart oct", systemImage: "arrow.triangle.2.circlepath", disabled: isRestarting) {
                    onRestartHelper()
                }
                actionButton(title: "Quit oct", systemImage: "xmark.circle") {
                    NSApp.terminate(nil)
                }
            }
        }
    }

    private func actionButton(
        title: String,
        systemImage: String,
        emphasized: Bool = false,
        disabled: Bool = false,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            actionLabel(title: title, systemImage: systemImage, emphasized: emphasized)
        }
        .buttonStyle(.plain)
        .disabled(disabled)
        .opacity(disabled ? 0.6 : 1)
    }

    private func actionLabel(title: String, systemImage: String, emphasized: Bool) -> some View {
        Label(title, systemImage: systemImage)
            .font(.system(size: 12, weight: .semibold))
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 12)
            .padding(.vertical, 10)
            .background(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(emphasized ? Color.accentColor.opacity(0.15) : Color(nsColor: .controlBackgroundColor))
            )
    }
}
