import Foundation

enum MenubarTitleMode: String, Codable, CaseIterable, Identifiable {
    case oct
    case compact

    var id: String { rawValue }

    var label: String {
        switch self {
        case .oct:
            return "One provider"
        case .compact:
            // One icon per provider; the raw value predates that.
            return "All providers"
        }
    }

    init(from decoder: Decoder) throws {
        // A newer CLI may report a title mode this helper does not know; fall
        // back instead of failing the whole snapshot decode. The app updates
        // the CLI before restarting the helper, so "new oct + old helper" is
        // a real window and tolerant decoding is what keeps the popover and
        // Settings alive in it.
        let raw = try decoder.singleValueContainer().decode(String.self)
        self = MenubarTitleMode(rawValue: raw) ?? .oct
    }
}

struct SessionRefreshIntervalOption: Equatable, Identifiable {
    let value: String
    let label: String
    let usesHour: Bool

    var id: String { value }

    static let all: [SessionRefreshIntervalOption] = [
        SessionRefreshIntervalOption(value: "1h", label: "Hourly", usesHour: false),
        SessionRefreshIntervalOption(value: "6h", label: "Every 6 hours", usesHour: false),
        SessionRefreshIntervalOption(value: "12h", label: "Every 12 hours", usesHour: false),
        SessionRefreshIntervalOption(value: "daily", label: "Daily", usesHour: true),
        SessionRefreshIntervalOption(value: "weekly", label: "Weekly", usesHour: true),
    ]

    static func option(for value: String) -> SessionRefreshIntervalOption {
        all.first { $0.value == value } ?? all[0]
    }

    static func usesHour(_ value: String) -> Bool {
        option(for: value).usesHour
    }
}


struct ConfigTool: Codable, Equatable, Identifiable {
    let name: String
    let binaryName: String
    var enabled: Bool
    /// Installed version, present only in snapshots that probed for it
    /// (`config list --json --probe-versions`, used by the settings load).
    /// nil = the installed oct is too old to report versions; "" = probed but
    /// not installed. Synthesized Codable decoding reads optionals with
    /// decodeIfPresent, so older snapshots decode unchanged.
    var version: String?
    /// The CLI marks usage-only providers false. Missing on older CLI
    /// snapshots defaults to the previous installable-tool behavior.
    var canUpdate: Bool? = nil

    var supportsUpdate: Bool { canUpdate ?? true }

    var id: String { binaryName }

    enum CodingKeys: String, CodingKey {
        case name
        case binaryName = "binary_name"
        case enabled
        case version
        case canUpdate = "can_update"
    }
}

extension ConfigTool {
    /// The provider name internal/usage reports for this tool.
    var usageName: String {
        switch binaryName {
        case "claude":
            return "claude-code"
        case "agy":
            return "antigravity"
        case "cursor-agent":
            return "cursor"
        case "mmx":
            return "minimax"
        default:
            return binaryName
        }
    }

    /// Account rows are "<name>:<account>". A fetch that hits the CLI's
    /// deadline is labelled with the binary name, so that matches too.
    func ownsCard(named cardName: String) -> Bool {
        [usageName, binaryName].contains { cardName == $0 || cardName.hasPrefix($0 + ":") }
    }
}

/// The platform scheduler's persisted agent-update schedule, mirrored from
/// the oct snapshot (`agent_update_schedule`). `interval` is empty when the
/// schedule is off or its interval cannot be recovered from the platform
/// (hand-edited schedules) — that state round-trips unchanged instead of
/// being rewritten to a guessed value.
struct AgentUpdateSchedule: Codable, Equatable {
    var enabled: Bool
    var interval: String
    var hour: Int

    static let off = AgentUpdateSchedule(enabled: false, interval: "", hour: 9)

    enum CodingKeys: String, CodingKey {
        case enabled
        case interval
        case hour
    }

