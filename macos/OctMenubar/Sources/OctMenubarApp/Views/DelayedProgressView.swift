import SwiftUI

/// Keep the loading label visible immediately without flashing a spinner
/// when a cached response arrives quickly. Reserve its space throughout.
struct DelayedProgressView: View {
    @State private var isVisible = false

    var body: some View {
        ProgressView()
            .opacity(isVisible ? 1 : 0)
            .accessibilityHidden(!isVisible)
            .task {
                do {
                    try await Task.sleep(for: .seconds(1))
                    isVisible = true
                } catch {
                    // The loading view was removed before the delay elapsed.
                }
            }
    }
}
