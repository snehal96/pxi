import Cocoa
import WebKit

/// One pxi window: a WKWebView showing the pxi UI, with the browser behaviours it
/// relies on (dialogs, new tabs, leave-page warnings) done natively.
final class BrowserWindowController: NSWindowController, NSWindowDelegate, WKNavigationDelegate, WKUIDelegate, WKDownloadDelegate {
    let webView: WKWebView
    private let loading = LoadingView()
    private var titleObservation: NSKeyValueObservation?
    private var closeConfirmed = false
    private var checkingClose = false
    private var leaveConfirmed = false // the user chose Leave; until the next page arrives
    private var downloadDestination: URL?
    private let openedByPage: Bool // window.open: shares its opener's page process
    var restartAsked = false, restartingPage = false // WindowRestart.swift
    weak var app: AppDelegate?
    private(set) var titleBar: TitleBar!

    /// - configuration: WebKit's own, when it asks for a window (window.open).
    init(app: AppDelegate, configuration: WKWebViewConfiguration? = nil) {
        self.app = app
        openedByPage = configuration != nil
        let config = configuration ?? BrowserWindowController.baseConfiguration()
        webView = WKWebView(frame: .zero, configuration: config)
        webView.setValue(false, forKey: "drawsBackground") // no white flash in dark themes
        if #available(macOS 13.3, *) { webView.isInspectable = true }
        webView.allowsBackForwardNavigationGestures = true
        webView.allowsMagnification = true
        webView.pageZoom = CGFloat(UserDefaults.standard.double(forKey: "pageZoom").nonZero ?? 1)

        let window = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 1440, height: 920),
                              styleMask: [.titled, .closable, .miniaturizable, .resizable, .fullSizeContentView],
                              backing: .buffered, defer: false)
        window.title = "pxi"
        // Separate windows, like VS Code: each can live on its own desktop
        // (Space), even in full screen. Only New Tab joins windows as tabs
        // (AppDelegate.newWindow(tabbedWith:) allows it for that pair).
        window.tabbingMode = .disallowed
        window.backgroundColor = .windowBackgroundColor
        window.minSize = NSSize(width: 640, height: 400)
        super.init(window: window)

        window.delegate = self
        titleBar = TitleBar(owner: self)
        titleBar.install(on: window)
        webView.navigationDelegate = self
        webView.uiDelegate = self

        let content = NSView()
        window.contentView = content
        for v in [webView, loading] as [NSView] {
            v.translatesAutoresizingMaskIntoConstraints = false
            content.addSubview(v)
            NSLayoutConstraint.activate([
                v.leadingAnchor.constraint(equalTo: content.leadingAnchor),
                v.trailingAnchor.constraint(equalTo: content.trailingAnchor),
                v.topAnchor.constraint(equalTo: content.safeAreaLayoutGuide.topAnchor),
                v.bottomAnchor.constraint(equalTo: content.bottomAnchor),
            ])
        }

        titleObservation = webView.observe(\.title, options: [.new]) { [weak self] wv, _ in
            let t = (wv.title ?? "").trimmingCharacters(in: .whitespaces)
            self?.window?.title = t.isEmpty ? "pxi" : t
            // "platform - pxi" -> "platform" in the search box
            self?.titleBar.setName(t.components(separatedBy: " - ").first ?? "")
        }
        if !window.setFrameUsingName("pxi.main") { window.center() }
        if app.windowCount == 0 { window.setFrameAutosaveName("pxi.main") }
    }

    required init?(coder: NSCoder) { fatalError("unused") }

    static func baseConfiguration() -> WKWebViewConfiguration {
        let c = WKWebViewConfiguration()
        c.websiteDataStore = .default() // keeps the page's localStorage across launches
        c.userContentController.add(PxiMessageRouter.shared, name: "pxi") // web/src/pxi-native.js
        c.preferences.isElementFullscreenEnabled = true
        c.preferences.setValue(true, forKey: "developerExtrasEnabled")
        return c
    }

    // MARK: - Loading

    func load(_ url: URL) {
        askBeforeLeaving { [weak self] in
            self?.loading.show(message: nil)
            self?.webView.load(URLRequest(url: url))
        }
    }

    /// For a restart, which has asked already.
    func loadWithoutAsking(_ url: URL) {
        leaveConfirmed = true
        var c = URLComponents(url: url, resolvingAgainstBaseURL: true)
        c?.fragment = nil // loading the same page with a #fragment would only scroll it
        loading.show(message: nil)
        webView.load(URLRequest(url: c?.url ?? url))
    }

    func showStatus(_ message: String, isError: Bool = false, logURL: URL? = nil) {
        loading.show(message: message, isError: isError, logURL: logURL)
    }

    /// After a server crash (AppDelegate.serverCrashed). A page on screen stays, with any
    /// unsaved edits, and reconnects when it hears "focus" (web/src/pxi-wake.js); a
    /// window that shows an error, or a server on another port, needs a load.
    func serverRestarted(from old: URL, to new: URL) {
        guard let page = webView.url, !loading.isShowingError, old.port == new.port else {
            let u = webView.url
            let path = (u?.path ?? "/") + (u?.query.map { "?" + $0 } ?? "")
            load(URL(string: path, relativeTo: new)?.absoluteURL ?? new)
            return
        }
        if page.path.contains("/w/") {
            webView.evaluateJavaScript("window.dispatchEvent(new Event('focus'))", completionHandler: nil)
        }
    }

    func webView(_ webView: WKWebView, didCommit navigation: WKNavigation!) {
        leaveConfirmed = false
        restartingPage = false
        // The page that counted waiting sessions is gone; the new one reports its own.
        Notifier.shared.setWaiting(0, for: self)
    }

    func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
        loading.hide()
        flushPendingTargets()
        snapshotForDebugging()
    }

    /// PXI_SNAPSHOT=<dir>: save a PNG of each loaded page there, for checking
    /// the app from scripts without screen-recording permission.
    private func snapshotForDebugging() {
        guard let dir = ProcessInfo.processInfo.environment["PXI_SNAPSHOT"] else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + 2.5) { [weak self] in
            self?.webView.takeSnapshot(with: nil) { image, _ in
                guard let image, let tiff = image.tiffRepresentation,
                      let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:]) else { return }
                let name = String(format: "snap-%.0f.png", Date().timeIntervalSince1970 * 1000)
                try? png.write(to: URL(fileURLWithPath: dir).appendingPathComponent(name))
                // The window's own chrome (title bar, toolbar) too.
                if let frame = self?.window?.contentView?.superview,
                   let rep = frame.bitmapImageRepForCachingDisplay(in: frame.bounds) {
                    frame.cacheDisplay(in: frame.bounds, to: rep)
                    try? rep.representation(using: .png, properties: [:])?
                        .write(to: URL(fileURLWithPath: dir).appendingPathComponent("win-" + name))
                }
            }
        }
    }

    func webView(_ webView: WKWebView, didFail navigation: WKNavigation!, withError error: Error) {
        loadFailed(error)
    }

    func webView(_ webView: WKWebView, didFailProvisionalNavigation navigation: WKNavigation!, withError error: Error) {
        loadFailed(error)
    }

    private func loadFailed(_ error: Error) {
        leaveConfirmed = false
        let ns = error as NSError
        if ns.domain == NSURLErrorDomain && ns.code == NSURLErrorCancelled { return }
        if ns.domain == "WebKitErrorDomain" && ns.code == 102 { // became a download; the page is still there
            loading.hide()
            return
        }
        restartingPage = false
        loading.show(message: "Could not load pxi: \(error.localizedDescription)", isError: true, logURL: app?.server.logURL)
    }

    func webViewWebContentProcessDidTerminate(_ webView: WKWebView) {
        if restartingPage { return } // Restart Window ended it, and loads the page again
        webView.reload() // the page's process crashed or was reclaimed
    }

    // MARK: - Navigation policy: pxi pages stay in pxi, everything else opens in the browser

    func webView(_ webView: WKWebView, decidePolicyFor action: WKNavigationAction,
                 decisionHandler: @escaping (WKNavigationActionPolicy) -> Void) {
        guard let url = action.request.url else { return decisionHandler(.allow) }
        let isMain = action.targetFrame?.isMainFrame ?? true
        // A blank tab the page opened to fill in later (a pull request): its own window from here.
        if isMain, openedByPage, !["about", "blob", "data"].contains(url.scheme ?? ""), app?.isPx0(url) == true,
           webView.backForwardList.currentItem == nil || webView.url?.absoluteString == "about:blank" {
            decisionHandler(.cancel)
            app?.newWindow(tabbedWith: window, showing: url)
            window?.close()
            return
        }
        if !isMain || ["about", "blob", "data"].contains(url.scheme ?? "") || app?.isPx0(url) == true {
            return decisionHandler(.allow)
        }
        NSWorkspace.shared.open(url)
        decisionHandler(.cancel)
        // A window opened only to show an outside link has nothing else to show.
        if webView.url == nil || webView.url?.absoluteString == "about:blank" {
            window?.close()
        }
    }

    /// A file the page cannot show (⌘-click on a Markdown link to a workspace
    /// file) is saved to Downloads, as a browser would.
    func webView(_ webView: WKWebView, decidePolicyFor response: WKNavigationResponse,
                 decisionHandler: @escaping (WKNavigationResponsePolicy) -> Void) {
        let http = response.response as? HTTPURLResponse
        let attachment = http?.value(forHTTPHeaderField: "Content-Disposition")?.lowercased().hasPrefix("attachment") == true
        guard attachment || !response.canShowMIMEType else { return decisionHandler(.allow) }
        guard response.isForMainFrame, let url = response.response.url, app?.isPx0(url) == true else { return decisionHandler(.cancel) }
        decisionHandler(.download)
    }

    func webView(_ webView: WKWebView, navigationResponse: WKNavigationResponse, didBecome download: WKDownload) {
        download.delegate = self
    }

    func download(_ download: WKDownload, decideDestinationUsing response: URLResponse, suggestedFilename: String,
                  completionHandler: @escaping (URL?) -> Void) {
        let fm = FileManager.default
        guard let dir = fm.urls(for: .downloadsDirectory, in: .userDomainMask).first else { return completionHandler(nil) }
        let name = (suggestedFilename as NSString).lastPathComponent as NSString
        var dest = dir.appendingPathComponent(name as String)
        var n = 2
        while fm.fileExists(atPath: dest.path) { // never overwrites
            let ext = name.pathExtension
            dest = dir.appendingPathComponent("\(name.deletingPathExtension) \(n)" + (ext.isEmpty ? "" : "." + ext))
            n += 1
        }
        downloadDestination = dest
        completionHandler(dest)
    }

    func downloadDidFinish(_ download: WKDownload) {
        if let dest = downloadDestination { NSWorkspace.shared.activateFileViewerSelecting([dest]) }
        if webView.backForwardList.currentItem == nil { window?.close() } // opened only for this file
    }

    func download(_ download: WKDownload, didFailWithError error: Error, resumeData: Data?) {
        let a = NSAlert()
        a.messageText = "Could not save the file"
        a.informativeText = error.localizedDescription
        present(a) { _ in }
    }

    func webView(_ webView: WKWebView, createWebViewWith configuration: WKWebViewConfiguration,
                 for action: WKNavigationAction, windowFeatures: WKWindowFeatures) -> WKWebView? {
        if let url = action.request.url, url.scheme?.hasPrefix("http") == true, app?.isPx0(url) == false {
            NSWorkspace.shared.open(url)
            return nil
        }
        // pxi's own pages (a PR review, a workspace opened in a "new tab")
        // open as a new pxi window, in the same window group as this one. Not
        // with WebKit's configuration: that shares this window's page process,
        // so one freezing would freeze the other.
        guard let app else { return nil }
        if let url = action.request.url, app.isPx0(url) {
            app.newWindow(tabbedWith: window, showing: url)
            return nil
        }
        let wc = app.newWindow(configuration: configuration, tabbedWith: window)
        return wc.webView
    }

    func webViewDidClose(_ webView: WKWebView) {
        closeConfirmed = true
        window?.close()
    }

    // MARK: - JavaScript dialogs (WKWebView shows none unless asked)

    func webView(_ webView: WKWebView, runJavaScriptAlertPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping () -> Void) {
        let a = NSAlert()
        a.messageText = message
        a.addButton(withTitle: "OK")
        present(a) { _ in completionHandler() }
    }

    func webView(_ webView: WKWebView, runJavaScriptConfirmPanelWithMessage message: String,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (Bool) -> Void) {
        let a = NSAlert()
        a.messageText = message
        a.addButton(withTitle: "OK")
        a.addButton(withTitle: "Cancel")
        present(a) { completionHandler($0 == .alertFirstButtonReturn) }
    }

    func webView(_ webView: WKWebView, runJavaScriptTextInputPanelWithPrompt prompt: String, defaultText: String?,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping (String?) -> Void) {
        let a = NSAlert()
        a.messageText = prompt
        let field = NSTextField(frame: NSRect(x: 0, y: 0, width: 320, height: 24))
        field.stringValue = defaultText ?? ""
        a.accessoryView = field
        a.addButton(withTitle: "OK")
        a.addButton(withTitle: "Cancel")
        a.window.initialFirstResponder = field
        present(a) { completionHandler($0 == .alertFirstButtonReturn ? field.stringValue : nil) }
    }

    func webView(_ webView: WKWebView, runOpenPanelWith parameters: WKOpenPanelParameters,
                 initiatedByFrame frame: WKFrameInfo, completionHandler: @escaping ([URL]?) -> Void) {
        let panel = NSOpenPanel()
        panel.allowsMultipleSelection = parameters.allowsMultipleSelection
        panel.canChooseDirectories = parameters.allowsDirectories
        panel.canChooseFiles = true
        guard let window else { return completionHandler(nil) }
        panel.beginSheetModal(for: window) { completionHandler($0 == .OK ? panel.urls : nil) }
    }

    /// The Finder folder picker, as a sheet on this window: the workbench's
    /// "Open Folder…" button and File > Open Folder… (⌘O).
    func chooseFolder() {
        let panel = NSOpenPanel()
        panel.canChooseDirectories = true
        panel.canChooseFiles = false
        panel.allowsMultipleSelection = false
        panel.prompt = "Open"
        panel.message = "Choose a folder or repository to open in pxi"
        guard let window else { return }
        panel.beginSheetModal(for: window) { [weak self] r in
            guard r == .OK, let url = panel.url else { return }
            self?.openTarget(url.path)
        }
    }

    func present(_ alert: NSAlert, _ done: @escaping (NSApplication.ModalResponse) -> Void) {
        if let window, window.isVisible {
            alert.beginSheetModal(for: window, completionHandler: done)
        } else {
            done(alert.runModal())
        }
    }

    // MARK: - Closing: the page's "leave page?" checks (unsaved edits, agents still writing)

    enum Leaving { case safe, unsaved, stuck }

    /// Asks the page whether leaving would lose work, the way a browser does on
    /// close: the page marks that by cancelling `beforeunload`. A page that does
    /// not answer within 3 seconds is stuck, so it cannot block Close and Quit.
    func checkLeaving(_ done: @escaping (Leaving) -> Void) {
        var answered = false
        let finish = { (r: Leaving) in
            guard !answered else { return }
            answered = true
            done(r)
        }
        let js = "const e = new Event('beforeunload', {cancelable: true}); window.dispatchEvent(e); return e.defaultPrevented;"
        webView.callAsyncJavaScript(js, arguments: [:], in: nil, in: .page) { result in
            if case .success(let v) = result, (v as? Bool) == true { finish(.unsaved) } else { finish(.safe) }
        }
        DispatchQueue.main.asyncAfter(deadline: .now() + 3) { finish(.stuck) }
    }

    /// Before the app replaces the page (Reload, Open Folder, Workbench): asks
    /// when that loses unsaved work. Asked here rather than left to WebKit's
    /// prompt below, because after a Cancel there WebKit counts the window as
    /// still loading for good, and folders opened in it later never load.
    private func askBeforeLeaving(then go: @escaping () -> Void) {
        guard webView.backForwardList.currentItem != nil else { return go() } // nothing loaded yet
        checkLeaving { [weak self] state in
            guard let self else { return }
            if state == .safe { return go() }
            self.confirmLeave(stuck: state == .stuck) { leave in
                if leave {
                    self.leaveConfirmed = true
                    go()
                } else {
                    self.sessionAfterLoad = nil // it was waiting for the page that will not load
                }
            }
        }
    }

    private func confirmLeave(stuck: Bool, _ done: @escaping (Bool) -> Void) {
        let a = NSAlert()
        a.messageText = "Leave this page?"
        a.informativeText = stuck
            ? "It is not responding. Any unsaved edits in it will be lost."
            : "It has unsaved edits, or an agent is still changing files. Leaving loses the unsaved edits."
        a.addButton(withTitle: "Leave")
        a.addButton(withTitle: "Cancel")
        a.buttons.first?.hasDestructiveAction = true
        present(a) { done($0 == .alertFirstButtonReturn) }
    }

    /// The same for navigation the page starts itself (Back, its Reload command).
    /// WebKit has no public name for this on the Mac, and leaves without asking
    /// when it is missing.
    @objc(_webView:runBeforeUnloadConfirmPanelWithMessage:initiatedByFrame:completionHandler:)
    func confirmLeavingPage(_ webView: WKWebView, message: String, frame: WKFrameInfo,
                            completionHandler: @escaping (Bool) -> Void) {
        if leaveConfirmed { return completionHandler(true) }
        confirmLeave(stuck: false, completionHandler)
    }

    func windowShouldClose(_ sender: NSWindow) -> Bool {
        if closeConfirmed { return true }
        if checkingClose { return false }
        checkingClose = true
        checkLeaving { [weak self] state in
            guard let self else { return }
            self.checkingClose = false
            if state == .safe {
                self.closeConfirmed = true
                self.window?.close()
                return
            }
            let a = NSAlert()
            a.messageText = "Close this window?"
            a.informativeText = state == .stuck
                ? "It is not responding. Any unsaved edits in it will be lost."
                : "It has unsaved edits, or an agent is still changing files. Closing loses the unsaved edits."
            a.addButton(withTitle: "Close")
            a.addButton(withTitle: "Cancel")
            a.buttons.first?.hasDestructiveAction = true
            self.present(a) { r in
                if r == .alertFirstButtonReturn {
                    self.closeConfirmed = true
                    self.window?.close()
                }
            }
        }
        return false
    }

    func windowWillClose(_ notification: Notification) {
        app?.windowClosed(self)
    }

    // MARK: - Menu actions (reached through the responder chain)

    @objc func reloadPage(_ sender: Any?) { askBeforeLeaving { [weak self] in self?.webView.reload() } }
    // Same history as the title bar's arrows: px0's code navigation in a
    // workspace, the page's own history elsewhere.
    @objc func goBack(_ sender: Any?) { webView.evaluateJavaScript("window.pxiNative ? window.pxiNative.back() : history.back()") }
    @objc func goForward(_ sender: Any?) { webView.evaluateJavaScript("window.pxiNative ? window.pxiNative.forward() : history.forward()") }

    @objc func showWorkbench(_ sender: Any?) {
        if let url = app?.baseURL { load(url) }
    }

    @objc func zoomIn(_ sender: Any?) { setZoom(webView.pageZoom * 1.1) }
    @objc func zoomOut(_ sender: Any?) { setZoom(webView.pageZoom / 1.1) }
    @objc func actualSize(_ sender: Any?) { setZoom(1) }

    private func setZoom(_ z: CGFloat) {
        let clamped = min(3, max(0.5, z))
        webView.pageZoom = clamped
        UserDefaults.standard.set(Double(clamped), forKey: "pageZoom")
        app?.applyZoom(clamped, except: self)
    }

    /// Opens a folder (or PR URL) as a pxi workspace in this window, through the
    /// workbench's own API so it lands in Recent like any other. Waits until a
    /// pxi page has finished loading: the request needs the page's origin.
    private enum Pending { case folder(String), session(roots: [String], id: String) }
    private var pendingTargets: [Pending] = []
    private var sessionAfterLoad: String?

    func openTarget(_ target: String) { queue(.folder(target)) }

    /// A Claude Code session's changes (pxi://session links, fork_session.go),
    /// one workspace per repository the session changed: each in the window
    /// that already has it open, else the first in this window if it is on the
    /// workbench (or a new window) and the others as tabs of that window.
    func openSession(roots: [String], id: String) { queue(.session(roots: roots, id: id)) }

    private func queue(_ p: Pending) {
        guard let url = webView.url, app?.isPx0(url) == true, !webView.isLoading else {
            pendingTargets.append(p)
            return
        }
        run(p)
    }

    private func flushPendingTargets() {
        // Kept until the workspace page itself has run it: a workspace that is
        // still starting shows a holding page first, which then reloads.
        if let id = sessionAfterLoad { runSession(id) }
        guard !pendingTargets.isEmpty, let url = webView.url, app?.isPx0(url) == true else { return }
        let targets = pendingTargets
        pendingTargets = []
        targets.forEach(run)
    }

    private func run(_ p: Pending) {
        switch p {
        case .folder(let target):
            resolve(target) { [weak self] url in self?.load(url) }
        case .session(let roots, let id):
            resolveAll(roots, []) { [weak self] urls in
                guard let self, let app = self.app else { return }
                let home = { (u: URL?) in u.map { $0.path.isEmpty ? "/" : $0.path } }
                var onHome = home(self.webView.url) == home(app.baseURL)
                var anchor: NSWindow?
                for url in urls {
                    let wc: BrowserWindowController
                    if let showing = app.allControllers.first(where: { $0.shows(url) }) {
                        wc = showing
                    } else if onHome {
                        wc = self
                        onHome = false
                    } else {
                        wc = app.newWindow(tabbedWith: anchor)
                    }
                    if anchor == nil { anchor = wc.window }
                    wc.showSession(id, at: url)
                }
                anchor?.makeKeyAndOrderFront(nil) // the first repository's tab in front
            }
        }
    }

    /// Workspace URLs for folders, in order; a folder that fails is reported and skipped.
    private func resolveAll(_ targets: [String], _ done: [URL], then finish: @escaping ([URL]) -> Void) {
        guard let first = targets.first else { return finish(done) }
        let rest = Array(targets.dropFirst())
        resolve(first, then: { [weak self] url in self?.resolveAll(rest, done + [url], then: finish) },
                failed: { [weak self] in self?.resolveAll(rest, done, then: finish) })
    }

    /// Whether this window shows the workspace at url (a page anywhere under it).
    func shows(_ url: URL) -> Bool {
        guard let p = webView.url?.path, url.path.count > 1 else { return false }
        let base = url.path.hasSuffix("/") ? url.path : url.path + "/"
        return p == url.path || p.hasPrefix(base)
    }

    private func showSession(_ id: String, at url: URL) {
        window?.makeKeyAndOrderFront(nil)
        NSApp.activate(ignoringOtherApps: true)
        if shows(url), !webView.isLoading {
            runSession(id)
        } else {
            sessionAfterLoad = id
            load(url)
        }
    }

    /// Loads web/pxi/session.js on first use and asks it to open the session.
    private func runSession(_ id: String) {
        let js = """
        if (!document.getElementById('tabs')) return null; // the workspace's holding page; it reloads when ready
        // The page sets pxiNative once it has started (main.js, after loading the tree).
        for (let i = 0; i < 100 && !(window.pxiNative && window.pxiNative.lib); i++) await new Promise(r => setTimeout(r, 100));
        if (!window.pxiNative || !window.pxiNative.lib) return 'This window cannot show Claude sessions.';
        if (!window.pxiSession) {
          await new Promise((ok, no) => {
            const s = document.createElement('script');
            s.src = 'static/pxi/session.js';
            s.onload = ok;
            s.onerror = () => no(new Error('could not load static/pxi/session.js'));
            document.head.append(s);
          });
        }
        return await window.pxiSession(id);
        """
        webView.callAsyncJavaScript(js, arguments: ["id": id], in: nil, in: .page) { [weak self] result in
            guard let self else { return }
            var message: String?
            switch result {
            case .success(let v):
                message = v as? String
                if message == nil { return } // holding page: run again when the workspace loads
                self.sessionAfterLoad = nil
            case .failure(let e):
                if self.sessionAfterLoad != nil { return } // the page navigated away mid-run; the next load retries
                message = e.localizedDescription
            }
            self.snapshotForDebugging()
            if let message, !message.isEmpty {
                let a = NSAlert()
                a.messageText = "Could not show the Claude session"
                a.informativeText = message
                self.present(a) { _ in }
            }
        }
    }

    /// The workspace URL for a folder or PR URL; reports failures itself.
    private func resolve(_ target: String, then done: @escaping (URL) -> Void, failed: (() -> Void)? = nil) {
        let js = """
        const r = await fetch(new URL('/api/wb/open', location.origin), {
          method: 'POST', headers: {'Content-Type': 'application/json'}, body: JSON.stringify({target})
        });
        const j = await r.json();
        if (j.error) return {error: String(j.error)};
        if (j.needClone) return {needClone: true};
        return {href: new URL(j.href, location.origin).href};
        """
        webView.callAsyncJavaScript(js, arguments: ["target": target], in: nil, in: .page) { [weak self] result in
            guard let self else { return }
            var message: String?
            switch result {
            case .success(let v):
                let d = v as? [String: Any] ?? [:]
                if let href = d["href"] as? String, let url = URL(string: href) {
                    done(url)
                } else if d["needClone"] as? Bool == true, let base = self.app?.baseURL {
                    self.load(base) // the workbench asks where the clone is
                } else {
                    message = d["error"] as? String ?? "The workbench did not open it."
                }
            case .failure(let e):
                message = e.localizedDescription
            }
            if let message {
                let a = NSAlert()
                a.messageText = "Could not open \(target)"
                a.informativeText = message
                self.present(a) { _ in }
                failed?()
            }
        }
    }
}