    init(enabled: Bool, interval: String, hour: Int) {
        self.enabled = enabled
        self.interval = interval
        self.hour = hour
    }

    /// Tolerant decoding: snapshots from an older oct CLI carry no
    /// `agent_update_schedule`.
    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            enabled: try container.decodeIfPresent(Bool.self, forKey: .enabled) ?? false,
            interval: try container.decodeIfPresent(String.self, forKey: .interval) ?? "",
            hour: try container.decodeIfPresent(Int.self, forKey: .hour) ?? 9
        )
    }

    /// Sentinel picker tag for "on with an unrecoverable interval".
    static let customTag = "custom"
    /// Sentinel picker tag for "off".
    static let offTag = "off"

    var isCustom: Bool { enabled && interval.isEmpty }

    /// Picker tag for the current state: off, a concrete interval, or the
    /// custom sentinel for an enabled-but-unknown schedule.
    var pickerValue: String {
        guard enabled else { return Self.offTag }
        return interval.isEmpty ? Self.customTag : interval
    }

    /// Applies a picker tag. "custom" keeps the interval empty so an unknown
    /// schedule round-trips instead of being rewritten.
    mutating func setPickerValue(_ value: String) {
        if value == Self.offTag {
            self = .off
            return
        }
        enabled = true
        if value != Self.customTag {
            interval = value
        }
    }

    var usesHour: Bool { SessionRefreshIntervalOption.usesHour(interval) }
}

struct AlertThresholds: Codable, Equatable {
    var defaultThreshold: Double
    var fiveHours: Double
    var sevenDays: Double
    var monthly: Double

    enum CodingKeys: String, CodingKey {
        case defaultThreshold = "default"
        case fiveHours = "5h"
        case sevenDays = "7d"
        case monthly = "1m"
    }

    static let goDefaults = AlertThresholds(defaultThreshold: 80, fiveHours: 80, sevenDays: 80, monthly: 80)

    init(
        defaultThreshold: Double,
        fiveHours: Double,
        sevenDays: Double,
        monthly: Double
    ) {
        self.defaultThreshold = defaultThreshold
        self.fiveHours = fiveHours
        self.sevenDays = sevenDays
        self.monthly = monthly
    }

    var hasSharedWindows: Bool {
        fiveHours == defaultThreshold && sevenDays == defaultThreshold && monthly == defaultThreshold
    }

    /// Tolerant decoding: snapshots from an older oct CLI carry no `1m`
    /// (and legacy ones may omit other window keys), and the alerts screen
    /// must still load instead of failing with a missing-data error.
    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let defaults = AlertThresholds.goDefaults
        self.init(
            defaultThreshold: try container.decodeIfPresent(Double.self, forKey: .defaultThreshold) ?? defaults.defaultThreshold,
            fiveHours: try container.decodeIfPresent(Double.self, forKey: .fiveHours) ?? defaults.fiveHours,
            sevenDays: try container.decodeIfPresent(Double.self, forKey: .sevenDays) ?? defaults.sevenDays,
            monthly: try container.decodeIfPresent(Double.self, forKey: .monthly) ?? defaults.monthly
        )
    }
}

struct AlertSettings: Codable, Equatable {
    var enabled: Bool
    var thresholdPercent: Double
    var cooldownMinutes: Int
    var quietUntil: String
    var thresholds: AlertThresholds

    static let goDefaults = AlertSettings(
        enabled: false,
        thresholdPercent: 80,
        cooldownMinutes: 360,
        quietUntil: "",
        thresholds: .goDefaults
    )

    /// Preset quiet timer durations in hours, mirroring the Go CLI choices.
    static let quietChoices: [Int] = [1, 2, 4, 6, 12]

    /// Preset cooldown durations in minutes offered by the settings picker.
    /// Every preset satisfies the CLI payload contract (positive, ≤ 24h).
    static let cooldownChoices: [Int] = [15, 30, 60, 120, 180, 360, 720, 1440]

