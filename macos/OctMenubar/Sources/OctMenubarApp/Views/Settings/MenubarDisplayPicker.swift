import SwiftUI

/// The "Menu bar display" choice, shown as rendered menu bar examples of the
/// user's own usage instead of names.
struct MenubarDisplayPicker: View {
    @Binding var selection: MenubarTitleMode
    @ObservedObject var usageViewModel: UsageViewModel
    let usesColor: Bool
    @Environment(\.colorScheme) private var colorScheme

    /// Stands in until a refresh has delivered usage.
    static let sampleCards: [ProviderCard] = [("claude-code", 82), ("codex", 86), ("copilot", 80)].map { name, remaining in
        ProviderCard(
            name: name,
            status: .ok,
            metrics: [UsageMetric(label: "7d", value: "\(remaining)%", percent: Double(remaining))],
            message: nil
        )
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 4) {
            Text("Menu bar display")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(.secondary)
            HStack(spacing: 8) {
                ForEach(MenubarTitleMode.allCases) { mode in
                    choice(mode)
                }
            }
        }
    }

    private func choice(_ mode: MenubarTitleMode) -> some View {
        let live = usageViewModel.snapshot.providers
        let image = MenubarIcon.image(
            from: live.contains { !$0.metrics.isEmpty } ? live : Self.sampleCards,
            mode: mode,
            // Read only: the status item owns this choice.
            previous: UserDefaults.standard.string(forKey: MenubarPreferences.primaryProviderKey),
            usesColor: usesColor,
            isDark: colorScheme == .dark
        )
        let isSelected = selection == mode
        return Button {
            selection = mode
        } label: {
            Image(nsImage: image)
                .renderingMode(image.isTemplate ? .template : .original)
                .resizable()
                .scaledToFit()
                // Shrinks a long row to fit and never upscales.
                .frame(maxWidth: image.size.width, maxHeight: image.size.height)
                .foregroundStyle(.primary)
                .frame(maxWidth: .infinity, minHeight: OctStatusIcon.pointSize)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .fill(Color.primary.opacity(0.08))
                )
                .padding(8)
        }
        .buttonStyle(MenubarChoiceButtonStyle(isSelected: isSelected))
        .accessibilityLabel(mode.label)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .help(mode.label)
    }
}

/// Selection chrome matching the Settings tab buttons.
private struct MenubarChoiceButtonStyle: ButtonStyle {
    let isSelected: Bool

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 10, style: .continuous)
        let isHighlighted = isSelected || configuration.isPressed
        return configuration.label
            .background(
                shape.fill(
                    isHighlighted
                        ? Color.accentColor.opacity(0.24)
                        : Color(nsColor: .quaternaryLabelColor).opacity(0.15)
                )
            )
            .overlay(shape.stroke(isHighlighted ? Color.accentColor : .clear, lineWidth: isHighlighted ? 1 : 0))
            .contentShape(shape)
    }
}
