import AppKit
import Combine
import Foundation
import SwiftUI

@MainActor
final class UsageViewModel: ObservableObject {
    @Published private(set) var snapshot: UsageSnapshot
    /// Last refresh error while a successful snapshot is still displayed.
    @Published private(set) var refreshError: String?
    @Published private(set) var isRefreshing = false
    /// Mirrors the popover's shown state so card animations stay paused
    /// while the panel is closed.
    @Published private(set) var isPopoverVisible = false
    @Published private(set) var isSpendingResetCredit = false
    /// Card whose reset-credits badge was tapped — drives the confirmation
    /// alert. Nil when no confirmation is pending.
    @Published var pendingResetCreditCard: ProviderCard?
    /// Failure reported by the reset-credit command.
    @Published var resetCreditError: String?
    @Published var reconnectError: String?
    @Published private(set) var isOpeningReconnectTerminal = false
    @Published private(set) var isRestarting = false
    /// Why a restart was not started; the running app stays open.
    @Published var restartError: String?

    /// After a stream failure, wait before spawning another watch helper so
    /// an older CLI that does not understand --watch is not respawned every
    /// minute; the one-shot fetch path runs in the meantime.
    static let streamRetryCooldown: TimeInterval = 15 * 60

    private let service: OctCLIService
    private let configurationStore: ConfigurationStore
    private let usesUsageStream: Bool
    private var refreshTimer: Timer?
    private var timerInterval: TimeInterval?
    private var lastRefresh: Date?
    /// A configuration change landed during a refresh that started before it.
    private var needsAnotherRefresh = false
    /// Opening the popover refreshes usage older than this, or older than the
    /// refresh rate when that is shorter.
    static let staleOnOpenAge: TimeInterval = 5 * 60
    private var usageSettings: UsageSettings?

    /// The part of the configuration that decides which cards exist.
    private struct UsageSettings: Equatable {
        let tools: [String]
        let accounts: [ConfigAccount]

        init(_ configuration: ConfigurationSnapshot) {
            tools = configuration.tools.filter(\.enabled).map(\.binaryName)
            accounts = configuration.accounts
        }
    }
    private var configurationCancellable: AnyCancellable?
    private var streamClient: UsageStreamClient?
    private var streamActive = false
    private var streamRetryAfter: Date?
    /// Guards the refresh completion path: only the newest generation may
    /// publish, so a late result from a wedged refresh (watchdog already
    /// fired) cannot resurrect stale data or clobber a newer refresh.
    private var generation = 0
    private var watchdogTask: Task<Void, Never>?
    /// False until the first successful refresh; failures before that show
    /// the full error snapshot, later failures keep the last good data.
    private var hasSuccessfulSnapshot = false

    init(service: OctCLIService, configurationStore: ConfigurationStore, usesUsageStream: Bool = true) {
        self.service = service
        self.configurationStore = configurationStore
        self.usesUsageStream = usesUsageStream
        self.snapshot = .placeholder
        // A configuration save (settings or external reload) reschedules the
        // refresh timer so the new interval applies immediately. Subscribing
        // to $snapshot (fires after the value lands) keeps the reschedule
        // from reading the stale interval via objectWillChange.
        configurationCancellable = configurationStore.$snapshot
            .receive(on: RunLoop.main)
            .sink { [weak self] configuration in
                self?.configurationDidChange(configuration)
            }
        scheduleRefreshTimer()
        // Initial load: start the resident watch helper (whose first fetch
        // arrives over stdout) or fall back to a one-shot fetch.
        refresh(now: Date(), requestStream: false)
    }

    func setPopoverVisible(_ visible: Bool) {
        guard isPopoverVisible != visible else { return }
        isPopoverVisible = visible
        let limit = min(currentRefreshInterval(), Self.staleOnOpenAge)
        if visible, lastRefresh.map({ Date().timeIntervalSince($0) >= limit }) ?? true {
            refresh()
        }
    }

    private func configurationDidChange(_ configuration: ConfigurationSnapshot?) {
        scheduleRefreshTimer()
        guard let configuration else { return }
        let settings = UsageSettings(configuration)
        defer { usageSettings = settings }
        guard let usageSettings, usageSettings != settings else { return }
        if isRefreshing {
            needsAnotherRefresh = true
        } else {
            refresh()
        }
    }