    /// Picker choices for cooldown: the presets plus the configured value when
    /// the CLI wrote a custom duration, so an out-of-preset selection still
    /// has a matching tag instead of rendering as a blank menu item.
    static func cooldownMenuChoices(current: Int) -> [Int] {
        guard current > 0, !cooldownChoices.contains(current) else { return cooldownChoices }
        return (cooldownChoices + [current]).sorted()
    }

    /// Human label for a cooldown duration: minutes below an hour, otherwise
    /// hours with a single decimal for fractional values ("15 min", "6 hr",
    /// "1.5 hr").
    static func cooldownLabel(for minutes: Int) -> String {
        guard minutes >= 60 else { return "\(minutes) min" }
        let hours = Double(minutes) / 60
        if hours == hours.rounded() {
            return "\(Int(hours)) hr"
        }
        return String(format: "%.1f hr", hours)
    }

    /// Maps a quiet_until timestamp to the picker bucket shown for it: 0 when
    /// the timer is off or expired, otherwise the smallest preset covering the
    /// remaining time. Purely cosmetic — the settings save round-trips
    /// quiet_until itself and only rewrites it when the picker changes.
    static func quietChoiceHours(for quietUntil: String, now: Date = Date()) -> Int {
        guard let until = parseQuietUntil(quietUntil), until > now else { return 0 }
        let remainingHours = until.timeIntervalSince(now) / 3600
        for choice in quietChoices where remainingHours <= Double(choice) {
            return choice
        }
        return quietChoices.last!
    }

    /// Builds the quiet_until value the Go config stores: an RFC3339 timestamp
    /// N hours from now, or an empty string when the timer is off.
    static func quietUntilString(armingHours hours: Int, now: Date = Date()) -> String {
        guard hours > 0 else { return "" }
        return ISO8601DateFormatter().string(from: now.addingTimeInterval(Double(hours) * 3600))
    }

    static func parseQuietUntil(_ raw: String) -> Date? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }
        return ISO8601DateFormatter().date(from: trimmed)
    }

    enum CodingKeys: String, CodingKey {
        case enabled
        case thresholdPercent = "threshold_percent"
        case cooldownMinutes = "cooldown_minutes"
        case quietUntil = "quiet_until"
        case thresholds
    }

    init(
        enabled: Bool,
        thresholdPercent: Double,
        cooldownMinutes: Int,
        quietUntil: String,
        thresholds: AlertThresholds
    ) {
        self.enabled = enabled
        self.thresholdPercent = thresholdPercent
        self.cooldownMinutes = cooldownMinutes
        self.quietUntil = quietUntil
        self.thresholds = thresholds
    }

    /// Slider stops are 5%, 10%, …, 95%, and the CLI's 99% ceiling.
    /// Existing off-step configuration values remain untouched until edited.
    static func sliderThreshold(for raw: Double) -> Double {
        if raw >= 97 { return 99 }
        return min(max((raw / 5).rounded() * 5, 5), 95)
    }

    mutating func setSharedThreshold(_ percent: Double) {
        thresholdPercent = percent
        thresholds = AlertThresholds(
            defaultThreshold: percent,
            fiveHours: percent,
            sevenDays: percent,
            monthly: percent
        )
    }

    /// Tolerant decoding: snapshots from an older oct CLI carry no
    /// `quiet_until` (they still had quiet_hours/timezone), and the alerts
    /// screen must still load instead of failing with a missing-data error.
    /// `critical_percent` was removed from the payload; older Go snapshots
    /// that still carry it decode fine because extra keys are ignored.
    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        let defaults = AlertSettings.goDefaults
        self.init(
            enabled: try container.decodeIfPresent(Bool.self, forKey: .enabled) ?? defaults.enabled,
            thresholdPercent: try container.decodeIfPresent(Double.self, forKey: .thresholdPercent) ?? defaults.thresholdPercent,
            cooldownMinutes: try container.decodeIfPresent(Int.self, forKey: .cooldownMinutes) ?? defaults.cooldownMinutes,
            quietUntil: try container.decodeIfPresent(String.self, forKey: .quietUntil) ?? "",
            thresholds: try container.decodeIfPresent(AlertThresholds.self, forKey: .thresholds) ?? defaults.thresholds
        )
    }
}

