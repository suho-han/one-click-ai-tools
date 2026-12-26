import AppKit
import SwiftUI

/// Shows an OctDialog in a floating panel below the menu bar, for outcomes
/// that arrive while no oct window is open.
@MainActor
final class OctDialogPresenter {
    static let shared = OctDialogPresenter()
    private static let screenMargin: CGFloat = 12

    private var panel: NSPanel?
    private var pending: (dialog: OctDialog, answer: CheckedContinuation<Int, Never>)?

    /// Returns the index of the pressed button. A newer dialog replaces the
    /// open one, which then counts as cancelled.
    ///
    /// - Parameter activating: takes keyboard focus. Only for a dialog the
    ///   user just asked for: otherwise a Return typed in another app would
    ///   press the default button.
    func present(_ dialog: OctDialog, activating: Bool) async -> Int {
        cancel()
        return await withCheckedContinuation { continuation in
            pending = (dialog, continuation)
            show(dialog, activating: activating)
        }
    }

    func cancel() {
        guard let pending else { return }
        finish(pending.dialog.cancelIndex)
    }

    private func finish(_ choice: Int) {
        guard let answer = pending?.answer else { return }
        pending = nil
        panel?.orderOut(nil)
        panel = nil
        answer.resume(returning: choice)
    }

    private func show(_ dialog: OctDialog, activating: Bool) {
        let root = OctDialogView(dialog: dialog) { [weak self] choice in
            self?.finish(choice)
        }
        .fixedSize(horizontal: false, vertical: true)
        // The feedback form has another height than the message.
        .onGeometryChange(for: CGFloat.self, of: { $0.size.height }) { [weak self] height in
            self?.resize(to: height)
        }
        let content = FirstClickHostingView(rootView: AnyView(root))
        let size = content.fittingSize
        // From here on resize(to:) sets the size, keeping the top edge.
        content.sizingOptions = []
        let panel = KeyablePanel(
            contentRect: NSRect(origin: .zero, size: size),
            styleMask: [.borderless, .nonactivatingPanel],
            backing: .buffered,
            defer: false
        )
        panel.title = dialog.title
        panel.isReleasedWhenClosed = false
        panel.isOpaque = false
        panel.backgroundColor = .clear
        panel.hasShadow = true
        panel.level = .statusBar
        panel.hidesOnDeactivate = false
        panel.isMovableByWindowBackground = true
        panel.collectionBehavior = [.canJoinAllSpaces, .fullScreenAuxiliary]
        panel.contentView = content

        let mouse = NSEvent.mouseLocation
        if let screen = NSScreen.screens.first(where: { $0.frame.contains(mouse) }) ?? NSScreen.main {
            panel.setFrameOrigin(Self.origin(for: size, in: screen.visibleFrame))
        }
        self.panel = panel

        if activating {
            NSApp.activate(ignoringOtherApps: true)
            panel.makeKeyAndOrderFront(nil)
        } else {
            panel.orderFrontRegardless()
            // Without focus VoiceOver would not notice the panel.
            NSAccessibility.post(
                element: panel,
                notification: .announcementRequested,
                userInfo: [
                    .announcement: "\(dialog.title). \(dialog.message)",
                    .priority: NSAccessibilityPriorityLevel.high.rawValue,
                ]
            )
        }
    }

    private func resize(to height: CGFloat) {
        guard let panel, height > 0, panel.frame.height != height else { return }
        var frame = panel.frame
        frame.origin.y = frame.maxY - height
        frame.size.height = height
        panel.setFrame(frame, display: true)
        panel.invalidateShadow()
    }

    /// The top trailing corner, where macOS shows its own notifications.
    static func origin(for size: NSSize, in visibleFrame: NSRect) -> NSPoint {
        NSPoint(
            x: visibleFrame.maxX - size.width - screenMargin,
            y: visibleFrame.maxY - size.height - screenMargin
        )
    }
}

/// A borderless panel refuses keyboard focus unless told otherwise.
private final class KeyablePanel: NSPanel {
    override var canBecomeKey: Bool { true }
}

/// Lets the first click on an unfocused panel press a button right away.
private final class FirstClickHostingView: NSHostingView<AnyView> {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
}
