import Cocoa
import WebKit

/// Restart Window (⇧⌥⌘R): a fresh page process and a fresh server for this
/// window's folder; every other window keeps running. Each folder already has
/// its own server process (workbench.go runs one per workspace), so this stops
/// that one, and loading the page starts it again. When another window shows
/// the same folder, that server is theirs too, so only the page restarts.
extension BrowserWindowController {
    @objc func restartWindow(_ sender: Any?) {
        guard !restartAsked, !restartingPage, window?.attachedSheet == nil, let app, let base = app.baseURL else { return }
        restartAsked = true
        let page = webView.url.flatMap { app.isPx0($0) ? $0 : nil } ?? base
        let id = Self.workspaceID(page)
        let alone = !app.allControllers.contains { $0 !== self && Self.workspaceID($0.webView.url) == id }
        let stop = alone ? id : nil
        Task { @MainActor in
            defer { restartAsked = false }
            let state = await withCheckedContinuation { k in checkLeaving { k.resume(returning: $0) } }
            var lost: [String] = []
            switch state {
            case .safe: break
            case .unsaved: lost.append("It has unsaved edits, or an agent is still changing files. Restarting loses the unsaved edits.")
            case .stuck: lost.append("It is not responding. Any unsaved edits in it will be lost.")
            }
            if let stop { lost += await Self.stoppedWith(stop, base: base) }
            if !lost.isEmpty {
                let a = NSAlert()
                a.messageText = "Restart this window?"
                a.informativeText = lost.joined(separator: "\n\n")
                a.addButton(withTitle: "Restart")
                a.addButton(withTitle: "Cancel")
                a.buttons.first?.hasDestructiveAction = true
                let ok = await withCheckedContinuation { k in present(a) { k.resume(returning: $0 == .alertFirstButtonReturn) } }
                guard ok else { return }
            }
            guard app.allControllers.contains(where: { $0 === self }) else { return } // closed meanwhile
            restartingPage = true
            showStatus("Restarting…")
            // A frozen page answers neither reload nor load; only a new process brings it back.
            killPageProcess(evenIfShared: state == .stuck)
            if let stop { _ = await Self.request("api/wb/stop", base: base, post: ["id": stop], timeout: 15) }
            loadWithoutAsking(page)
        }
    }

    /// "/w/<id>/..." -> id; nil for the workbench page.
    private static func workspaceID(_ url: URL?) -> String? {
        guard let parts = url?.pathComponents, let i = parts.firstIndex(of: "w"), parts.count > i + 1 else { return nil }
        return parts[i + 1]
    }

    /// What else stops with a workspace's server, in sentences for the alert.
    private static func stoppedWith(_ id: String, base: URL) async -> [String] {
        async let terms = request("w/\(id)/api/pxi/term/list", base: base)
        async let claude = request("w/\(id)/api/pxi/claude/status", base: base)
        async let wb = request("api/wb/state", base: base)
        let terminals = (await terms?["terminals"] as? [[String: Any]] ?? []).filter { $0["alive"] as? Bool == true }.count
        let sessions = await claude?["runs"] as? Int ?? 0
        let items = await wb?["items"] as? [[String: Any]] ?? []

        var out: [String] = []
        let count = { (n: Int, what: String) in n == 0 ? nil : "\(n) \(what)\(n == 1 ? "" : "s")" }
        let running = [count(terminals, "open terminal"), count(sessions, "Claude session")].compactMap { $0 }
        if !running.isEmpty { out.append("This also ends \(running.joined(separator: " and ")) in this folder.") }
        if items.contains(where: { $0["id"] as? String == id && $0["kind"] as? String == "pr" }) {
            // pr.go removes the checkout when its server stops.
            out.append("The pull request is checked out again. Edits to its files that are not pushed are lost.")
        }
        return out
    }

    /// The server's JSON answer; nil when it does not give one in time.
    private static func request(_ path: String, base: URL, post: [String: Any]? = nil, timeout: TimeInterval = 2) async -> [String: Any]? {
        var req = URLRequest(url: base.appendingPathComponent(path), cachePolicy: .reloadIgnoringLocalCacheData, timeoutInterval: timeout)
        if let post {
            req.httpMethod = "POST"
            req.httpBody = try? JSONSerialization.data(withJSONObject: post)
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.setValue("\(base.scheme ?? "http")://\(base.host ?? "127.0.0.1"):\(base.port ?? 80)", forHTTPHeaderField: "Origin")
        }
        guard let (data, _) = try? await URLSession.shared.data(for: req) else { return nil }
        return try? JSONSerialization.jsonObject(with: data) as? [String: Any]
    }

    /// WebKit has no public call for this; without it the page is loaded over
    /// the old one, which is enough unless it is frozen.
    private func killPageProcess(evenIfShared: Bool) {
        let kill = Selector(("_killWebContentProcessAndResetState")), pidName = Selector(("_webProcessIdentifier"))
        guard webView.responds(to: kill), webView.responds(to: pidName) else { return }
        let pid = { (wc: BrowserWindowController) in wc.webView.value(forKey: "_webProcessIdentifier") as? Int }
        let shared = app?.allControllers.contains { $0 !== self && pid($0) == pid(self) } ?? false
        if !shared || evenIfShared { _ = webView.perform(kill) }
    }
}
