import AppKit
import CoreGraphics
import SwiftUI

struct PopoverView: View {
    @ObservedObject var viewModel: UsageViewModel
    @ObservedObject var releaseMonitor: ReleaseUpdateMonitor

    private static let popoverWidth: CGFloat = 640
    /// The provider list scrolls beyond this height; the header and the
    /// actions below it always stay visible.
    static let maxListHeight: CGFloat = 460
    /// List height until the real one has been measured.
    private static let initialListHeight: CGFloat = 300

    private static let minDialogHeight: CGFloat = 320

    @State private var measuredListHeight: CGFloat = 0

    private let providerColumnSpacing: CGFloat = 10

    static func listHeight(measured: CGFloat) -> CGFloat {
        measured > 0 ? min(measured, maxListHeight) : initialListHeight
    }

    var body: some View {
        Group {
            if viewModel.snapshot.isPlaceholder {
                loadingPlaceholder
            } else {
                loadedContent
            }
        }
        .frame(width: Self.popoverWidth, alignment: .topLeading)
        .fixedSize(horizontal: false, vertical: true)
        // A popover with few cards is shorter than a dialog.
        .frame(minHeight: dialog == nil ? nil : Self.minDialogHeight, alignment: .top)
        .background(Color(nsColor: .windowBackgroundColor))
        .octDialog(dialog?.content) { dialog?.onChoice($0) }
    }

    /// The dialog over the popover and what its buttons do. One at a time;
    /// the next shows once this one's state is cleared.
    private var dialog: (content: OctDialog, onChoice: (Int) -> Void)? {
        if let error = viewModel.restartError {
            return (
                .failure(
                    title: "oct couldn't restart",
                    message: "It is still running as before. \(FailureAdvice.text(for: error))",
                    details: error
                ),
                { _ in viewModel.restartError = nil }
            )
        }
        if let error = viewModel.reconnectError {
            return (
                .failure(title: "Terminal couldn't be opened", details: error),
                { _ in viewModel.reconnectError = nil }
            )
        }
        if let error = viewModel.resetCreditError {
            return (
                .failure(
                    title: "The reset couldn't be confirmed",
                    // Never "try again" here: after a timeout the credit may
                    // already be gone, and a retry would spend another one.
                    message: "The credit may still have been used. Check the number of credits on the card before you try again.",
                    details: error
                ),
                { _ in viewModel.resetCreditError = nil }
            )
        }
        if let card = viewModel.pendingResetCreditCard {
            return (
                OctDialog(
                    kind: .warning,
                    title: "Reset \(card.name) usage now?",
                    message: "One of \(card.resetCredits ?? 0) remaining credits will be spent to clear this account's rate-limit windows immediately. Credits do not renew.",
                    buttons: [
                        .init(title: "Use 1 reset credit", role: .destructive),
                        .init(title: "Cancel", role: .cancel),
                    ]
                ),
                { $0 == 0 ? viewModel.confirmResetCredit() : viewModel.cancelResetCredit() }
            )
        }
        return nil
    }

    // First-load state: no placeholder provider cards, just a spinner between
    // the header and the actions, which already work.
    private var loadingPlaceholder: some View {
        VStack(alignment: .leading, spacing: 16) {
            HeaderView(snapshot: viewModel.snapshot, isRefreshing: viewModel.isRefreshing, releaseMonitor: releaseMonitor)
            Divider()
            VStack(spacing: 8) {
                DelayedProgressView()
                    .controlSize(.large)
                    .accessibilityHidden(true)
                Text("Loading usage…")
                    .font(.system(size: 12))
                    .foregroundStyle(.secondary)
            }
            .frame(maxWidth: .infinity)
            .frame(height: 160)
            Divider()
            footer
        }
        .padding(16)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var footer: some View {
        FooterActionsView(
            isRefreshing: viewModel.isRefreshing,
            isRestarting: viewModel.isRestarting,
            onRefresh: { viewModel.refresh() },
            onRestartHelper: { viewModel.restartHelper() }
        )
    }

    private var loadedContent: some View {
        let height = Self.listHeight(measured: measuredListHeight)
        let scrolls = measuredListHeight > height
        return VStack(alignment: .leading, spacing: 16) {
            HeaderView(snapshot: viewModel.snapshot, isRefreshing: viewModel.isRefreshing, releaseMonitor: releaseMonitor)
            if let refreshError = viewModel.refreshError {
                HStack(alignment: .firstTextBaseline, spacing: 6) {
                    Image(systemName: "exclamationmark.triangle.fill")
                    Text("Refresh failed: \(refreshError)")
                        .lineLimit(6)
                        .fixedSize(horizontal: false, vertical: true)
                }
                .font(.caption)
                .foregroundStyle(.orange)
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.orange.opacity(0.12), in: RoundedRectangle(cornerRadius: 8))
                .accessibilityElement(children: .combine)
                .accessibilityLabel("Refresh failed: \(refreshError)")
            }
            Divider()
            ScrollView(.vertical) {
                providerSection
                    .background(
                        GeometryReader { geometry in
                            Color.clear
                                .onAppear { measuredListHeight = geometry.size.height }
                                .onChange(of: geometry.size.height) { _, height in measuredListHeight = height }
                        }
                    )
            }
            .frame(height: height)
            .scrollIndicators(scrolls ? .visible : .hidden)
            .scrollDisabled(!scrolls)
            // Lets a hover bubble of the last card hang over the actions.
            .scrollClipDisabled(!scrolls)
            .zIndex(1)
            Divider()
            footer
        }
        .padding(16)
        .background(Color(nsColor: .windowBackgroundColor))
    }