    func refresh(now: Date = Date()) {
        refresh(now: now, requestStream: true)
    }

    private func refresh(now: Date, requestStream: Bool) {
        guard !isRefreshing, !isSpendingResetCredit else { return }
        if usesUsageStream {
            if !streamActive {
                startUsageStream()
            }
            if streamActive {
                isRefreshing = true
                generation += 1
                armWatchdog(generation: generation)
                if requestStream {
                    streamClient?.requestRefresh()
                }
                return
            }
        }
        isRefreshing = true
        generation += 1
        let refreshGeneration = generation
        let configuration = configurationStore.snapshot
        armWatchdog(generation: refreshGeneration)
        Task.detached(priority: .userInitiated) { [service] in
            do {
                let refreshed = try await service.fetchUsageSnapshot(configuration: configuration, now: now)
                await MainActor.run { [weak self] in
                    self?.finishRefresh(generation: refreshGeneration, outcome: .success(refreshed))
                }
            } catch {
                await MainActor.run { [weak self] in
                    self?.finishRefresh(generation: refreshGeneration, outcome: .failure(error.localizedDescription))
                }
            }
        }
    }

    /// Completion deadline: runProcess bounds its subprocess waits, but any
    /// single hang must never wedge the menubar (a stuck refresh once left
    /// isRefreshing true forever and every later refresh was dropped by the
    /// guard above). The watchdog fails this refresh and re-arms the
    /// timer-driven cycle; a late-landing result is discarded by the
    /// generation guard.
    private func armWatchdog(generation refreshGeneration: Int) {
        let refreshDeadline = service.refreshDeadline
        watchdogTask?.cancel()
        watchdogTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: UInt64(refreshDeadline * 1_000_000_000))
            guard !Task.isCancelled else { return }
            self?.finishRefresh(
                generation: refreshGeneration,
                outcome: .failure("usage refresh did not finish within \(Int(refreshDeadline))s; it will retry on the next cycle")
            )
        }
    }

    private func startUsageStream() {
        guard usesUsageStream, !streamActive else { return }
        if let retryAfter = streamRetryAfter, Date() < retryAfter { return }
        let client = service.makeUsageStreamClient()
        client.onSnapshot = { [weak self] response in
            self?.handleStreamSnapshot(response)
        }
        client.onTermination = { [weak self] message in
            self?.handleStreamTermination(message)
        }
        do {
            try client.start()
            streamClient = client
            streamActive = true
        } catch {
            streamClient = nil
            streamActive = false
            streamRetryAfter = Date().addingTimeInterval(Self.streamRetryCooldown)
        }
    }

    private func handleStreamSnapshot(_ response: UsageResponse) {
        let configuration = configurationStore.snapshot
        let fresh = UsageSnapshot.from(
            response: response,
            refreshDate: Date(),
            refreshInterval: configuration?.refreshInterval ?? service.refreshInterval,
            titleMode: configuration?.menubarTitleMode ?? .oct
        )
        if isRefreshing {
            finishRefresh(generation: generation, outcome: .success(fresh))
        } else {
            publish(fresh)
        }
    }

    private func publish(_ fresh: UsageSnapshot) {
        let now = Date()
        var next = fresh
        if hasSuccessfulSnapshot, let lastRefresh {
            next = fresh.keepingLastGood(from: snapshot, measuredAt: lastRefresh, now: now)
        }
        // Settings may have changed while the request was in flight.
        next.autoRefreshLabel = DurationFormatter.label(for: currentRefreshInterval())
        snapshot = next
        lastRefresh = now
        hasSuccessfulSnapshot = true
        refreshError = nil
    }

    private func handleStreamTermination(_ message: String) {
        guard streamClient != nil else { return }
        streamClient = nil
        streamActive = false
        streamRetryAfter = Date().addingTimeInterval(Self.streamRetryCooldown)
        // A refresh waiting on the stream must not sit until the watchdog:
        // clear it and fall back to the one-shot path immediately.
        if isRefreshing {
            watchdogTask?.cancel()
            watchdogTask = nil
            isRefreshing = false
            generation += 1
        }
        refresh()
    }

    /// Stops the resident stream helper without publishing an error (used by
    /// tests and app teardown).
    func stopUsageStream() {
        streamClient?.stop()
        streamClient = nil
        streamActive = false
    }

    private enum RefreshOutcome {
        case success(UsageSnapshot)
        case failure(String)
    }

    /// Single completion gate for refreshes: the newest generation wins,
    /// publishing always cancels the watchdog and resets isRefreshing.
    private func finishRefresh(generation refreshGeneration: Int, outcome: RefreshOutcome) {
        guard isRefreshing, refreshGeneration == generation else { return }
        generation += 1
        watchdogTask?.cancel()
        watchdogTask = nil
        switch outcome {
        case .success(let fresh):
            publish(fresh)
        case .failure(let message):
            if hasSuccessfulSnapshot {
                refreshError = message
                snapshot = snapshot.droppingExpiredLastGood()
            } else {
                snapshot = .error(message: message, refreshInterval: currentRefreshInterval())
            }
        }
        isRefreshing = false
        if needsAnotherRefresh {
            needsAnotherRefresh = false
            refresh()
        }
    }

    func reconnect(_ provider: ProviderCard) {
        guard provider.canReconnect, !isOpeningReconnectTerminal else { return }
        isOpeningReconnectTerminal = true
        Task {
            defer { isOpeningReconnectTerminal = false }
            do {
                try await service.reconnectInTerminal(provider: provider.name)
            } catch {
                reconnectError = error.localizedDescription
            }
        }
    }

    func fetchResetCreditDetails(for card: ProviderCard) async throws -> [ResetCreditDetail] {
        try await service.fetchResetCreditDetails(provider: card.name, target: card.resetCreditTarget)
    }

    /// Arms the reset-credit confirmation for one card. The spend only
    /// happens if the user confirms the alert.
    func requestResetCredit(for card: ProviderCard) {
        guard !isSpendingResetCredit, !isRefreshing, pendingResetCreditCard == nil,
              resetCreditError == nil, (card.resetCredits ?? 0) > 0,
              let target = card.resetCreditTarget, !target.isEmpty else { return }
        pendingResetCreditCard = card
    }

    func cancelResetCredit() {
        pendingResetCreditCard = nil
    }

    /// Block further spends until the command and its post-attempt refresh
    /// finish. Refresh even after an error: a timed-out spend may have landed.
    func confirmResetCredit() {
        guard let card = pendingResetCreditCard, let target = card.resetCreditTarget,
              !target.isEmpty, !isSpendingResetCredit else { return }
        isSpendingResetCredit = true
        pendingResetCreditCard = nil
        Task {
            do {
                _ = try await service.consumeResetCredit(provider: card.name, target: target)
            } catch {
                resetCreditError = error.localizedDescription
            }
            isSpendingResetCredit = false
            refresh()
        }
    }

    /// Stops this helper and starts a fresh detached one. The replacement is
    /// already queued in a detached shell when this returns, so terminating
    /// right away cannot leave the menubar down; a spawn failure surfaces as
    /// action feedback instead of quitting, and so does an oct that no longer
    /// runs.
    func restartHelper() {
        guard !isRestarting else { return }
        isRestarting = true
        Task {
            defer { isRestarting = false }
            do {
                try await service.verifyRunnable()
                try service.restartHelperDetached()
            } catch {
                restartError = error.localizedDescription
                return
            }
            NSApp.terminate(nil)
        }
    }

    private func currentRefreshInterval() -> TimeInterval {
        configurationStore.snapshot?.refreshInterval ?? service.refreshInterval
    }

    private func scheduleRefreshTimer() {
        let interval = currentRefreshInterval()
        // Every settings or popover reload lands here. Restarting the timer
        // each time would keep pushing the next refresh back.
        guard timerInterval != interval else { return }
        timerInterval = interval
        refreshTimer?.invalidate()
        let label = DurationFormatter.label(for: interval)
        if !snapshot.isPlaceholder, snapshot.autoRefreshLabel != label {
            snapshot.autoRefreshLabel = label
        }
        refreshTimer = Timer.scheduledTimer(withTimeInterval: interval, repeats: true) { [weak self] _ in
            Task { @MainActor in
                self?.refresh()
            }
        }
        if let refreshTimer {
            RunLoop.main.add(refreshTimer, forMode: .common)
        }
    }
}
