import SwiftUI

/// The "Menu bar display" choice, shown as rendered menu bar examples of the
/// user's own usage instead of names.
struct MenubarDisplayPicker: View {
    @Binding var selection: MenubarTitleMode
    @ObservedObject var usageViewModel: UsageViewModel
    let usesColor: Bool
    /// Applies immediately, unlike `selection`, which waits for Save changes.
    @AppStorage(MenubarPreferences.pinnedProviderKey) private var pinned = ""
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
            // A row of its own so a wrapped caption cannot push one card down.
            HStack(alignment: .top, spacing: 8) {
                ForEach(MenubarTitleMode.allCases) { mode in
                    heading(mode)
                }
            }
            // The buttons already speak the title and caption.
            .accessibilityHidden(true)
            HStack(spacing: 8) {
                ForEach(MenubarTitleMode.allCases) { mode in
                    choice(mode)
                }
            }
            if selection == .oct {
                providerChoice
            }
        }
    }

    private func heading(_ mode: MenubarTitleMode) -> some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(mode.label)
                .font(.system(size: 11, weight: .medium))
            Text(caption(mode))
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
        }
        .fixedSize(horizontal: false, vertical: true)
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func caption(_ mode: MenubarTitleMode) -> String {
        switch mode {
        case .oct:
            return "Shows a single icon."
        case .compact:
            return "Shows an icon for every provider."
        }
    }

    /// Card names that can be pinned. The launch placeholder and the "oct"
    /// error card are not providers.
    private var liveNames: [String] {
        let snapshot = usageViewModel.snapshot
        guard !snapshot.isPlaceholder else { return [] }
        return snapshot.providers.map(\.name).filter { $0 != "oct" }
    }

    private var providerChoice: some View {
        let live = liveNames
        // A pin without a live card keeps its tile, so the selection shows.
        let names = pinned.isEmpty || live.contains(pinned) ? live : live + [pinned]
        return VStack(alignment: .leading, spacing: 4) {
            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 8), count: 2), spacing: 6) {
                automaticTile
                ForEach(names, id: \.self) { name in
                    providerTile(name, card: live.contains(name)
                        ? usageViewModel.snapshot.providers.first { $0.name == name }
                        : nil)
                }
            }
            Text(pinned.isEmpty
                ? "Follows the provider whose weekly usage rose most in the last 24 hours."
                : "Always shows this provider.")
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
        }
        .padding(.top, 4)
    }

    private var automaticTile: some View {
        tile(isSelected: pinned.isEmpty, accessibilityLabel: "Most used recently") {
            pinned = ""
        } content: {
            Image(systemName: "sparkles")
                .frame(width: OctStatusIcon.pointSize, height: OctStatusIcon.pointSize)
            tileName("Most used recently")
            Spacer(minLength: 0)
        }
    }

    private func providerTile(_ name: String, card: ProviderCard?) -> some View {
        let image = card.map {
            MenubarIcon.image(for: $0, usesColor: usesColor, isDark: colorScheme == .dark)
        } ?? OctStatusIcon.image
        let value = card?.gaugeMetric?.remainingText
        return tile(
            isSelected: pinned == name,
            tint: ProviderCard(name: name, status: .ok, metrics: [], message: nil)
                .accentColor(useProviderAccentColors: usesColor),
            accessibilityLabel: value.map { "\(name), \($0) remaining" } ?? name
        ) {
            pinned = name
        } content: {
            MenubarIconView(image: image)
                .frame(width: OctStatusIcon.pointSize, height: OctStatusIcon.pointSize)
            tileName(name)
            Spacer(minLength: 4)
            Text(value ?? "–")
                .font(.system(size: 11).monospacedDigit())
                .foregroundStyle(.secondary)
                .fixedSize()
        }
    }

    private func tile<Content: View>(
        isSelected: Bool,
        tint: Color? = nil,
        accessibilityLabel: String,
        action: @escaping () -> Void,
        @ViewBuilder content: () -> Content
    ) -> some View {
        Button(action: action) {
            HStack(spacing: 6, content: content)
                .padding(.horizontal, 8)
                .padding(.vertical, 6)
                .frame(maxWidth: .infinity)
        }
        .buttonStyle(SettingsTileButtonStyle(isSelected: isSelected, tint: tint))
        .accessibilityLabel(accessibilityLabel)
        .accessibilityAddTraits(isSelected ? .isSelected : [])
    }

    private func tileName(_ name: String) -> some View {
        Text(name)
            .font(.system(size: 11, weight: .medium))
            .lineLimit(1)
            .truncationMode(.middle)
    }

    private func choice(_ mode: MenubarTitleMode) -> some View {
        let live = usageViewModel.snapshot.providers
        let image = MenubarIcon.image(
            from: live.contains { !$0.metrics.isEmpty } ? live : Self.sampleCards,
            mode: mode,
            // Read only: the status item owns this choice.
            previous: UserDefaults.standard.string(forKey: MenubarPreferences.primaryProviderKey),
            pinned: pinned,
            usesColor: usesColor,
            isDark: colorScheme == .dark
        )
        let isSelected = selection == mode
        return Button {
            selection = mode
        } label: {
            MenubarIconView(image: image)
                .frame(maxWidth: .infinity, minHeight: OctStatusIcon.pointSize)
                .padding(.horizontal, 8)
                .padding(.vertical, 4)
                .background(
                    RoundedRectangle(cornerRadius: 5, style: .continuous)
                        .fill(Color.primary.opacity(0.08))
                )
                .padding(8)
        }
        .buttonStyle(SettingsTileButtonStyle(isSelected: isSelected))
        .accessibilityLabel(mode.label)
        .accessibilityHint(caption(mode))
        .accessibilityAddTraits(isSelected ? .isSelected : [])
        .help(mode.label)
    }
}