    private var providerSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("Remaining usage")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(.secondary)
                Spacer()
                Text("\(viewModel.snapshot.providers.count)")
                    .font(.system(size: 12, weight: .semibold, design: .rounded))
                    .foregroundStyle(.secondary)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .accessibilityLabel("\(viewModel.snapshot.providers.count) providers")
                    .background(
                        Capsule().fill(Color(nsColor: .quaternaryLabelColor).opacity(0.15))
                    )
            }

            // LazyVGrid measures its children without a width proposal and
            // doesn't re-measure, so the cards' full-width usage rows reported
            // too little height and spilled past the card background.
            let providers = viewModel.snapshot.providers
            if providers.isEmpty {
                Text("No provider is selected. Choose the ones to show in Settings.")
                    .font(.system(size: 12))
                    .foregroundStyle(.secondary)
            }
            // Column widths were measured once in UsageSnapshot.from, so each
            // column fits its widest content and body updates skip re-measuring.
            let columnWidths = viewModel.snapshot.rowColumnWidths
            BalancedColumnsLayout(spacing: providerColumnSpacing) {
                providerCards(providers, columnWidths: columnWidths)
            }
        }
    }

    private func providerCards(_ providers: [ProviderCard], columnWidths: UsageRowMetrics.ColumnWidths) -> some View {
        ForEach(providers) { provider in
            Group {
                let isCodex = provider.name == "codex" || provider.name.hasPrefix("codex:")
                ProviderCardView(
                    provider: provider,
                    columnWidths: columnWidths,
                    isRefreshing: viewModel.isRefreshing,
                    isVisible: viewModel.isPopoverVisible,
                    onResetCreditTap: isCodex && provider.resetCreditTarget != nil && (provider.resetCredits ?? 0) > 0 ? { viewModel.requestResetCredit(for: provider) } : nil,
                    isSpendingResetCredit: viewModel.isSpendingResetCredit,
                    loadResetCreditDetails: isCodex ? { try await viewModel.fetchResetCreditDetails(for: provider) } : nil,
                    onReconnect: provider.canReconnect ? { viewModel.reconnect(provider) } : nil,
                    isOpeningReconnectTerminal: viewModel.isOpeningReconnectTerminal
                )
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
    }
}

/// Two equal columns. Each card, in order, goes to the column that is shorter
/// so far, so one tall card does not leave the other column half empty.
struct BalancedColumnsLayout: Layout {
    let spacing: CGFloat

    struct Slot: Equatable {
        let column: Int
        let y: CGFloat
    }

    static func arrange(heights: [CGFloat], spacing: CGFloat) -> (slots: [Slot], height: CGFloat) {
        var bottoms: [CGFloat] = [0, 0]
        var slots: [Slot] = []
        for height in heights {
            let column = bottoms[1] < bottoms[0] ? 1 : 0
            let y = bottoms[column] > 0 ? bottoms[column] + spacing : 0
            slots.append(Slot(column: column, y: y))
            bottoms[column] = y + height
        }
        return (slots, max(bottoms[0], bottoms[1]))
    }

    private func cardWidth(in width: CGFloat) -> CGFloat {
        max((width - spacing) / 2, 0)
    }

    private func measure(_ subviews: Subviews, columnWidth: CGFloat) -> [CGFloat] {
        subviews.map { $0.sizeThatFits(ProposedViewSize(width: columnWidth, height: nil)).height }
    }

    func sizeThatFits(proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) -> CGSize {
        let width = proposal.replacingUnspecifiedDimensions(by: CGSize(width: 608, height: 0)).width
        let heights = measure(subviews, columnWidth: cardWidth(in: width))
        return CGSize(width: width, height: Self.arrange(heights: heights, spacing: spacing).height)
    }

    func placeSubviews(in bounds: CGRect, proposal: ProposedViewSize, subviews: Subviews, cache: inout ()) {
        let columnWidth = cardWidth(in: bounds.width)
        let heights = measure(subviews, columnWidth: columnWidth)
        let slots = Self.arrange(heights: heights, spacing: spacing).slots
        for (index, subview) in subviews.enumerated() {
            let x = bounds.minX + CGFloat(slots[index].column) * (columnWidth + spacing)
            subview.place(
                at: CGPoint(x: x, y: bounds.minY + slots[index].y),
                proposal: ProposedViewSize(width: columnWidth, height: heights[index])
            )
        }
    }
}
