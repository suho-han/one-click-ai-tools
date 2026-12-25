import Foundation

/// Public project pages shared by the popover and Settings.
@MainActor
enum ProjectLinks {
    static let repository = URL(string: "https://github.com/\(ReleaseUpdateMonitor.repo)")!
}
