import Cocoa
import WebKit

final class AppDelegate: NSObject, NSApplicationDelegate {
    let server = PxServer()
    private(set) var baseURL: URL?
    private var windows: [BrowserWindowController] = []
    private enum Target { case folder(String), session(roots: [String], id: String) }
    private var pendingTargets: [Target] = []
    private var startError: String?

    func applicationDidFinishLaunching(_ notification: Notification) {
        NSApp.mainMenu = MainMenu.build()
        _ = Notifier.shared // its delegate must be set before a notification click launches us
        Updater.shared.start()
        let wc = newWindow()
        wc.showStatus("Starting pxi…")
        server.onCrash = { [weak self] in DispatchQueue.main.async { self?.serverCrashed() } }
        startServer()
    }

    /// The server went away under us: start another. One that dies again at
    /// once is left alone, so a broken server does not restart forever.
    private func serverCrashed() {
        guard Date().timeIntervalSince(server.startedAt) > 10 else {
            let a = NSAlert() // not over the pages: one may hold unsaved edits to copy out
            a.messageText = "The pxi server stopped"
            a.informativeText = "It stopped twice in a row. Choose pxi > Restart All Windows to try again; ~/Library/Logs/pxi has the details."
            a.runModal()
            return
        }
        startServer()
    }

    private func startServer() {
        DispatchQueue.global(qos: .userInitiated).async {
            let env = ShellEnv.load()
            let result = self.server.start(env: env)
            DispatchQueue.main.async {
                switch result {
                case .success(let url):
                    let before = self.baseURL // set only when the server crashed and came back
                    self.baseURL = url
                    self.startError = nil
                    if self.windows.isEmpty { _ = self.newWindow() }
                    // After Restart pxi: reopen what each window showed.
                    var restore = (UserDefaults.standard.stringArray(forKey: Self.restoreKey) ?? [])
                        .compactMap { URL(string: $0, relativeTo: url)?.absoluteURL }
                    UserDefaults.standard.removeObject(forKey: Self.restoreKey)
                    for w in self.windows where w.webView.url == nil {
                        w.load(restore.isEmpty ? url : restore.removeFirst())
                    }
                    for extra in restore { self.newWindow().load(extra) }
                    if let before { self.windows.forEach { $0.serverRestarted(from: before, to: url) } }
                    self.flushTargets()
                case .failure(let message):
                    self.startError = message
                    for w in self.windows {
                        w.showStatus("pxi did not start.\n\n\(message)", isError: true, logURL: self.server.logURL)
                    }
                }
            }
        }
    }

    // MARK: - Windows

    @discardableResult
    func newWindow(configuration: WKWebViewConfiguration? = nil, tabbedWith parent: NSWindow? = nil, showing page: URL? = nil) -> BrowserWindowController {
        let wc = BrowserWindowController(app: self, configuration: configuration)
        windows.append(wc)
        if let parent, let w = wc.window {
            parent.tabbingMode = .preferred
            w.tabbingMode = .preferred
            parent.addTabbedWindow(w, ordered: .above)
            w.makeKeyAndOrderFront(nil)
        } else {
            wc.showWindow(nil)
            if let last = windows.dropLast().last?.window, let w = wc.window {
                w.setFrameTopLeftPoint(w.cascadeTopLeft(from: NSPoint(x: last.frame.minX, y: last.frame.maxY)))
            }
        }
        if configuration == nil, let url = page ?? baseURL { wc.load(url) }
        return wc
    }

    var windowCount: Int { windows.count }
    var allControllers: [BrowserWindowController] { windows }

    func controller(for webView: WKWebView?) -> BrowserWindowController? {
        windows.first { $0.webView === webView }
    }

