import SwiftUI

/// Providers section of the settings tab: the enable tiles with usage, priority
/// arrows, per-provider update buttons and version chips, and the manual
/// agent-update run with its schedule — all inside one card. Extracted from
/// SettingsConfigurationTab; state lives in the shared draft.
struct SettingsProvidersSection: View {
    @Binding var configDraft: ConfigurationDraft?
    @ObservedObject var usageViewModel: UsageViewModel
    let onDraftChange: () -> Void
    let toolUpdateStates: [String: ToolUpdateState]
    let isAgentUpdating: Bool
    let singleUpdateBinaries: Set<String>
    let agentUpdateProgress: AgentUpdateProgress?
    let versionChecks: [String: ToolVersionCheckState]
    let scheduleProblem: String?
    let onRunAgentUpdate: (Bool) -> Void
    let onUpdateProvider: (String) -> Void

    @State private var installPromptTools: [ConfigTool]?
    @AppStorage(MenubarPreferences.useProviderAccentColorsKey) private var usesColor = true
    @Environment(\.colorScheme) private var colorScheme

    private static let nodeDownloadURL = URL(string: "https://nodejs.org/en/download")!

    var body: some View {
        SettingsSectionCard(
            title: "Providers",
            systemImage: "person.2",
            description: "Choose usage providers and change execution priority with the arrow controls."
        ) {
            VStack(alignment: .leading, spacing: 8) {
                LabeledContent("Configuration file") {
                    Text(configDraft?.configFile ?? "")
                        .font(.system(size: 11))
                        .foregroundStyle(.secondary)
                        .lineLimit(2)
                        .multilineTextAlignment(.trailing)
                        .textSelection(.enabled)
                }

                Divider()

                VStack(spacing: 6) {
                    ForEach(Array((configDraft?.tools ?? []).enumerated()), id: \.element.id) { index, tool in
                        providerTile(tool, index: index)
                    }
                }

                if configDraft?.hasEnabledTool == false {
                    SettingsFeedbackMessage(
                        feedback: .informational("No provider is selected, so oct shows no usage."),
                        compact: true
                    )
                }

                Divider()

                agentUpdateSection
            }
        }
    }

    /// The toggle button lies behind the content instead of wrapping it, so
    /// the nested buttons stay real buttons. Passive parts let clicks fall
    /// through; parts with a tooltip keep hit testing and toggle themselves.
    private func providerTile(_ tool: ConfigTool, index: Int) -> some View {
        let cards = liveCards(for: tool)
        let usageCards = tool.enabled ? cards : []
        let tint = ProviderCard(name: tool.usageName, status: .ok, metrics: [], message: nil)
            .accentColor(useProviderAccentColors: usesColor)
        let toggle = {
            let binding = toolEnabledBinding(tool.binaryName)
            binding.wrappedValue.toggle()
        }
        return VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 6) {
                Image(systemName: tool.enabled ? "checkmark.circle.fill" : "circle")
                    .foregroundStyle(tool.enabled ? tint : Color.secondary)
                    .frame(width: Self.checkmarkWidth)
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                providerIcon(tool, card: cards.first)
                    .frame(width: OctStatusIcon.pointSize, height: OctStatusIcon.pointSize)
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                Text(tool.name)
                    .font(.system(size: 12, weight: .medium))
                    .lineLimit(1)
                    .allowsHitTesting(false)
                    .accessibilityHidden(true)
                // Without a chip this would leave an empty, unnamed button.
                if tool.version != nil || toolUpdateStates[tool.binaryName] != nil {
                    toolVersionChip(tool, state: toolUpdateStates[tool.binaryName])
                        .togglesTile(toggle)
                }

                providerUpdateButton(tool)
                    .blocksTileToggle()

                if toolUpdateStates[tool.binaryName] == .npmMissing {
                    nodeInstallLink(for: tool)
                }

                Spacer(minLength: 8)

                Text("#\(index + 1)")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(.secondary)
                    .frame(width: 28, alignment: .trailing)
                    .allowsHitTesting(false)

                HStack(spacing: 6) {
                    Button {
                        moveTool(tool.binaryName, by: -1)
                    } label: {
                        Image(systemName: "chevron.up")
                    }
                    .buttonStyle(.borderless)
                    .disabled(index == 0)
                    .accessibilityLabel("Move \(tool.name) up")

                    Button {
                        moveTool(tool.binaryName, by: 1)
                    } label: {
                        Image(systemName: "chevron.down")
                    }
                    .buttonStyle(.borderless)
                    .disabled(index == (configDraft?.tools.count ?? 0) - 1)
                    .accessibilityLabel("Move \(tool.name) down")
                }
                .blocksTileToggle()
            }