private extension Double {
    var nonZero: Double? { self == 0 ? nil : self }
}

/// Shown until the first page loads, and for startup errors.
final class LoadingView: NSView {
    private let spinner = NSProgressIndicator()
    private let label = NSTextField(wrappingLabelWithString: "")
    private let logButton = NSButton(title: "Show Log", target: nil, action: nil)
    private var logURL: URL?
    private(set) var isShowingError = false

    override init(frame: NSRect) {
        super.init(frame: frame)
        wantsLayer = true
        layer?.backgroundColor = NSColor.windowBackgroundColor.cgColor
        spinner.style = .spinning
        spinner.controlSize = .regular
        label.alignment = .center
        label.textColor = .secondaryLabelColor
        label.maximumNumberOfLines = 0
        logButton.target = self
        logButton.action = #selector(showLog)
        logButton.isHidden = true
        let stack = NSStackView(views: [spinner, label, logButton])
        stack.orientation = .vertical
        stack.spacing = 12
        stack.translatesAutoresizingMaskIntoConstraints = false
        addSubview(stack)
        NSLayoutConstraint.activate([
            stack.centerXAnchor.constraint(equalTo: centerXAnchor),
            stack.centerYAnchor.constraint(equalTo: centerYAnchor),
            stack.widthAnchor.constraint(lessThanOrEqualToConstant: 560),
        ])
    }

    required init?(coder: NSCoder) { fatalError("unused") }

    override func updateLayer() {
        layer?.backgroundColor = NSColor.windowBackgroundColor.cgColor
    }

    func show(message: String?, isError: Bool = false, logURL: URL? = nil) {
        isHidden = false
        isShowingError = isError
        label.stringValue = message ?? ""
        label.textColor = isError ? .systemRed : .secondaryLabelColor
        spinner.isHidden = isError
        if isError { spinner.stopAnimation(nil) } else { spinner.startAnimation(nil) }
        self.logURL = logURL
        logButton.isHidden = logURL == nil
    }

    func hide() {
        spinner.stopAnimation(nil)
        isHidden = true
        isShowingError = false
    }

    @objc private func showLog() {
        if let logURL { NSWorkspace.shared.open(logURL) }
    }
}