    // Right-click on the Dock icon: New Window, like VS Code.
    func applicationDockMenu(_ sender: NSApplication) -> NSMenu? {
        let m = NSMenu()
        let item = NSMenuItem(title: "New Window", action: #selector(newDocumentWindow(_:)), keyEquivalent: "")
        item.target = self
        m.addItem(item)
        return m
    }

    func windowClosed(_ wc: BrowserWindowController) {
        windows.removeAll { $0 === wc }
        Notifier.shared.windowClosed(wc)
    }

    func isPx0(_ url: URL) -> Bool {
        guard let base = baseURL else { return false }
        let local: Set<String> = ["127.0.0.1", "localhost", "::1"]
        return url.scheme == base.scheme && local.contains(url.host ?? "") && (url.port ?? 80) == (base.port ?? 80)
    }

    func applyZoom(_ zoom: CGFloat, except: BrowserWindowController) {
        for w in windows where w !== except { w.webView.pageZoom = zoom }
    }

    var frontController: BrowserWindowController? { // also NoteSave.swift
        // No key window while pxi is in the background (a folder dropped on the
        // Dock icon): then the window on top, not the newest one.
        windows.first { $0.window?.isKeyWindow == true }
            ?? NSApp.orderedWindows.lazy.compactMap { w in self.windows.first { $0.window === w } }.first
            ?? windows.last
    }

    // MARK: - Opening folders: File > Open, Finder "Open With", dropping on the Dock icon, `open -a pxi <dir>`

    func application(_ application: NSApplication, open urls: [URL]) {
        for url in urls {
            if url.scheme == "pxi" {
                if let t = sessionTarget(url) { pendingTargets.append(t) }
            } else if url.isFileURL {
                pendingTargets.append(.folder(url.path))
            }
        }
        flushTargets()
    }

    private func flushTargets() {
        guard baseURL != nil, !pendingTargets.isEmpty else { return }
        let targets = pendingTargets
        pendingTargets = []
        for (i, t) in targets.enumerated() {
            switch t {
            case .folder(let path):
                let wc = (i == 0 ? frontController : nil) ?? newWindow()
                wc.openTarget(path) // queued by the window until its page has loaded
                wc.window?.makeKeyAndOrderFront(nil)
            case .session(let roots, let id):
                (frontController ?? newWindow()).openSession(roots: roots, id: id)
            }
        }
    }

    // MARK: - pxi://session?id=<agent session id>&repo=<n>... (the pxi plugins for Claude Code, Codex and Gemini CLI)

    /// The link names only a session and indexes into its record; the folders
    /// come from the record the plugin's hooks wrote (fork_session.go). A web
    /// page can send pxi a link, but it cannot write that record, so it cannot
    /// make pxi open a folder of its choosing.
    private func sessionTarget(_ url: URL) -> Target? {
        let items = URLComponents(url: url, resolvingAgainstBaseURL: false)?.queryItems ?? []
        let id = items.first { $0.name == "id" }?.value ?? ""
        let idOK = id.range(of: "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$", options: .regularExpression) != nil
        var repos: [String] = []
        if url.host == "session", idOK {
            let file = FileManager.default.homeDirectoryForCurrentUser
                .appendingPathComponent(".pxi/claude-sessions/\(id).json")
            if let data = try? Data(contentsOf: file),
               let rec = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
               rec["id"] as? String == id {
                repos = (rec["repos"] as? [[String: Any]] ?? []).map { $0["root"] as? String ?? "" }
                if repos.isEmpty, let root = rec["root"] as? String { repos = [root] } // a record from before sessions spanned repositories
            }
        }
        // The repositories the link asks for (those with changes); all of them for a link without any.
        let asked = items.filter { $0.name == "repo" }.compactMap { $0.value.flatMap(Int.init) }
        var picked = asked.isEmpty ? repos : asked.filter { repos.indices.contains($0) }.map { repos[$0] }
        picked = Array(picked.filter { root in
            var isDir: ObjCBool = false
            return root.hasPrefix("/") && FileManager.default.fileExists(atPath: root, isDirectory: &isDir) && isDir.boolValue
        }.prefix(12))
        guard !picked.isEmpty else {
            let a = NSAlert()
            a.messageText = "pxi cannot open this link"
            a.informativeText = idOK
                ? (repos.isEmpty ? "pxi has no record of that session. Run the pxi review command from inside the session."
                                 : "The folders that session worked in are gone.")
                : "\(url.absoluteString) is not a link pxi knows."
            a.runModal()
            return nil
        }
        return .session(roots: picked, id: id)
    }

    @objc func openFolder(_ sender: Any?) {
        if baseURL != nil, let wc = frontController, wc.window?.isVisible == true {
            wc.chooseFolder()
            return
        }
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.prompt = "Open"
        panel.message = "Choose a folder or repository to open in pxi"
        guard panel.runModal() == .OK, let url = panel.url else { return }
        application(NSApp, open: [url])
    }

    @objc func newDocumentWindow(_ sender: Any?) {
        newWindow().window?.makeKeyAndOrderFront(nil)
    }

    @objc func newTab(_ sender: Any?) {
        newWindow(tabbedWith: NSApp.keyWindow)
    }

    @objc func showAbout(_ sender: Any?) {
        let credits = NSAttributedString(
            string: "Review what your coding agents change, across every worktree.\n\nIncludes px0 by Arpit Bhayani, used under the MIT License.",
            attributes: [.font: NSFont.systemFont(ofSize: 11), .foregroundColor: NSColor.secondaryLabelColor])
        NSApp.orderFrontStandardAboutPanel(options: [.credits: credits])
    }

    @objc func showLogFile(_ sender: Any?) {
        NSWorkspace.shared.open(server.logURL)
    }

    // MARK: - Lifecycle

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
        if !flag {
            // All windows minimized: bring one back instead of adding another.
            if let w = frontController?.window {
                w.deminiaturize(nil)
                w.makeKeyAndOrderFront(nil)
                return false
            }
            let wc = newWindow()
            if let startError { wc.showStatus("pxi did not start.\n\n\(startError)", isError: true, logURL: server.logURL) }
        }
        return true
    }

