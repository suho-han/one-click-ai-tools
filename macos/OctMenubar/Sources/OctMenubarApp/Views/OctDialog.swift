import AppKit
import SwiftUI

/// Content of an oct dialog, used instead of NSAlert and SwiftUI's `.alert`.
/// It is shown over its own window (`octDialog(_:onChoice:)`) or, when no
/// window is open, in a floating panel (`OctDialogPresenter`).
struct OctDialog: Equatable {
    enum Kind {
        case info, success, warning
    }

    struct Button: Equatable {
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
    /// Most important first; that one is drawn at the trailing edge.
    let buttons: [Button]

    /// The button that Esc presses, and the answer when the dialog goes away
    /// unanswered. A lone button only acknowledges, so it is its own cancel.
    var cancelIndex: Int {
        buttons.firstIndex { $0.role == .cancel } ?? buttons.count - 1
    }

    static func failure(title: String, message: String = "", details: String) -> OctDialog {
        OctDialog(
            kind: .warning,
            title: title,
            message: message,
            details: details,
            buttons: [Button(title: "Dismiss", role: .primary)]
        )
    }
}

struct OctDialogView: View {
    static let width: CGFloat = 380
    static let cornerRadius: CGFloat = 16
    static let maxDetailsHeight: CGFloat = 140
    private static let padding: CGFloat = 16
    private static let detailsInset: CGFloat = 8
    private static let detailsFont = NSFont.systemFont(ofSize: 11)
    private static let detailsTextWidth = width - 2 * (padding + detailsInset)

    let dialog: OctDialog
    /// Gets the index of the pressed button.
    let onChoice: (Int) -> Void

    /// Measured up front, because a ScrollView has no height of its own and
    /// the panel is sized once, before it is shown.
    static func detailsHeight(_ text: String) -> CGFloat {
        let bounds = (text as NSString).boundingRect(
            with: NSSize(width: detailsTextWidth, height: .greatestFiniteMagnitude),
            options: [.usesLineFragmentOrigin, .usesFontLeading],
            attributes: [.font: detailsFont]
        )
        return min(ceil(bounds.height) + 2 * detailsInset, maxDetailsHeight)
    }

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack(alignment: .top, spacing: 12) {
                icon
                VStack(alignment: .leading, spacing: 4) {
                    Text(dialog.title)
                        .font(.system(size: 13, weight: .semibold))
                        .accessibilityAddTraits(.isHeader)
                    if !dialog.message.isEmpty {
                        Text(dialog.message)
                            .font(.system(size: 12))
                            .foregroundStyle(.secondary)
                    }
                }
                .fixedSize(horizontal: false, vertical: true)
                .frame(maxWidth: .infinity, minHeight: 32, alignment: .leading)
            }
            if !dialog.details.isEmpty {
                details
            }
            // Three long titles do not fit in one row.
            ViewThatFits(in: .horizontal) {
                HStack(spacing: 8) {
                    ForEach(dialog.buttons.indices.reversed(), id: \.self) { button($0, fillsWidth: false) }
                }
                VStack(spacing: 8) {
                    ForEach(dialog.buttons.indices, id: \.self) { button($0, fillsWidth: true) }
                }
            }
            .frame(maxWidth: .infinity, alignment: .trailing)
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

    private var shape: RoundedRectangle {
        RoundedRectangle(cornerRadius: Self.cornerRadius, style: .continuous)
    }

    private var icon: some View {
        Image(nsImage: OctStatusIcon.headerImage)
            .resizable()
            .frame(width: 32, height: 32)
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

    private var badge: (symbol: String, color: Color)? {
        switch dialog.kind {
        case .info: nil
        case .success: ("checkmark.circle.fill", .green)
        case .warning: ("exclamationmark.circle.fill", .orange)
        }
    }

    private var details: some View {
        ScrollView(.vertical) {
            Text(dialog.details)
                .font(Font(Self.detailsFont))
                .foregroundStyle(.secondary)
                .textSelection(.enabled)
                .frame(width: Self.detailsTextWidth, alignment: .leading)
                .padding(Self.detailsInset)
        }
        .frame(height: Self.detailsHeight(dialog.details))
        .background(Color(nsColor: .controlBackgroundColor), in: RoundedRectangle(cornerRadius: 8, style: .continuous))
    }

    @ViewBuilder
    private func button(_ index: Int, fillsWidth: Bool) -> some View {
        let item = dialog.buttons[index]
        let base = Button {
            onChoice(index)
        } label: {
            Text(item.title)
                .font(.system(size: 12, weight: .medium))
                .frame(minWidth: 52, maxWidth: fillsWidth ? .infinity : nil)
        }
        .controlSize(.large)
        switch item.role {
        case .primary:
            base.buttonStyle(.borderedProminent).keyboardShortcut(.defaultAction)
        case .destructive:
            base.buttonStyle(.borderedProminent).tint(.red)
        case .secondary, .cancel:
            base.buttonStyle(.bordered)
        }
    }

    /// Takes Esc for the cancel button. Separate, because a button has room
    /// for one shortcut and a lone button already uses Return.
    private var escapeButton: some View {
        Button("") { onChoice(dialog.cancelIndex) }
            .keyboardShortcut(.cancelAction)
            .buttonStyle(.plain)
            .opacity(0)
            .accessibilityHidden(true)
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
                            .shadow(color: .black.opacity(0.25), radius: 16, y: 6)
                    }
                }
            }
    }
}