/// One extra usage account registered under `accounts.<provider>` in
/// `~/.oct/config.yaml`. The Settings draft edits this list and sends it back
/// through `config update --payload`; reserved key/env entries are never
/// exposed to this surface so they cannot be overwritten.
struct ConfigAccount: Codable, Equatable, Identifiable {
    var provider: String
    var name: String
    var home: String

    var id: String { "\(provider):\(name)" }
    var label: String { "\(provider):\(name)" }

    /// Providers whose accounts can be logged in again through
    /// `oct menubar reconnect <provider>:<name>`.
    var supportsReconnect: Bool {
        provider == "codex" || provider == "kimi" || provider == "grok"
    }

    static let supportedProviders = ["codex", "kimi", "qwen", "grok"]
    static let providerLabels: [String: String] = [
        "codex": "Codex",
        "kimi": "Kimi",
        "qwen": "Qwen",
        "grok": "Grok",
    ]

    init(provider: String, name: String, home: String) {
        self.provider = provider
        self.name = name
        self.home = home
    }

    /// Trims and lowercases the identity, and derives the CLI's default home
    /// (`~/.<provider>-<sanitized-name>`) when the field is left empty.
    static func normalized(provider: String, name: String, home: String) -> ConfigAccount {
        let provider = provider.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let name = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let trimmedHome = home.trimmingCharacters(in: .whitespacesAndNewlines)
        let resolvedHome = trimmedHome.isEmpty ? suggestedHome(provider: provider, name: name) : trimmedHome
        return ConfigAccount(provider: provider, name: name, home: resolvedHome)
    }

    static func suggestedHome(provider: String, name: String) -> String {
        let provider = provider.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        let trimmedName = name.trimmingCharacters(in: .whitespacesAndNewlines).lowercased()
        return "~/.\(provider)-\(homeSegment(trimmedName))"
    }

    /// Mirrors the CLI's ValidateAccountAlias pattern:
    /// `^[a-z0-9][a-z0-9*\-_.]{0,31}$`.
    static func isValidAlias(_ name: String) -> Bool {
        let scalars = Array(name.unicodeScalars)
        guard (1...32).contains(scalars.count) else { return false }
        func isAlphaNumeric(_ value: UInt32) -> Bool {
            (value >= 97 && value <= 122) || (value >= 48 && value <= 57)
        }
        guard isAlphaNumeric(scalars[0].value) else { return false }
        return scalars.dropFirst().allSatisfy { scalar in
            let value = scalar.value
            return isAlphaNumeric(value) || value == 42 || value == 45 || value == 95 || value == 46
        }
    }

    /// Validation for the editor sheet. `replacing` is the account the sheet
    /// opened for, so keeping its own identity does not count as a duplicate.
    static func validationError(
        provider: String,
        name: String,
        home: String,
        existing: [ConfigAccount],
        replacing original: ConfigAccount?
    ) -> String? {
        let candidate = normalized(provider: provider, name: name, home: home)
        guard supportedProviders.contains(candidate.provider) else {
            return "Choose one of the supported providers (codex, kimi, qwen, grok)."
        }
        guard isValidAlias(candidate.name) else {
            return "Account name must be 1–32 lowercase letters, digits, '*', '-', '_' or '.', starting with a letter or digit."
        }
        let others = existing.filter { $0.id != original?.id }
        if others.contains(where: { $0.id == candidate.id }) {
            return "Account \(candidate.label) already exists."
        }
        return nil
    }

