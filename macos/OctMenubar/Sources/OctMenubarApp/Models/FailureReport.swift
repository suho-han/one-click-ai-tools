import Foundation

/// Turns the raw text of a failure into a sentence that says what to do next.
/// The raw text stays available in the dialog's details box.
enum FailureAdvice {
    static func text(for error: String) -> String {
        let error = error.lowercased()
        func mentions(_ needles: String...) -> Bool {
            needles.contains { error.contains($0) }
        }
        if mentions("oct executable not found") {
            return "The oct command could not be found. Reinstall oct, then try again."
        }
        if mentions("checksum", "attestation") {
            return "The download did not pass its safety check, so it was not installed. Try again later."
        }
        if mentions("no space left") {
            return "The disk is full. Free up some space, then try again."
        }
        if mentions("permission denied", "eacces", "operation not permitted") {
            return "A file or folder could not be changed because of its permissions. The details show which one."
        }
        if mentions("http 403", "http 429", "rate limit", "too many requests") {
            return "The server is limiting requests right now. Try again in a while."
        }
        if mentions(
            "no such host", "could not resolve", "enotfound", "network is unreachable", "no route to host",
            "connection refused", "connection reset", "i/o timeout", "tls handshake timeout", "etimedout",
            "context deadline exceeded"
        ) {
            return "The server could not be reached. Check your internet connection, then try again."
        }
        if mentions("timed out after") {
            return "It took too long, so oct stopped waiting. Try again in a moment."
        }
        return "Something unexpected happened. Try again, and send feedback if it keeps happening."
    }
}

/// The text a failure dialog proposes as feedback. The user reads and edits
/// it before anything is sent.
enum FailureReport {
    /// Leaves room for the title and the version line within the 4000 bytes
    /// the feedback server accepts.
    private static let maxDetailsBytes = 3400

    static func text(
        title: String,
        details: String,
        version: String = MenubarBuildVersion.version,
        system: String = ProcessInfo.processInfo.operatingSystemVersionString,
        home: String = NSHomeDirectory()
    ) -> String {
        // Redact first: a cut through a secret could hide it from the rules.
        let safeDetails = shortened(redacted(details, home: home))
        // The system string starts with "Version".
        let system = system.replacingOccurrences(of: "Version ", with: "")
        return "\(title)\n\n\(safeDetails)\n\noct menu bar app \(version), macOS \(system)"
    }

    /// Keeps the start, which names the failed step, and the end, which
    /// usually holds the reason.
    private static func shortened(_ text: String) -> String {
        guard text.utf8.count > maxDetailsBytes else { return text }
        let head = String(decoding: text.utf8.prefix(maxDetailsBytes / 3), as: UTF8.self)
        let tail = String(decoding: text.utf8.suffix(maxDetailsBytes * 2 / 3), as: UTF8.self)
        return "\(head)\n[…]\n\(tail)"
    }

    /// Follows internal/feedback/redact.go, but masks more where that is
    /// simpler: whole cookie lines and every UUID.
    private static let rules: [(pattern: String, replacement: String)] = [
        (#"(?i)(cookie\\?["']?[ \t]*[:=])[^\r\n]+"#, "$1 <redacted>"),
        (#"(?i)\b(authorization\\?["']?\s*[:=]\s*\\?["']?)(?:(?:bearer|basic|token)\s+)?[^\s"',;]+"#, "$1<redacted>"),
        (
            #"(?i)\b((?:[a-z0-9_]*_)?(?:api[_-]?key|(?:access|refresh|auth|session|id)[_-]?token|token|(?:client[_-]?)?secret|password|passwd|session[_-]?key)\\?["']?\s*[:=]\s*\\?["']?)[^\s"',;]+"#,
            "$1<redacted>"
        ),
        (#"(?i)\b(bearer)\s+[A-Za-z0-9._~+/=-]{8,}"#, "$1 <redacted>"),
        (#"\b(?:sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,}|AIza[0-9A-Za-z_-]{30,}|xox[abprs]-[A-Za-z0-9-]{10,}|xai-[A-Za-z0-9]{20,}[A-Za-z0-9_-]*|ya29\.[A-Za-z0-9._-]{16,})"#, "<redacted-key>"),
        (#"\beyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}"#, "<redacted-jwt>"),
        (#"(?i)[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}"#, "<redacted-id>"),
        // The user part of a URL, before the e-mail rule can split it.
        (#"(://)[^/\s@]+@"#, "$1<redacted>@"),
        (#"[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}"#, "<email>"),
        (#"(?i)([/\\](?:Users|home)[/\\])[^/\\\s"':]+"#, "$1<user>"),
    ]

    static func redacted(_ text: String, home: String) -> String {
        var text = home.count > 1 ? text.replacingOccurrences(of: home, with: "~") : text
        for rule in rules {
            text = text.replacingOccurrences(of: rule.pattern, with: rule.replacement, options: .regularExpression)
        }
        return text
    }
}