    func applicationShouldTerminate(_ sender: NSApplication) -> NSApplication.TerminateReply {
        let open = windows
        if open.isEmpty { return .terminateNow }
        var remaining = open.count
        var dirty = false, stuck = false
        for w in open {
            w.checkLeaving { r in
                dirty = dirty || r == .unsaved
                stuck = stuck || r == .stuck
                remaining -= 1
                if remaining == 0 { self.finishTerminate(dirty: dirty, stuck: stuck) }
            }
        }
        return .terminateLater
    }

    private func finishTerminate(dirty: Bool, stuck: Bool) {
        guard dirty || stuck else { return NSApp.reply(toApplicationShouldTerminate: true) }
        let a = NSAlert()
        a.messageText = restarting ? "Restart pxi?" : "Quit pxi?"
        a.informativeText = dirty
            ? "A window has unsaved edits, or an agent is still changing files. \(restarting ? "Restarting" : "Quitting") loses the unsaved edits."
            : "A window is not responding. Any unsaved edits in it will be lost."
        a.addButton(withTitle: restarting ? "Restart" : "Quit")
        a.addButton(withTitle: "Cancel")
        a.buttons.first?.hasDestructiveAction = true
        let ok = a.runModal() == .alertFirstButtonReturn
        if !ok {
            restarting = false
            if let u = update { update = nil; Updater.shared.installCancelled(discarding: u) }
        }
        NSApp.reply(toApplicationShouldTerminate: ok)
    }

    // MARK: - Restart (pxi menu): a fresh app and server, same windows

    static let restoreKey = "pxi.restoreWindows"
    private var restarting = false

    @objc func restartApp(_ sender: Any?) {
        restarting = true
        NSApp.terminate(nil) // asks first if there is unsaved work
    }

    /// A downloaded, checked pxi.app (Updater.swift) that replaces this one on restart.
    private var update: URL?

    func restartApp(installing app: URL) {
        update = app
        restartApp(nil)
    }

    func applicationWillTerminate(_ notification: Notification) {
        if restarting {
            // Each window's page, relative to the server, reopened after the restart.
            let pages = windows.compactMap { w -> String? in
                guard let u = w.webView.url, isPx0(u) else { return nil }
                return u.path + (u.query.map { "?" + $0 } ?? "")
            }
            UserDefaults.standard.set(pages, forKey: Self.restoreKey)
        }
        server.stop()
        if restarting, let update {
            Updater.relaunch(into: update)
        } else if restarting {
            // Relaunch once this process has gone.
            let p = Process()
            p.executableURL = URL(fileURLWithPath: "/bin/sh")
            p.arguments = ["-c", "sleep 0.6; /usr/bin/open \"$0\"", Bundle.main.bundlePath]
            try? p.run()
        }
    }

    func applicationShouldTerminateAfterLastWindowClosed(_ sender: NSApplication) -> Bool { false }
}