    /// Mirrors the CLI's sanitizeHomeSegment for derived home directories.
    private static func homeSegment(_ value: String) -> String {
        var out = ""
        for scalar in value.unicodeScalars {
            switch scalar.value {
            case 97...122, 48...57, 46, 45, 95:
                out.unicodeScalars.append(scalar)
            default:
                out.append("-")
            }
        }
        let trimmed = out.trimmingCharacters(in: CharacterSet(charactersIn: "-."))
        return trimmed.isEmpty ? "account" : trimmed
    }
}

struct ConfigurationSnapshot: Codable, Equatable {
    let configFile: String
    let menubarTitleMode: MenubarTitleMode
    let menubarRefreshInterval: String
    let telemetryEnabled: Bool
    let sessionRefreshEnabled: Bool
    let sessionRefreshInterval: String
    let sessionRefreshHour: Int
    let agentUpdateSchedule: AgentUpdateSchedule
    /// Mutable so a background agent update can publish fresh tool versions
    /// into the snapshot (in lockstep with the draft) without a re-probe.
    var tools: [ConfigTool]
    let alert: AlertSettings
    let accounts: [ConfigAccount]
    /// Why an enabled schedule looks broken, and what to do; nil when fine.
    let sessionRefreshProblem: String?
    let agentUpdateProblem: String?

    enum CodingKeys: String, CodingKey {
        case sessionRefreshProblem = "session_refresh_problem"
        case agentUpdateProblem = "agent_update_problem"
        case configFile = "config_file"
        case menubarTitleMode = "menubar_title_mode"
        case menubarRefreshInterval = "menubar_refresh_interval"
        case telemetryEnabled = "telemetry_enabled"
        case sessionRefreshEnabled = "session_refresh_enabled"
        case sessionRefreshInterval = "session_refresh_interval"
        case sessionRefreshHour = "session_refresh_hour"
        case agentUpdateSchedule = "agent_update_schedule"
        case tools
        case alert
        case accounts
    }

    init(
        configFile: String,
        menubarTitleMode: MenubarTitleMode,
        menubarRefreshInterval: String = "1m",
        telemetryEnabled: Bool = true,
        sessionRefreshEnabled: Bool,
        sessionRefreshInterval: String,
        sessionRefreshHour: Int,
        agentUpdateSchedule: AgentUpdateSchedule = .off,
        tools: [ConfigTool],
        alert: AlertSettings = .goDefaults,
        accounts: [ConfigAccount] = [],
        sessionRefreshProblem: String? = nil,
        agentUpdateProblem: String? = nil
    ) {
        self.configFile = configFile
        self.menubarTitleMode = menubarTitleMode
        self.menubarRefreshInterval = menubarRefreshInterval
        self.telemetryEnabled = telemetryEnabled
        self.sessionRefreshEnabled = sessionRefreshEnabled
        self.sessionRefreshInterval = sessionRefreshInterval
        self.sessionRefreshHour = sessionRefreshHour
        self.agentUpdateSchedule = agentUpdateSchedule
        self.tools = tools
        self.alert = alert
        self.accounts = accounts
        self.sessionRefreshProblem = sessionRefreshProblem
        self.agentUpdateProblem = agentUpdateProblem
    }

