import SwiftUI

/// Keep the provider or status hue, but give small labels more contrast
/// than the same tint used on charts and badge backgrounds.
struct ReadableTint: ShapeStyle {
    let color: Color

    init(_ color: Color) {
        self.color = color
    }

    func resolve(in environment: EnvironmentValues) -> Color {
        let rgb = color.resolve(in: environment)
        func channel(_ value: Float) -> Double {
            let clamped = min(max(Double(value), 0), 1)
            return environment.colorScheme == .dark ? 0.35 + 0.65 * clamped : 0.48 * clamped
        }
        return Color(.sRGB, red: channel(rgb.red), green: channel(rgb.green), blue: channel(rgb.blue))
    }
}
