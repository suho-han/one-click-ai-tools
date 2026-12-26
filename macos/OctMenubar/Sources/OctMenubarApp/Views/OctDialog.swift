import AppKit
import SwiftUI

/// Content of an oct dialog, used instead of NSAlert and SwiftUI's `.alert`.
/// It is shown over its own window (`octDialog(_:onChoice:)`) or, when no
/// window is open, in a floating panel (`OctDialogPresenter`).
struct OctDialog: Hashable {
    enum Kind {
        case info, success, warning
    }

    struct Button: Hashable {
        enum Role {
            /// Prominent, pressed by Return.
            case primary
            case secondary
            /// Prominent and red; Return never presses it.
            case destructive
            /// Pressed by Esc.
            case cancel
        }

        let title: String
        let role: Role
    }

    var kind: Kind = .info
    let title: String
    var message = ""
    /// Raw output or an error, in a scrolling box below the message.
    var details = ""
    /// Offers to send the title and the details to the oct developers.
    var offersFeedback = false
    /// Most important first; that one is drawn at the trailing edge.
    let buttons: [Button]

    /// The button that Esc presses, and the answer when the dialog goes away
    /// unanswered. A lone button only acknowledges, so it is its own cancel.
    var cancelIndex: Int {
        buttons.firstIndex { $0.role == .cancel } ?? buttons.count - 1
    }

    /// - Parameters:
    ///   - message: what to do next, in plain words; derived from the
    ///     details when left out.
    ///   - details: the raw error.
    static func failure(title: String, message: String? = nil, details: String) -> OctDialog {
        OctDialog(
            kind: .warning,
            title: title,
            message: message ?? FailureAdvice.text(for: details),
            details: details,
            offersFeedback: true,
            buttons: [Button(title: "Dismiss", role: .primary)]
        )
    }
}

struct OctDialogView: View {
    static let width: CGFloat = 380
    static let cornerRadius: CGFloat = 16
    static let maxDetailsHeight: CGFloat = 140
    private static let padding: CGFloat = 16

    let dialog: OctDialog
    /// Gets the index of the pressed button.
    let onChoice: (Int) -> Void

    @State private var isWritingFeedback = false
    @StateObject private var feedback = FeedbackStore(
        service: FeedbackService(endpoint: FeedbackService.configuredEndpoint())
    )

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            if !isWritingFeedback {
                question
            } else if feedback.wasSent {
                feedbackSent
            } else {
                feedbackForm
            }
        }
        .padding(Self.padding)
        .frame(width: Self.width)
        .background(Color(nsColor: .windowBackgroundColor), in: shape)
        .overlay(shape.strokeBorder(Color(nsColor: .separatorColor)))
        .background(escapeButton)
        .accessibilityElement(children: .contain)
        .accessibilityLabel(dialog.title)
        .accessibilityAddTraits(.isModal)
    }

    @ViewBuilder
    private var question: some View {
        header(title: dialog.title, message: dialog.message, badge: badge)
        if !dialog.details.isEmpty {
            details
        }
        // Three long titles do not fit in one row.
        ViewThatFits(in: .horizontal) {
            HStack(spacing: 8) {
                if dialog.offersFeedback, feedback.isAvailable {
                    Button("Send feedback…", action: startFeedback)
                        .buttonStyle(OctDialogButtonStyle(role: .secondary))
                }
                Spacer(minLength: 0)
                ForEach(dialog.buttons.indices.reversed(), id: \.self) { button($0, fillsWidth: false) }
            }
            VStack(spacing: 8) {
                ForEach(dialog.buttons.indices, id: \.self) { button($0, fillsWidth: true) }
            }
        }
    }

    private func startFeedback() {
        // Going back and forth keeps what the user wrote.
        if feedback.message.isEmpty {
            feedback.message = FailureReport.text(title: dialog.title, details: dialog.details)
        }
        isWritingFeedback = true
    }

    @ViewBuilder
    private var feedbackForm: some View {
        header(
            title: "Send feedback",
            message: "Only this text is sent, privately to the oct developers, and kept for 90 days. Add what you were doing and remove anything personal.",
            badge: nil
        )
        TextEditor(text: $feedback.message)
            .font(.system(size: 11))
            .scrollContentBackground(.hidden)
            .padding(4)
            .frame(height: 110)
            .background(detailsBackground)
            .accessibilityLabel("Feedback message")
            .disabled(feedback.isSubmitting)
        if feedback.messageByteCount > 4000 {
            SettingsFeedbackMessage(feedback: .warning("The text is too long. Shorten it a little to send it."), compact: true)
        } else if let status = feedback.status {
            SettingsFeedbackMessage(feedback: status, compact: true)
        }
        HStack(spacing: 8) {
            Spacer(minLength: 0)
            Button("Back") { isWritingFeedback = false }
                .buttonStyle(OctDialogButtonStyle(role: .cancel))
            Button(feedback.isSubmitting ? "Sending…" : "Send") { Task { await feedback.submit() } }
                .buttonStyle(OctDialogButtonStyle(role: .primary))
                // Plain Return starts a new line in the text.
                .keyboardShortcut(.return, modifiers: .command)
                .disabled(!feedback.canSubmit)
        }
    }

    @ViewBuilder
    private var feedbackSent: some View {
        header(title: "Thank you!", message: "Your feedback was sent.", badge: Self.successBadge)
        HStack {
            Spacer(minLength: 0)
            Button("Done") { onChoice(dialog.cancelIndex) }
                .buttonStyle(OctDialogButtonStyle(role: .primary))
                .keyboardShortcut(.defaultAction)
        }
    }

    private func header(title: String, message: String, badge: Badge?) -> some View {
        HStack(alignment: .top, spacing: 12) {
            icon(badge: badge)
            VStack(alignment: .leading, spacing: 4) {
                Text(title)
                    .font(.system(size: 13, weight: .semibold))
                    .accessibilityAddTraits(.isHeader)
                if !message.isEmpty {
                    Text(message)
                        .font(.system(size: 12))
                        .foregroundStyle(.secondary)
                }
            }
            .fixedSize(horizontal: false, vertical: true)
            .frame(maxWidth: .infinity, minHeight: 36, alignment: .leading)
        }
    }

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: Self.cornerRadius, style: .continuous)
    }

    private func icon(badge: Badge?) -> some View {
        // A dark tile in both appearances: the logo has a white center.
        RoundedRectangle(cornerRadius: 9, style: .continuous)
            .fill(Color(red: 0.08, green: 0.11, blue: 0.17))
            .frame(width: 36, height: 36)
            .overlay {
                Image(nsImage: OctStatusIcon.headerImage)
            }
            .overlay(alignment: .bottomTrailing) {
                if let badge {
                    Image(systemName: badge.symbol)
                        .font(.system(size: 14, weight: .semibold))
                        .symbolRenderingMode(.palette)
                        .foregroundStyle(.white, badge.color)
                        .background(Circle().fill(Color(nsColor: .windowBackgroundColor)).padding(-1.5))
                        .offset(x: 4, y: 4)
                }
            }
            .accessibilityHidden(true)
    }

    private typealias Badge = (symbol: String, color: Color)
    private static let successBadge: Badge = ("checkmark.circle.fill", .green)

    private var badge: Badge? {
        switch dialog.kind {
        case .info: nil
        case .success: Self.successBadge
        case .warning: ("exclamationmark.circle.fill", .orange)
        }
    }

    private var details: some View {
        ScrollView(.vertical) {
            Text(dialog.details)
                .font(.system(size: 11))
                .foregroundStyle(.secondary)
                .textSelection(.enabled)
                .padding(8)
                .frame(maxWidth: .infinity, alignment: .leading)
        }
        // As tall as the text, up to the limit.
        .frame(maxHeight: Self.maxDetailsHeight)
        .fixedSize(horizontal: false, vertical: true)
        .background(detailsBackground)
    }

    private var detailsBackground: some View {
        RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Color.primary.opacity(0.06))
    }

    private func button(_ index: Int, fillsWidth: Bool) -> some View {
        let item = dialog.buttons[index]
        return Button(item.title) { onChoice(index) }
            .buttonStyle(OctDialogButtonStyle(role: item.role, fillsWidth: fillsWidth))
            .keyboardShortcut(item.role == .primary ? .defaultAction : nil)
    }

    /// Takes Esc for the cancel button. Separate, because a button has room
    /// for one shortcut and a lone button already uses Return. While feedback
    /// is being written, Esc only goes back.
    private var escapeButton: some View {
        Button("") {
            if isWritingFeedback, !feedback.wasSent {
                isWritingFeedback = false
            } else {
                onChoice(dialog.cancelIndex)
            }
        }
            .keyboardShortcut(.cancelAction)
            .buttonStyle(.plain)
            .opacity(0)
            .accessibilityHidden(true)
    }
}