    init(from decoder: Decoder) throws {
        let container = try decoder.container(keyedBy: CodingKeys.self)
        self.init(
            configFile: try container.decode(String.self, forKey: .configFile),
            menubarTitleMode: try container.decodeIfPresent(MenubarTitleMode.self, forKey: .menubarTitleMode) ?? .oct,
            menubarRefreshInterval: try container.decodeIfPresent(String.self, forKey: .menubarRefreshInterval) ?? "1m",
            telemetryEnabled: try container.decodeIfPresent(Bool.self, forKey: .telemetryEnabled) ?? true,
            sessionRefreshEnabled: try container.decode(Bool.self, forKey: .sessionRefreshEnabled),
            sessionRefreshInterval: try container.decode(String.self, forKey: .sessionRefreshInterval),
            sessionRefreshHour: try container.decode(Int.self, forKey: .sessionRefreshHour),
            agentUpdateSchedule: try container.decodeIfPresent(AgentUpdateSchedule.self, forKey: .agentUpdateSchedule) ?? .off,
            tools: try container.decode([ConfigTool].self, forKey: .tools),
            alert: try container.decodeIfPresent(AlertSettings.self, forKey: .alert) ?? .goDefaults,
            accounts: try container.decodeIfPresent([ConfigAccount].self, forKey: .accounts) ?? [],
            sessionRefreshProblem: try container.decodeIfPresent(String.self, forKey: .sessionRefreshProblem),
            agentUpdateProblem: try container.decodeIfPresent(String.self, forKey: .agentUpdateProblem)
        )
    }

    /// This snapshot with the tool versions `older` knew where this one did
    /// not probe for them.
    func keepingVersions(from older: ConfigurationSnapshot?) -> ConfigurationSnapshot {
        guard let older else { return self }
        var result = self
        for index in result.tools.indices where result.tools[index].version == nil {
            result.tools[index].version = older.tools.first { $0.binaryName == result.tools[index].binaryName }?.version
        }
        return result
    }

    /// Refresh cadence in seconds, mirroring the legacy Go menubar: a Go
    /// duration string ("90s", "1m30s", "1h"); 0/negative/invalid fall back
    /// to 60 seconds.
    var refreshInterval: TimeInterval {
        Self.parseGoDuration(menubarRefreshInterval) ?? 60
    }

    /// Parses Go duration syntax ("500ms", "90s", "1m30s", "2h"). Returns nil
    /// for unparseable or non-positive input.
    static func parseGoDuration(_ raw: String) -> TimeInterval? {
        let trimmed = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return nil }

        var total: TimeInterval = 0
        var index = trimmed.startIndex

        func unitSeconds(_ unit: String) -> TimeInterval? {
            switch unit {
            case "ns": return 0.000000001
            case "us", "µs": return 0.000001
            case "ms": return 0.001
            case "s": return 1
            case "m": return 60
            case "h": return 3600
            default: return nil
            }
        }

        while index < trimmed.endIndex {
            let numberStart = index
            var sawDigit = false
            var sawDot = false
            while index < trimmed.endIndex {
                let ch = trimmed[index]
                if ch.isNumber { sawDigit = true; index = trimmed.index(after: index) }
                else if ch == "." && !sawDot { sawDot = true; index = trimmed.index(after: index) }
                else { break }
            }
            guard sawDigit, let value = Double(trimmed[numberStart..<index]) else { return nil }

            let unitStart = index
            while index < trimmed.endIndex, !trimmed[index].isNumber, trimmed[index] != "." {
                index = trimmed.index(after: index)
            }
            let unit = String(trimmed[unitStart..<index])
            guard let seconds = unitSeconds(unit) else { return nil }
            total += value * seconds
        }
        return total > 0 ? total : nil
    }
}

/// The schedule fields are left out unless the user edited them: they change
/// real jobs, so an unrelated save must not bring back one that was turned off
/// elsewhere in the meantime.
struct ConfigurationUpdatePayload: Codable, Equatable {
    let enabledTools: [String]
    let menubarTitleMode: MenubarTitleMode
    let menubarRefreshInterval: String
    let telemetryEnabled: Bool
    let sessionRefreshEnabled: Bool?
    let sessionRefreshInterval: String?
    let sessionRefreshHour: Int?
    let agentUpdateSchedule: AgentUpdateSchedule?
    let agentOrder: [String]
    let alert: AlertSettings
    let accounts: [ConfigAccount]