            ForEach(usageCards) { card in
                usageGroup(card, toggle: toggle)
            }
            .padding(.leading, Self.checkmarkWidth + OctStatusIcon.pointSize + 12)
        }
        .padding(.horizontal, 8)
        .padding(.vertical, 6)
        .frame(maxWidth: .infinity, alignment: .leading)
        .background {
            Button(action: toggle) {
                Color.clear.frame(maxWidth: .infinity, maxHeight: .infinity)
            }
            .buttonStyle(SettingsTileButtonStyle(isSelected: tool.enabled, tint: tint))
            .accessibilityLabel(tool.name)
            .accessibilityValue(usageCards.map(usageSummary).joined(separator: ", "))
            .accessibilityHint("Enables or disables this provider")
            .accessibilityAddTraits(tool.enabled ? .isSelected : [])
        }
    }

    private static let checkmarkWidth: CGFloat = 14

    /// The tool's own card first, then its account rows. The launch
    /// placeholder holds no usage.
    private func liveCards(for tool: ConfigTool) -> [ProviderCard] {
        let snapshot = usageViewModel.snapshot
        guard !snapshot.isPlaceholder else { return [] }
        let cards = snapshot.providers.filter { tool.ownsCard(named: $0.name) }
        return cards.filter { !$0.name.contains(":") } + cards.filter { $0.name.contains(":") }
    }

    @ViewBuilder
    private func providerIcon(_ tool: ConfigTool, card: ProviderCard?) -> some View {
        if let card {
            MenubarIconView(image: MenubarIcon.image(for: card, usesColor: usesColor, isDark: colorScheme == .dark))
        } else {
            Image(nsImage: ProviderLogo.image(for: tool.binaryName) ?? MenubarIcon.glyph(String(tool.name.prefix(1))))
                .renderingMode(.template)
                .resizable()
                .scaledToFit()
                .foregroundStyle(.secondary)
        }
    }

    /// Every usage window of one card, in columns that line up across tiles.
    private func usageGroup(_ card: ProviderCard, toggle: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 2) {
            if let account = accountName(card) {
                Text(account)
                    .font(.system(size: 10))
                    .foregroundStyle(.secondary)
                    .allowsHitTesting(false)
            }
            if card.metrics.isEmpty {
                let message = emptyUsageText(card)
                Text(message)
                    .font(.system(size: 10))
                    .foregroundStyle(.secondary)
                    .lineLimit(1)
                    .truncationMode(.tail)
                    .help(message)
                    .togglesTile(toggle)
            } else {
                LazyVGrid(
                    columns: Array(repeating: GridItem(.flexible(), spacing: 8, alignment: .leading), count: 4),
                    alignment: .leading,
                    spacing: 2
                ) {
                    ForEach(Array(card.metrics.enumerated()), id: \.offset) { _, metric in
                        usageCell(metric, toggle: toggle)
                    }
                }
            }
        }
        .accessibilityHidden(true)
    }

    @ViewBuilder
    private func usageCell(_ metric: UsageMetric, toggle: @escaping () -> Void) -> some View {
        let cell = HStack(spacing: 4) {
            Text(metric.windowLabel)
                .font(.system(size: 10))
                .foregroundStyle(.secondary)
                .lineLimit(1)
                .truncationMode(.middle)
            Text(metric.valueText)
                .font(.system(size: 10, weight: .semibold).monospacedDigit())
                .fixedSize()
        }
        if let resetText = metric.resetDateText ?? metric.resetsIn.map({ "Resets in \($0)" }) {
            cell
                .help(resetText)
                .togglesTile(toggle)
        } else {
            cell.allowsHitTesting(false)
        }
    }

    private func accountName(_ card: ProviderCard) -> String? {
        card.name.firstIndex(of: ":").map { String(card.name[card.name.index(after: $0)...]) }
    }

    private func emptyUsageText(_ card: ProviderCard) -> String {
        card.message.flatMap { $0.isEmpty ? nil : $0 } ?? "No usage data"
    }

    private func usageSummary(_ card: ProviderCard) -> String {
        let usage = card.metrics.isEmpty
            ? emptyUsageText(card)
            : card.metrics.map { "\($0.windowLabel) \($0.valueText)" }.joined(separator: ", ")
        return accountName(card).map { "\($0) \(usage)" } ?? usage
    }

    /// Installed-version chip next to a provider name. nil (older oct without
    /// `--probe-versions`) renders nothing; "" means probed but not installed.
    /// While a background agent update runs, the live state wins: Updating…
    /// (with a spinner), then Updated!/Latest for a beat, then back to the
    /// (new) version once the store clears the transient state.
    @ViewBuilder
    private func toolVersionChip(_ tool: ConfigTool, state: ToolUpdateState?) -> some View {
        if let state {
            updateStateChip(state, toolName: tool.name)
        } else if let version = tool.version {
            Text(version.isEmpty ? "Not installed" : "v\(version)")
                .font(.system(size: 10, weight: .medium).monospacedDigit())
                .foregroundStyle(ReadableTint(version.isEmpty ? Color(nsColor: .systemOrange) : .secondary))
                .padding(.horizontal, 5)
                .padding(.vertical, 1)
                .background(
                    Capsule(style: .continuous)
                        .fill(Color(nsColor: .quaternaryLabelColor).opacity(0.35))
                )
                .help(version.isEmpty ? "\(tool.name) is not installed; background updates skip it." : "\(tool.name) \(version)")
        }
    }

    private func updateStateChip(_ state: ToolUpdateState, toolName: String) -> some View {
        let label: String
        let color: Color
        var showsSpinner = false
        var helpText = ""
        switch state {
        case .updating:
            label = "Updating…"
            color = Color.accentColor
            showsSpinner = true
            helpText = "\(toolName) is being updated in the background."
        case .updated:
            label = "Updated!"
            color = Color(nsColor: .systemGreen)
            helpText = "\(toolName) was updated successfully."
        case .upToDate:
            label = "Latest"
            color = Color(nsColor: .systemGreen)
            helpText = "\(toolName) is already up to date."
        case .failed(let message):
            label = "Failed"
            color = Color(nsColor: .systemRed)
            helpText = "\(toolName) update failed: \(message)"
        case .npmMissing:
            label = "npm missing"
            color = Color(nsColor: .systemOrange)
            helpText = "npm was not found on PATH — install Node.js (link on the row) to update \(toolName)."
        }
        return HStack(spacing: 4) {
            if showsSpinner {
                ProgressView()
                    .controlSize(.mini)
            }
            Text(label)
        }
        .font(.system(size: 10, weight: .medium).monospacedDigit())
        .foregroundStyle(ReadableTint(color))
        .padding(.horizontal, 5)
        .padding(.vertical, 1)
        .background(
            Capsule(style: .continuous)
                .fill(color.opacity(0.14))
        )
        .help(helpText)
        .animation(.easeInOut(duration: 0.18), value: state)
    }

    /// Download affordance immediately right of the version chip: shown only
    /// when the version check found a known newer version. Managers without
    /// a query API (native updaters, install scripts) never show it — the
    /// run-all button below updates them. Clicking updates only this
    /// provider in the background; the chip takes over with Updating… while
    /// it runs. Not inside the tile's toggle button, so the click can never
    /// flip the enabled state. Row runs fly in parallel: another
    /// provider updating never disables this button (its own run hides it
    /// via the chip); only a run-all sweep — which owns every enabled
    /// provider — does.
    @ViewBuilder
    private func providerUpdateButton(_ tool: ConfigTool) -> some View {
        if isProviderUpdateOffered(tool) {
            Button {
                onUpdateProvider(tool.binaryName)
            } label: {
                Image(systemName: "arrow.down.circle")
                    .font(.system(size: 11, weight: .medium))
            }
            .buttonStyle(.borderless)
            .disabled(isAgentUpdating)
            .help(updateButtonHelp(tool))
            .accessibilityLabel("Update \(tool.name)")
        }
    }

    private func isProviderUpdateOffered(_ tool: ConfigTool) -> Bool {
        guard tool.supportsUpdate, let version = tool.version, !version.isEmpty else { return false }
        guard toolUpdateStates[tool.binaryName] == nil else { return false }
        return versionChecks[tool.binaryName]?.offersUpdate == true
    }

    private func updateButtonHelp(_ tool: ConfigTool) -> String {
        versionChecks[tool.binaryName]?.updateHelp ?? "Check and update this provider"
    }

    /// Manual run + schedule controls for agent-update, living inside the
    /// Providers card: the schedule drives `oct agent-update` (the update of
    /// exactly these providers) via the platform scheduler. The manual run
    /// happens in this app's background — no Terminal — with per-provider
    /// progress on the version chips above. Enabled providers whose probe
    /// says "not installed" get one confirmation dialog first.
    private var agentUpdateSection: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(spacing: 10) {
                Button {
                    requestAgentUpdateRun()
                } label: {
                    Label(
                        isAgentUpdating ? "Updating providers…" : "Update providers now",
                        systemImage: "arrow.triangle.down.circle"
                    )
                }
                .buttonStyle(.bordered)
                .disabled(
                    isAgentUpdating
                        || !singleUpdateBinaries.isEmpty
                        || (configDraft?.hasEnabledUpdateTool ?? false) == false
                )
                .animation(.easeInOut(duration: 0.18), value: isAgentUpdating)

                if let progress = agentUpdateProgress {
                    Text("\(progress.current)/\(progress.total)")
                        .font(.system(size: 11, weight: .medium).monospacedDigit())
                        .foregroundStyle(.secondary)
                }

                Text("Updates every enabled provider in the background.")
                    .font(.system(size: 11))
                    .foregroundStyle(.secondary)
            }
            .alert(
                "Install missing providers?",
                isPresented: Binding(
                    get: { installPromptTools != nil },
                    set: { if !$0 { installPromptTools = nil } }
                ),
                presenting: installPromptTools
            ) { tools in
                Button("Install and Update") {
                    onRunAgentUpdate(true)
                    installPromptTools = nil
                }
                Button("Update Installed Only") {
                    onRunAgentUpdate(false)
                    installPromptTools = nil
                }
                Button("Cancel", role: .cancel) {
                    installPromptTools = nil
                }
            } message: { tools in
                Text("These providers are not installed: \(tools.map(\.name).joined(separator: ", ")). Install them with their default method, then update?")
            }

            Picker("Update schedule", selection: agentUpdateScheduleBinding) {
                Text("Off").tag(AgentUpdateSchedule.offTag)
                ForEach(SessionRefreshIntervalOption.all) { option in
                    Text(option.label).tag(option.value)
                }
                if configDraft?.agentUpdateSchedule.isCustom == true {
                    Text("On (custom)").tag(AgentUpdateSchedule.customTag)
                }
            }

            if let scheduleProblem, configDraft?.agentUpdateSchedule.enabled == true {
                SettingsFeedbackMessage(feedback: .warning(scheduleProblem), compact: true)
            }

            if configDraft?.agentUpdateSchedule.usesHour == true {
                Stepper(value: agentUpdateHourBinding, in: 0...23) {
                    Text("Run at \(configDraft?.agentUpdateSchedule.hour ?? 9):00")
                }
            }
        }
    }

    /// Enabled providers the last probe reported as not installed (version
    /// "") need one confirmation before the background run installs them;
    /// nil versions (oct too old to probe) count as installed.
    private func requestAgentUpdateRun() {
        let missing = (configDraft?.tools ?? []).filter { $0.enabled && $0.supportsUpdate && $0.version == "" }
        guard !missing.isEmpty else {
            onRunAgentUpdate(false)
            return
        }
        installPromptTools = missing
    }

    /// Opens the Node.js download page: the fix for every npm-family update
    /// that could not run because npm itself is missing.
    private func nodeInstallLink(for tool: ConfigTool) -> some View {
        Link(destination: Self.nodeDownloadURL) {
            Image(systemName: "arrow.up.right.square")
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(ReadableTint(Color(nsColor: .systemOrange)))
        }
        .buttonStyle(.borderless)
        .help("npm was not found. Open nodejs.org to install Node.js (includes npm), then run the update again for \(tool.name).")
        .accessibilityLabel("Install Node.js to update \(tool.name)")
    }

    private var agentUpdateScheduleBinding: Binding<String> {
        Binding(
            get: { configDraft?.agentUpdateSchedule.pickerValue ?? AgentUpdateSchedule.offTag },
            set: {
                configDraft?.agentUpdateSchedule.setPickerValue($0)
                onDraftChange()
            }
        )
    }

    private var agentUpdateHourBinding: Binding<Int> {
        Binding(
            get: { configDraft?.agentUpdateSchedule.hour ?? 9 },
            set: {
                configDraft?.agentUpdateSchedule.hour = $0
                onDraftChange()
            }
        )
    }

    private func toolEnabledBinding(_ binaryName: String) -> Binding<Bool> {
        Binding(
            get: {
                configDraft?.tools.first(where: { $0.binaryName == binaryName })?.enabled ?? false
            },
            set: { enabled in
                configDraft?.setTool(binaryName, enabled: enabled)
                onDraftChange()
            }
        )
    }
    private func moveTool(_ binaryName: String, by offset: Int) {
        configDraft?.moveTool(binaryName, by: offset)
        onDraftChange()
    }}

private extension View {
    /// For parts with a tooltip, which would otherwise swallow the click. A
    /// button because a tap gesture does not fire on them.
    func togglesTile(_ toggle: @escaping () -> Void) -> some View {
        Button(action: toggle) { contentShape(Rectangle()) }
            .buttonStyle(.plain)
    }

    /// Swallows clicks a disabled button would let through to the tile; sits
    /// behind, so enabled buttons get theirs first.
    func blocksTileToggle() -> some View {
        background(Color.clear.contentShape(Rectangle()).onTapGesture {})
    }
}