/// Drawn by hand because the native prominent style turns gray in a window
/// without focus, which is how the floating panel usually appears.
private struct OctDialogButtonStyle: ButtonStyle {
    let role: OctDialog.Button.Role
    var fillsWidth = false
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        let shape = RoundedRectangle(cornerRadius: 7, style: .continuous)
        configuration.label
            .font(.system(size: 12, weight: .medium))
            .foregroundStyle(isProminent ? Color.white : Color.primary)
            .frame(minWidth: 52, maxWidth: fillsWidth ? .infinity : nil)
            .padding(.horizontal, 12)
            .frame(height: 28)
            .background(fill, in: shape)
            .overlay(shape.fill(Color.black.opacity(configuration.isPressed ? 0.15 : 0)))
            .opacity(isEnabled ? 1 : 0.5)
            .contentShape(shape)
    }

    private var isProminent: Bool { role == .primary || role == .destructive }

    private var fill: Color {
        switch role {
        case .primary: Color(nsColor: .controlAccentColor)
        case .destructive: Color(nsColor: .systemRed)
        case .secondary, .cancel: Color.primary.opacity(0.1)
        }
    }
}

extension View {
    /// Shows `dialog` centered over this view, which is dimmed and disabled
    /// until the caller clears the dialog in `onChoice`.
    func octDialog(_ dialog: OctDialog?, onChoice: @escaping (Int) -> Void) -> some View {
        disabled(dialog != nil)
            .accessibilityHidden(dialog != nil)
            .overlay {
                if let dialog {
                    ZStack {
                        // Also keeps clicks and scrolling from the content.
                        Color.black.opacity(0.35)
                            .contentShape(Rectangle())
                            .onTapGesture {}
                        OctDialogView(dialog: dialog, onChoice: onChoice)
                            // A new dialog must not open on the feedback
                            // form of the previous one.
                            .id(dialog)
                            // On a plain shape: a shadow on the dialog itself
                            // would also fall behind its text and buttons.
                            .background(
                                RoundedRectangle(cornerRadius: OctDialogView.cornerRadius, style: .continuous)
                                    .fill(Color(nsColor: .windowBackgroundColor))
                                    .shadow(color: .black.opacity(0.25), radius: 16, y: 6)
                            )
                    }
                }
            }
    }
}
