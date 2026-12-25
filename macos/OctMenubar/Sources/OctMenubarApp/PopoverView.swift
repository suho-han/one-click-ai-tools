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
        .alert("Could Not Restart", isPresented: Binding(
            get: { viewModel.restartError != nil },
            set: { if !$0 { viewModel.restartError = nil } }
        )) {
            Button("Dismiss", role: .cancel) {}
        } message: {
            Text("oct is still running. \(viewModel.restartError ?? "")")
        }
        .alert("Could Not Open Terminal", isPresented: Binding(
            get: { viewModel.reconnectError != nil },
            set: { if !$0 { viewModel.reconnectError = nil } }
        )) {
            Button("Dismiss", role: .cancel) {}
        } message: {
            Text(viewModel.reconnectError ?? "")
        }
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
        withResetCreditAlerts(loadedLayout)
    }

    private var loadedLayout: some View {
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

    /// Confirmation and failure dialogs for the reset-credit spend. Both sit
    /// on the popover itself — the tap happens on a provider card's badge,
    /// but the decision (and any error) belongs to the whole window. The two
    /// are never active at once (a pending card OR an error), so chaining
    /// them on one node is safe.
    private func withResetCreditAlerts<V: View>(_ content: V) -> some View {
        content
            .alert(
                "Reset \(viewModel.pendingResetCreditCard?.name ?? "") usage now?",
                isPresented: Binding(
                    get: { viewModel.pendingResetCreditCard != nil },
                    set: { shown in if !shown { viewModel.cancelResetCredit() } }
                )
            ) {
                Button("Use 1 Reset Credit", role: .destructive) { viewModel.confirmResetCredit() }
                Button("Cancel", role: .cancel) {}
            } message: {
                Text("One of \(viewModel.pendingResetCreditCard?.resetCredits ?? 0) remaining credits will be spent to clear this account's rate-limit windows immediately. Credits do not renew.")
            }
            .alert(
                "Reset Failed",
                isPresented: Binding(
                    get: { viewModel.resetCreditError != nil },
                    set: { shown in if !shown { viewModel.resetCreditError = nil } }
                )
            ) {
                Button("Dismiss", role: .cancel) {}
            } message: {
                Text(viewModel.resetCreditError ?? "")
            }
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

            // Eager two-column layout (left column = even indices, matching
            // the old LazyVGrid's row-major fill). LazyVGrid measures its
            // children without a width proposal and doesn't re-measure, so
            // the cards' full-width usage rows reported too little height
            // and spilled past the card background. Provider counts are
            // small, so eager layout costs nothing and sizes correctly.
            let providers = viewModel.snapshot.providers
            if providers.isEmpty {
                Text("No provider is selected. Choose the ones to show in Settings.")
                    .font(.system(size: 12))
                    .foregroundStyle(.secondary)
            }
            // Column widths were measured once in UsageSnapshot.from, so each
            // column fits its widest content and body updates skip re-measuring.
            let columnWidths = viewModel.snapshot.rowColumnWidths
            HStack(alignment: .top, spacing: providerColumnSpacing) {
                providerColumn(providers.enumerated().filter { $0.offset.isMultiple(of: 2) }.map(\.element), columnWidths: columnWidths)
                providerColumn(providers.enumerated().filter { !$0.offset.isMultiple(of: 2) }.map(\.element), columnWidths: columnWidths)
            }
        }
    }

    private func providerColumn(_ providers: [ProviderCard], columnWidths: UsageRowMetrics.ColumnWidths) -> some View {
        VStack(alignment: .leading, spacing: providerColumnSpacing) {
            ForEach(providers) { provider in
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
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}
