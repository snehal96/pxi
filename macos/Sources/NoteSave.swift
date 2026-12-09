import AppKit
import WebKit

extension BrowserWindowController {
    /// ⌘S in a scratch note (web/src/pxi-scratch.js): the Mac Save panel for
    /// the note's text, starting in the workspace folder. Once the file is
    /// written, the note in ~/.pxi/scratch is deleted; the page is told either
    /// way through window.pxiNative.noteSaved(name, path, error).
    func saveNote(_ d: [String: Any]) {
        let name = d["name"] as? String ?? ""
        guard name.range(of: #"^[A-Za-z0-9][A-Za-z0-9 ._-]{0,79}$"#, options: .regularExpression) != nil,
              !name.contains(".."), let window else { return }
        let fm = FileManager.default
        let src = fm.homeDirectoryForCurrentUser.appendingPathComponent(".pxi/scratch", isDirectory: true)
            .appendingPathComponent(name)
        // attributesOfItem does not follow symlinks: a note must be a plain file.
        guard let attrs = try? fm.attributesOfItem(atPath: src.path),
              attrs[.type] as? FileAttributeType == .typeRegular else { return }
        let panel = NSSavePanel()
        panel.nameFieldStringValue = d["suggested"] as? String ?? name
        if let dir = d["dir"] as? String, !dir.isEmpty {
            panel.directoryURL = URL(fileURLWithPath: dir, isDirectory: true)
        }
        panel.canCreateDirectories = true
        panel.isExtensionHidden = false
        panel.message = "Save this note as a file. The note is removed from Notes once it is saved."
        panel.beginSheetModal(for: window) { [weak self] r in
            guard r == .OK, let dest = panel.url else { return }
            var err = ""
            do {
                try Data(contentsOf: src).write(to: dest, options: .atomic)
            } catch {
                err = error.localizedDescription
            }
            if err.isEmpty { try? fm.removeItem(at: src) }
            self?.webView.callAsyncJavaScript("window.pxiNative?.noteSaved?.(name, path, err)",
                                              arguments: ["name": name, "path": dest.path, "err": err],
                                              in: nil, in: .page, completionHandler: nil)
        }
    }
}

extension AppDelegate {
    /// File > Save Note As… (⌘S): the same Save panel, for when the page does
    /// not get ⌘S itself. The page answers only when a scratch note is open
    /// (web/src/pxi-scratch.js window.pxiNotesSaveAs).
    @objc func saveNoteAs(_ sender: Any?) {
        frontController?.webView.evaluateJavaScript("window.pxiNotesSaveAs ? window.pxiNotesSaveAs() : false") { _, _ in }
    }
}
