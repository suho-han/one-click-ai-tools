import AppKit

/// The status item image for a title mode. Shared by the menu bar and the
/// Settings previews so both always draw the same thing; it reads no defaults.
enum MenubarIcon {
    static let spacing: CGFloat = 4

    /// The cards that get an icon: the pinned or else primary provider for
    /// `.oct`, every card with usage data for `.compact`.
    static func shownCards(
        from cards: [ProviderCard],
        mode: MenubarTitleMode,
        previous: String?,
        pinned: String?
    ) -> [ProviderCard] {
        switch mode {
        case .oct:
            // A pin holds even without usage data; a card that is gone
            // (provider disabled) falls back to the automatic pick.
            if let pinned, !pinned.isEmpty, let card = cards.first(where: { $0.name == pinned }) {
                return [card]
            }
            return PrimaryProvider.select(from: cards, previous: previous).map { [$0] } ?? []
        case .compact:
            return cards.filter { !$0.metrics.isEmpty }
        }
    }

    /// The icon of one card, as the menu bar draws it.
    static func image(for card: ProviderCard, usesColor: Bool, isDark: Bool) -> NSImage {
        image(from: [card], mode: .oct, previous: nil, pinned: card.name, usesColor: usesColor, isDark: isDark)
    }

    static func image(
        from cards: [ProviderCard],
        mode: MenubarTitleMode,
        previous: String?,
        pinned: String?,
        usesColor: Bool,
        isDark: Bool
    ) -> NSImage {
        let icons = shownCards(from: cards, mode: mode, previous: previous, pinned: pinned).map { card in
            OctStatusIcon.providerImage(
                logo: ProviderLogo.image(for: card.name) ?? glyph(card.compactLabel),
                color: usesColor ? NSColor(card.accentColor(useProviderAccentColors: true)) : nil,
                remaining: card.gaugeMetric?.percent,
                isDark: isDark
            )
        }
        guard let first = icons.first else {
            return OctStatusIcon.image
        }
        return icons.count == 1 ? first : row(icons)
    }

    private static func row(_ icons: [NSImage]) -> NSImage {
        let side = OctStatusIcon.pointSize
        let step = side + spacing
        let size = NSSize(width: step * CGFloat(icons.count) - spacing, height: side)
        let image = NSImage(size: size, flipped: false) { _ in
            for (index, icon) in icons.enumerated() {
                icon.draw(in: NSRect(x: step * CGFloat(index), y: 0, width: side, height: side))
            }
            return true
        }
        image.isTemplate = icons.allSatisfy(\.isTemplate)
        image.accessibilityDescription = "oct"
        return image
    }

    /// Stands in for the logo of a provider without one. Black like the logo
    /// assets; providerImage tints it.
    static func glyph(_ letter: String) -> NSImage {
        NSImage(size: NSSize(width: 64, height: 64), flipped: false) { rect in
            let base = NSFont.systemFont(ofSize: 64, weight: .bold)
            let font = base.fontDescriptor.withDesign(.rounded)
                .flatMap { NSFont(descriptor: $0, size: 64) } ?? base
            let text = NSAttributedString(string: letter, attributes: [.font: font, .foregroundColor: NSColor.black])
            let width = text.size().width
            // Center the cap height, not the line box; draw(at:) takes the
            // bottom of the line box, which sits |descender| below the baseline.
            let baseline = rect.midY - font.capHeight / 2
            text.draw(at: NSPoint(x: rect.midX - width / 2, y: baseline + font.descender))
            return true
        }
    }
}