    enum CodingKeys: String, CodingKey {
        case enabledTools = "enabled_tools"
        case menubarTitleMode = "menubar_title_mode"
        case menubarRefreshInterval = "menubar_refresh_interval"
        case telemetryEnabled = "telemetry_enabled"
        case sessionRefreshEnabled = "session_refresh_enabled"
        case sessionRefreshInterval = "session_refresh_interval"
        case sessionRefreshHour = "session_refresh_hour"
        case agentUpdateSchedule = "agent_update_schedule"
        case agentOrder = "agent_order"
        case alert
        case accounts
    }
}

struct ConfigurationDraft: Equatable {
    var configFile: String
    var menubarTitleMode: MenubarTitleMode
    var menubarRefreshInterval: String
    var telemetryEnabled: Bool
    var sessionRefreshEnabled: Bool
    var sessionRefreshInterval: String
    var sessionRefreshHour: Int
    var agentUpdateSchedule: AgentUpdateSchedule
    var tools: [ConfigTool]
    var alert: AlertSettings
    var accounts: [ConfigAccount]

    init(snapshot: ConfigurationSnapshot) {
        configFile = snapshot.configFile
        menubarTitleMode = snapshot.menubarTitleMode
        menubarRefreshInterval = snapshot.menubarRefreshInterval
        telemetryEnabled = snapshot.telemetryEnabled
        sessionRefreshEnabled = snapshot.sessionRefreshEnabled
        sessionRefreshInterval = snapshot.sessionRefreshInterval
        sessionRefreshHour = snapshot.sessionRefreshHour
        agentUpdateSchedule = snapshot.agentUpdateSchedule
        tools = snapshot.tools
        alert = snapshot.alert
        accounts = snapshot.accounts
    }

    var hasEnabledTool: Bool {
        tools.contains { $0.enabled }
    }

    var hasEnabledUpdateTool: Bool {
        tools.contains { $0.enabled && $0.supportsUpdate }
    }

    mutating func setTool(_ binaryName: String, enabled: Bool) {
        guard let index = tools.firstIndex(where: { $0.binaryName == binaryName }) else {
            return
        }
        tools[index].enabled = enabled
    }

    mutating func setMenubarTitleMode(_ mode: MenubarTitleMode) {
        menubarTitleMode = mode
    }

    mutating func moveTool(_ binaryName: String, by offset: Int) {
        guard let sourceIndex = tools.firstIndex(where: { $0.binaryName == binaryName }) else {
            return
        }
        let destinationIndex = sourceIndex + offset
        guard tools.indices.contains(destinationIndex) else {
            return
        }
        tools.swapAt(sourceIndex, destinationIndex)
    }


    mutating func removeAccount(id: String) {
        accounts.removeAll { $0.id == id }
    }

    /// Adds or updates an account in the draft. When editing, the original
    /// identity is removed first so changing provider/name replaces the entry
    /// instead of keeping a duplicate; a colliding existing identity is also
    /// replaced after the editor's own duplicate validation has passed.
    mutating func upsertAccount(_ account: ConfigAccount, replacing original: ConfigAccount? = nil) {
        if let original {
            accounts.removeAll { $0.id == original.id }
        }
        accounts.removeAll { $0.id == account.id }
        accounts.append(account)
    }

