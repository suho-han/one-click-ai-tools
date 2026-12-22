import SwiftUI

enum MenubarPreferences {
    static let useProviderAccentColorsKey = "oct.menubar.useProviderAccentColors"
    static let sharedAlertThresholdKey = "oct.menubar.sharedAlertThreshold"
    static let automaticallyChecksForUpdatesKey = "oct.menubar.automaticallyChecksForUpdates"
    static let automaticallyInstallUpdatesKey = "oct.menubar.automaticallyInstallUpdates"
    /// Last provider shown in the menu bar icon (hysteresis across launches).
    static let primaryProviderKey = "oct.menubar.primaryProvider"
    /// Card name the single icon is pinned to; empty or missing = automatic.
    static let pinnedProviderKey = "oct.menubar.pinnedProvider"
}

@main
struct OctMenubarApp: App {
    @NSApplicationDelegateAdaptor(StatusBarController.self) private var statusBarController

    init() {
        // `--version` prints the stamped build version and exits before the
        // status item starts; `oct menubar doctor` uses it to surface a
        // helper that lags behind the oct binary.
        if CommandLine.arguments.contains("--version") {
            print("OctMenubarApp \(MenubarBuildVersion.version)")
            // This print is what keeps versionMarker's bytes alive in release
            // builds: an unreferenced static let is dead-stripped by WMO, and
            // doctor locates the helper version by scanning the binary for
            // that exact string (release.yml asserts it survived the build).
            print(MenubarBuildVersion.versionMarker)
            exit(0)
        }
    }

    var body: some Scene {
        Settings {
            // The status bar controller owns the app-wide ConfigurationStore;
            // the Settings scene observes that same instance so a save from
            // either side reaches the other. Its view model feeds the menu bar
            // display previews with the same live usage.
            SettingsView(
                configurationStore: statusBarController.configurationStore,
                usageViewModel: statusBarController.viewModel
            )
        }
    }
}
