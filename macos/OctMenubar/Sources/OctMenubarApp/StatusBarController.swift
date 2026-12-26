import AppKit
import Combine
import os
import SwiftUI

@MainActor
final class StatusBarController: NSObject, NSApplicationDelegate, NSPopoverDelegate {
    private static let logger = Logger(subsystem: "app.oct.menubar", category: "lifecycle")
    private let statusItem = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private let popover = NSPopover()
    // The app's single ConfigurationStore: the popover view model uses it
    // here, and OctMenubarApp hands the same instance to the Settings scene.
    let configurationStore = ConfigurationStore()
    // Also shared with the Settings scene, for its live menu bar previews.
    private(set) lazy var viewModel = UsageViewModel(service: OctCLIService(), configurationStore: configurationStore)
    private var cancellables: Set<AnyCancellable> = []
    private let releaseMonitor = ReleaseUpdateMonitor.shared
    private var updateStatusItem: UpdateStatusItemController?
    private var iconSnapshot = UsageSnapshot.placeholder
    private var renderedIcon: IconInputs?
    private var appearanceObservation: NSKeyValueObservation?

    private struct IconInputs: Equatable {
        struct Icon: Equatable {
            let name: String
            let remaining: Double?
        }

        let mode: MenubarTitleMode
        let icons: [Icon]
        let usesColor: Bool
        let isDark: Bool
    }

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.setActivationPolicy(.accessory)
        configureStatusItem()
        configurePopover()
        bindSnapshot()
        observeIconInputs()
        // The saved title mode decides the first icon; without this it would
        // stay on the default until the popover or Settings is opened.
        Task { await configurationStore.reload() }
        suppressAutoShownSettingsWindow()
        signalReadyIfRequested()
        updateStatusItem = UpdateStatusItemController(monitor: releaseMonitor)
        updateStatusItem?.start()
        releaseMonitor.start()
    }

    /// SwiftUI auto-shows the Settings window at launch when the app has no
    /// regular window; close it so only the status item appears. SettingsLink
    /// in the popover reopens it on demand. The window can materialize only
    /// after several run-loop ticks on slow launches, so the close attempts
    /// run for up to five seconds and log if they never succeeded.
    private func suppressAutoShownSettingsWindow() {
        // The window identifier's casing differs across macOS releases
        // ("settings" vs "Settings"); match both.
        let settingsWindowIDs: Set<String> = [
            "com_apple_SwiftUI_settings_window",
            "com_apple_SwiftUI_Settings_window",
        ]
        func closeAttempt(remaining: Int) {
            if closeSettingsWindow(identifiers: settingsWindowIDs) {
                return
            }
            if remaining <= 0 {
                Self.logger.error("Settings window never appeared to be closable; an empty settings window may be on screen")
                return
            }
            DispatchQueue.main.asyncAfter(deadline: .now() + 0.1) {
                closeAttempt(remaining: remaining - 1)
            }
        }
        closeAttempt(remaining: 50)
    }

    private func closeSettingsWindow(identifiers: Set<String>) -> Bool {
        var closed = false
        for window in NSApp.windows where identifiers.contains(window.identifier?.rawValue ?? "") {
            window.close()
            closed = true
        }
        return closed
    }

    private func configureStatusItem() {
        guard let button = statusItem.button else { return }
        button.image = OctStatusIcon.image
        button.imagePosition = .imageLeading
        button.title = ""
        button.setAccessibilityLabel(UsageSnapshot.placeholder.statusItemAccessibilityLabel)
        button.target = self
        button.action = #selector(togglePopover(_:))
    }

    private func configurePopover() {
        popover.behavior = .transient
        popover.animates = true
        popover.delegate = self
        let controller = NSHostingController(rootView: PopoverView(viewModel: viewModel, releaseMonitor: releaseMonitor))
        // The popover follows the measured height of its content.
        controller.sizingOptions = .preferredContentSize
        popover.contentViewController = controller
    }

    private func bindSnapshot() {
        viewModel.$snapshot
            .receive(on: RunLoop.main)
            .sink { [weak self] snapshot in
                self?.iconSnapshot = snapshot
                self?.updateIcon()
            }
            .store(in: &cancellables)
    }

    /// Re-render when the menu bar turns light/dark (it follows the
    /// wallpaper, so the button's appearance rather than NSApp's), the
    /// accent color preference changes or the title mode is saved.
    private func observeIconInputs() {
        appearanceObservation = statusItem.button?.observe(\.effectiveAppearance) { [weak self] _, _ in
            Task { @MainActor in self?.updateIcon() }
        }
        NotificationCenter.default.publisher(for: UserDefaults.didChangeNotification)
            .receive(on: RunLoop.main)
            .sink { [weak self] _ in self?.updateIcon() }
            .store(in: &cancellables)
        // @Published emits before the value lands; hop a run loop turn.
        configurationStore.$snapshot
            .receive(on: RunLoop.main)
            .sink { [weak self] _ in self?.updateIcon() }
            .store(in: &cancellables)
    }

    private func updateIcon() {
        guard let button = statusItem.button else { return }
        let defaults = UserDefaults.standard
        let previous = defaults.string(forKey: MenubarPreferences.primaryProviderKey)
        let primary = PrimaryProvider.select(from: iconSnapshot.providers, previous: previous)
        // Placeholder and error snapshots keep the stored choice.
        if let primary, primary.name != previous {
            defaults.set(primary.name, forKey: MenubarPreferences.primaryProviderKey)
        }

        let mode = configurationStore.snapshot?.menubarTitleMode ?? .oct
        let usesColor = defaults.object(forKey: MenubarPreferences.useProviderAccentColorsKey) as? Bool ?? true
        let isDark = button.effectiveAppearance.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua
        // `previous` is the name just chosen, so `.oct` draws `primary`.
        let current = primary?.name ?? previous
        let pinned = defaults.string(forKey: MenubarPreferences.pinnedProviderKey)
        let shown = MenubarIcon.shownCards(from: iconSnapshot.providers, mode: mode, previous: current, pinned: pinned)

        let usage = shown.compactMap { card -> String? in
            guard let metric = card.gaugeMetric, let remaining = metric.percent else { return nil }
            let window = metric.isWeekly ? "weekly" : metric.label
            return "\(card.name) \(window) \(Int(remaining.rounded()))% remaining"
        }
        // The compact label already lists every provider; don't read it twice.
        let summary = mode == .compact && !usage.isEmpty ? "oct usage" : iconSnapshot.statusItemAccessibilityLabel
        button.setAccessibilityLabel(([summary] + usage).joined(separator: ", "))

        let inputs = IconInputs(
            mode: mode,
            icons: shown.map { IconInputs.Icon(name: $0.name, remaining: $0.gaugeMetric?.percent) },
            usesColor: usesColor,
            isDark: isDark
        )
        guard inputs != renderedIcon else { return }
        renderedIcon = inputs
        button.image = MenubarIcon.image(
            from: iconSnapshot.providers,
            mode: mode,
            previous: current,
            pinned: pinned,
            usesColor: usesColor,
            isDark: isDark
        )
    }

    private func signalReadyIfRequested() {
        guard let path = ProcessInfo.processInfo.environment["OCT_MENUBAR_READY_FILE"],
              !path.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
        else {
            return
        }
        do {
            try "ready\n".write(toFile: path, atomically: true, encoding: .utf8)
        } catch {
            // A silent failure would stall the parent `oct menubar` wait
            // until its own timeout with no diagnostic anywhere.
            FileHandle.standardError.write(
                Data("oct-menubar: failed to write ready file \(path): \(error)\n".utf8)
            )
        }
    }

    @objc
    private func togglePopover(_ sender: AnyObject?) {
        guard let button = statusItem.button else { return }
        if popover.isShown {
            popover.performClose(sender)
            return
        }
        // Reload-on-open policy: pick up external (CLI) config changes.
        Task { await self.configurationStore.reload() }
        Task { await self.releaseMonitor.checkIfStale() }
        popover.show(relativeTo: button.bounds, of: button, preferredEdge: .minY)
        NSApp.activate(ignoringOtherApps: true)
    }

    func popoverDidShow(_ notification: Notification) {
        viewModel.setPopoverVisible(true)
    }

    func popoverDidClose(_ notification: Notification) {
        viewModel.setPopoverVisible(false)
        // A question about spending a credit must not wait for the next open.
        viewModel.cancelResetCredit()
    }
}
