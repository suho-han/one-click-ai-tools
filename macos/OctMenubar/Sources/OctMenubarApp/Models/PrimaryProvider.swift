/// Picks the provider whose logo and weekly gauge the menu bar icon shows.
enum PrimaryProvider {
    /// Activity lead (percentage points) a challenger needs to replace the
    /// current provider; stops the icon flickering between close providers.
    static let switchMargin = 1.0

    static func select(from cards: [ProviderCard], previous: String?) -> ProviderCard? {
        let candidates = cards.filter { ProviderLogo.image(for: $0.name) != nil && !$0.metrics.isEmpty }
        guard var leader = candidates.first else {
            return nil
        }
        // Strict ">" keeps the first card in the list on ties.
        for card in candidates.dropFirst() where (card.activity24h ?? 0) > (leader.activity24h ?? 0) {
            leader = card
        }
        let leaderActivity = leader.activity24h ?? 0

        if let current = candidates.first(where: { $0.name == previous }) {
            let currentActivity = current.activity24h ?? 0
            let closeRace = currentActivity > 0 && leaderActivity - currentActivity < switchMargin
            return leaderActivity <= 0 || closeRace ? current : leader
        }
        guard leaderActivity <= 0 else {
            return leader
        }
        for card in candidates.dropFirst() where (card.weeklyRemainingPercent ?? 101) < (leader.weeklyRemainingPercent ?? 101) {
            leader = card
        }
        return leader
    }
}