    /// The draft on top of a newer configuration: fields the user edited since
    /// `base` keep the edit, everything else follows `fresh`.
    func rebased(from base: ConfigurationDraft, onto fresh: ConfigurationDraft) -> ConfigurationDraft {
        func pick<Value: Equatable>(_ path: KeyPath<ConfigurationDraft, Value>) -> Value {
            self[keyPath: path] == base[keyPath: path] ? fresh[keyPath: path] : self[keyPath: path]
        }
        var result = fresh
        result.menubarTitleMode = pick(\.menubarTitleMode)
        result.menubarRefreshInterval = pick(\.menubarRefreshInterval)
        result.telemetryEnabled = pick(\.telemetryEnabled)
        result.sessionRefreshEnabled = pick(\.sessionRefreshEnabled)
        result.sessionRefreshInterval = pick(\.sessionRefreshInterval)
        result.sessionRefreshHour = pick(\.sessionRefreshHour)
        // One picker sets the first two, so they stay together.
        if agentUpdateSchedule.pickerValue != base.agentUpdateSchedule.pickerValue {
            result.agentUpdateSchedule = agentUpdateSchedule
        }
        result.agentUpdateSchedule.hour = pick(\.agentUpdateSchedule.hour)
        result.alert.enabled = pick(\.alert.enabled)
        result.alert.thresholdPercent = pick(\.alert.thresholdPercent)
        result.alert.cooldownMinutes = pick(\.alert.cooldownMinutes)
        result.alert.quietUntil = pick(\.alert.quietUntil)
        result.alert.thresholds.defaultThreshold = pick(\.alert.thresholds.defaultThreshold)
        result.alert.thresholds.fiveHours = pick(\.alert.thresholds.fiveHours)
        result.alert.thresholds.sevenDays = pick(\.alert.thresholds.sevenDays)
        result.alert.thresholds.monthly = pick(\.alert.thresholds.monthly)
        result.accounts = rebasedAccounts(from: base.accounts, onto: fresh.accounts)
        result.tools = rebasedTools(from: base.tools, onto: fresh.tools)
        return result
    }

    /// Accounts the user added, edited or removed since `base` keep that
    /// change; the others follow `fresh`.
    private func rebasedAccounts(from base: [ConfigAccount], onto fresh: [ConfigAccount]) -> [ConfigAccount] {
        let edited = accounts.filter { !base.contains($0) }
        let removed = base.filter { old in !accounts.contains { $0.id == old.id } }
        let kept = fresh.compactMap { account -> ConfigAccount? in
            if removed.contains(where: { $0.id == account.id }) { return nil }
            return edited.first { $0.id == account.id } ?? account
        }
        return kept + edited.filter { account in !kept.contains { $0.id == account.id } }
    }

    /// Versions always follow `fresh`. The order and each tool's switch are
    /// separate edits, so reordering keeps a switch changed elsewhere.
    private func rebasedTools(from base: [ConfigTool], onto fresh: [ConfigTool]) -> [ConfigTool] {
        let merged = fresh.map { tool -> ConfigTool in
            guard let edited = tools.first(where: { $0.binaryName == tool.binaryName }),
                  let old = base.first(where: { $0.binaryName == tool.binaryName }),
                  edited.enabled != old.enabled else { return tool }
            var tool = tool
            tool.enabled = edited.enabled
            return tool
        }
        guard tools.map(\.binaryName) != base.map(\.binaryName) else { return merged }
        let ordered = tools.compactMap { edited in merged.first { $0.binaryName == edited.binaryName } }
        return ordered + merged.filter { tool in !ordered.contains { $0.binaryName == tool.binaryName } }
    }

    /// `base` is the configuration the draft started from.
    func updatePayload(editedSince base: ConfigurationDraft? = nil) -> ConfigurationUpdatePayload {
        func edited<Value: Equatable>(_ path: KeyPath<ConfigurationDraft, Value>) -> Value? {
            self[keyPath: path] == base?[keyPath: path] ? nil : self[keyPath: path]
        }
        return ConfigurationUpdatePayload(
            enabledTools: tools.filter(\.enabled).map(\.binaryName),
            menubarTitleMode: menubarTitleMode,
            menubarRefreshInterval: menubarRefreshInterval,
            telemetryEnabled: telemetryEnabled,
            sessionRefreshEnabled: edited(\.sessionRefreshEnabled),
            sessionRefreshInterval: edited(\.sessionRefreshInterval),
            sessionRefreshHour: edited(\.sessionRefreshHour),
            agentUpdateSchedule: edited(\.agentUpdateSchedule),
            agentOrder: tools.map(\.binaryName),
            alert: alert,
            accounts: accounts
        )
    }
}
