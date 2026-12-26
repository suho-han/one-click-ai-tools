import AppKit
import Combine
import Foundation

/// One update action shared by the status item and the popover. The CLI uses
/// the same installed oct path as the rest of the helper, not a shell PATH
/// lookup (which can select the other stable/beta track).
@MainActor
final class ReleaseUpdateInstaller: ObservableObject {
    @Published private(set) var isUpdating = false
    private let service: OctCLIService

    /// Shows a dialog and returns the index of the pressed button; the flag
    /// asks for keyboard focus. Swappable in tests, where nobody answers.
    var presentDialog: @MainActor (OctDialog, _ activating: Bool) async -> Int = {
        await OctDialogPresenter.shared.present($0, activating: $1)
    }

    /// Hands this helper over to the freshly installed one: the replacement is
    /// queued in a detached shell before the app quits, so the menubar never
    /// stays down. Swappable in tests, where quitting would end the run.
    var restartHelper: @MainActor () throws -> Void

    init(service: OctCLIService = OctCLIService()) {
        self.service = service
        self.restartHelper = {
            try service.restartHelperDetached()
            NSApp.terminate(nil)
        }
    }

    func requestUpdate(to update: ReleaseUpdate) {
        guard !isUpdating else { return }
        Task {
            await confirmAndUpdate(to: update)
        }
    }

    func confirmAndUpdate(to update: ReleaseUpdate) async {
        let choice = await presentDialog(
            OctDialog(
                title: "Update oct to \(update.tag)?",
                message: "This runs oct update for this installation.",
                buttons: [
                    .init(title: "Update", role: .primary),
                    .init(title: "Not now", role: .cancel),
                ]
            ),
            true
        )
        // The dialog does not block the app, so an automatic update may have
        // started while it was open.
        guard choice == 0, !isUpdating else { return }
        isUpdating = true
        await performUpdate()
    }

    /// Runs the update without the consent dialog for users who opted in
    /// (first-install question or Settings toggle). The outcome dialog still
    /// shows, so an automatic update is never silent.
    func requestAutomaticUpdate() {
        guard !isUpdating else { return }
        isUpdating = true
        Task {
            await performUpdate()
        }
    }

    /// Runs `oct update` and presents the outcome. A successful update offers
    /// to restart right away so the new helper takes over without a trip to
    /// the menu; the failure dialog has no such button because there is
    /// nothing new to restart into. Split from requestUpdate so tests can
    /// drive the CLI flow without the confirmation dialog.
    func performUpdate() async {
        let result: OctDialog
        var offersRestart = false
        do {
            let output = try await service.runSelfUpdate()
            result = OctDialog(
                kind: .success,
                title: "oct update finished",
                message: "Restart the menu bar app to use the updated helper.",
                details: output.trimmingCharacters(in: .whitespacesAndNewlines),
                buttons: [
                    .init(title: "Restart", role: .primary),
                    .init(title: "Later", role: .cancel),
                ]
            )
            offersRestart = true
        } catch {
            result = .failure(title: "oct couldn't be updated", details: error.localizedDescription)
        }
        isUpdating = false
        let choice = await presentDialog(result, false)
        // The failure dialog's lone button is also index 0, so the choice
        // alone cannot authorize a restart. Nor may a restart interrupt an
        // update that started while the dialog was open.
        guard offersRestart, choice == 0, !isUpdating else { return }
        do {
            try restartHelper()
        } catch {
            _ = await presentDialog(
                .failure(
                    title: "oct was updated but couldn't restart",
                    message: "Quit oct and open it again to use the new version.",
                    details: error.localizedDescription
                ),
                true
            )
        }
    }
}
