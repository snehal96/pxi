import Cocoa
import CryptoKit

/// Tells the user when a newer pxi is out and installs it when asked.
///
/// Once a day (and at launch) it reads the repository's releases; a newer
/// pxi-v* release with a pxi-mac.zip (.github/workflows/pxi-release.yml) puts
/// an Update button in each window's title bar, renames pxi > Check for
/// Updates… to Install pxi <version>…, and posts one Mac notification for that
/// version. Install and Restart downloads the zip, checks it against its
/// .sha256, its bundle id, version and signature, then restarts pxi into it
/// with the same windows (AppDelegate.restartApp(installing:)).
///
/// Release builds check by themselves (Info.plist PxiUpdates = auto, set by
/// the release workflow). Builds from source only check from the menu: a
/// release may be older than the code they were built from.
/// `defaults write dev.snehal96.pxi pxi.checkForUpdates -bool false` stops the
/// daily check. One request a day; nothing is kept but the version numbers.
final class Updater: NSObject {
    static let shared = Updater()

    struct Release {
        let version: String
        let notes: String
        let page: URL
        let zip: URL
        let sum: URL?
    }

    private static let feed = URL(string: ProcessInfo.processInfo.environment["PXI_UPDATE_FEED"]
        ?? "https://api.github.com/repos/snehal96/pxi/releases?per_page=10")!
    /// No cache and no cookies: always the current release list and files.
    private static let session: URLSession = {
        let c = URLSessionConfiguration.ephemeral
        c.requestCachePolicy = .reloadIgnoringLocalCacheData
        c.urlCache = nil
        return URLSession(configuration: c)
    }()
    private static let skipKey = "pxi.skipVersion"
    private static let notifiedKey = "pxi.notifiedVersion"
    private static let enabledKey = "pxi.checkForUpdates"

    let current = Bundle.main.object(forInfoDictionaryKey: "CFBundleShortVersionString") as? String ?? "0"
    private(set) var available: Release?
    private(set) var installing = false
    weak var menuItem: NSMenuItem?
    private var timer: Timer?
    private var checking = false

    /// The version the title bar offers: none once skipped.
    var shownVersion: String? {
        guard let v = available?.version, v != UserDefaults.standard.string(forKey: Self.skipKey) else { return nil }
        return v
    }

    func start() {
        let automatic = Bundle.main.object(forInfoDictionaryKey: "PxiUpdates") as? String == "auto"
        guard automatic, UserDefaults.standard.object(forKey: Self.enabledKey) as? Bool ?? true else { return }
        DispatchQueue.main.asyncAfter(deadline: .now() + 8) { self.check(manual: false) }
        let t = Timer(timeInterval: 24 * 3600, repeats: true) { [weak self] _ in self?.check(manual: false) }
        t.tolerance = 3600
        RunLoop.main.add(t, forMode: .common)
        timer = t
    }

    /// pxi > Check for Updates… / Install pxi <version>…
    @objc func menuAction(_ sender: Any?) {
        if available != nil { showPrompt() } else { check(manual: true) }
    }

    // MARK: - Checking

    func check(manual: Bool) {
        guard !checking, !installing else { return }
        checking = true
        var req = URLRequest(url: Self.feed, timeoutInterval: 20)
        req.setValue("application/vnd.github+json", forHTTPHeaderField: "Accept")
        req.setValue("pxi", forHTTPHeaderField: "User-Agent")
        Self.session.dataTask(with: req) { data, resp, err in
            let ok = (resp as? HTTPURLResponse)?.statusCode == 200
            let newest = ok ? data.flatMap(Self.newest) : nil
            DispatchQueue.main.async {
                self.checking = false
                if !ok {
                    if manual { self.tell("Could not check for updates", err?.localizedDescription ?? "GitHub did not answer. Try again later.") }
                    return
                }
                if let r = newest, Self.compare(r.version, self.current) > 0 {
                    self.available = r
                    self.refresh()
                    if manual { self.showPrompt() } else { self.notifyOnce(r) }
                } else if manual {
                    self.tell("pxi is up to date", "You have pxi \(self.current), the newest version.")
                }
            }
        }.resume()
    }

    /// The highest published pxi-v* release that has a pxi-mac.zip.
    static func newest(_ data: Data) -> Release? {
        guard let list = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] else { return nil }
        var best: Release?
        for r in list {
            guard r["draft"] as? Bool != true, r["prerelease"] as? Bool != true,
                  let tag = r["tag_name"] as? String, tag.hasPrefix("pxi-v"),
                  let page = (r["html_url"] as? String).flatMap(URL.init(string:)) else { continue }
            let assets = r["assets"] as? [[String: Any]] ?? []
            func asset(_ name: String) -> URL? {
                assets.first { $0["name"] as? String == name }.flatMap { ($0["browser_download_url"] as? String).flatMap(URL.init(string:)) }
            }
            guard let zip = asset("pxi-mac.zip") else { continue }
            let rel = Release(version: String(tag.dropFirst(5)), notes: r["body"] as? String ?? "", page: page,
                              zip: zip, sum: asset("pxi-mac.zip.sha256"))
            if best == nil || compare(rel.version, best!.version) > 0 { best = rel }
        }
        return best
    }

    /// "0.10.1" vs "0.9": numeric, part by part; anything after "-" is ignored.
    static func compare(_ a: String, _ b: String) -> Int {
        func parts(_ s: String) -> [Int] {
            s.split(separator: "-").first.map { $0.split(separator: ".").map { Int($0) ?? 0 } } ?? []
        }
        let x = parts(a), y = parts(b)
        for i in 0..<max(x.count, y.count) {
            let p = i < x.count ? x[i] : 0, q = i < y.count ? y[i] : 0
            if p != q { return p < q ? -1 : 1 }
        }
        return 0
    }

    // MARK: - Telling the user

    private func refresh() {
        if let r = available {
            menuItem?.title = installing ? "Installing pxi \(r.version)…" : "Install pxi \(r.version)…"
        } else {
            menuItem?.title = "Check for Updates…"
        }
        menuItem?.isEnabled = !installing
        (NSApp.delegate as? AppDelegate)?.allControllers.forEach { $0.titleBar.setUpdate(shownVersion, installing: installing) }
    }

    private func notifyOnce(_ r: Release) {
        let d = UserDefaults.standard
        guard r.version != d.string(forKey: Self.skipKey), r.version != d.string(forKey: Self.notifiedKey) else { return }
        d.set(r.version, forKey: Self.notifiedKey)
        Notifier.shared.post(title: "pxi \(r.version) is available",
                             body: "You have \(current). Click to install it; pxi restarts with the same windows.",
                             id: "pxi-update-\(r.version)", info: ["update": r.version])
    }

    func showPrompt() {
        guard let r = available, !installing else { return }
        NSApp.activate(ignoringOtherApps: true)
        let a = NSAlert()
        a.messageText = "pxi \(r.version) is available"
        a.informativeText = "You have pxi \(current). Installing restarts pxi and reopens your windows; it asks first if a window has unsaved edits."
        a.addButton(withTitle: "Install and Restart")
        a.addButton(withTitle: "Later")
        a.addButton(withTitle: "Skip This Version")
        a.accessoryView = notesView(r)
        let done: (NSApplication.ModalResponse) -> Void = { res in
            switch res {
            case .alertFirstButtonReturn: self.install(r)
            case .alertThirdButtonReturn:
                UserDefaults.standard.set(r.version, forKey: Self.skipKey)
                self.refresh()
            default: break
            }
        }
        if let w = Self.sheetWindow { a.beginSheetModal(for: w, completionHandler: done) } else { done(a.runModal()) }
    }

    private func notesView(_ r: Release) -> NSView {
        let scroll = NSScrollView(frame: NSRect(x: 0, y: 0, width: 420, height: 170))
        scroll.hasVerticalScroller = true
        scroll.borderType = .bezelBorder
        let text = NSTextView(frame: scroll.bounds)
        text.isEditable = false
        text.textContainerInset = NSSize(width: 4, height: 6)
        text.autoresizingMask = [.width]
        // GitHub's notes are Markdown: inline styles are drawn, "## " heading marks dropped.
        let raw = r.notes.isEmpty ? "No release notes." : String(r.notes.prefix(8000))
            .replacingOccurrences(of: "(?m)^#{1,6} +", with: "", options: .regularExpression)
        let notes = NSMutableAttributedString(
            attributedString: (try? NSAttributedString(markdown: raw, options: .init(interpretedSyntax: .inlineOnlyPreservingWhitespace)))
                ?? NSAttributedString(string: raw))
        notes.addAttributes([.font: NSFont.systemFont(ofSize: 11), .foregroundColor: NSColor.labelColor],
                            range: NSRange(location: 0, length: notes.length))
        text.textStorage?.setAttributedString(notes)
        scroll.documentView = text
        return scroll
    }

    private func tell(_ title: String, _ body: String, page: URL? = nil) {
        let a = NSAlert()
        a.messageText = title
        a.informativeText = body
        a.addButton(withTitle: "OK")
        if page != nil { a.addButton(withTitle: "Open Download Page") }
        let done: (NSApplication.ModalResponse) -> Void = { res in
            if res == .alertSecondButtonReturn, let page { NSWorkspace.shared.open(page) }
        }
        if let w = Self.sheetWindow { a.beginSheetModal(for: w, completionHandler: done) } else { done(a.runModal()) }
    }

    /// The window to show a sheet on, if one can take it.
    private static var sheetWindow: NSWindow? {
        let w = NSApp.keyWindow ?? (NSApp.delegate as? AppDelegate)?.allControllers.first?.window
        return w?.attachedSheet == nil ? w : nil
    }

    // MARK: - Installing

    private func install(_ r: Release) {
        guard !installing else { return }
        installing = true
        refresh()
        Task.detached {
            do {
                let app = try await Self.fetch(r)
                await MainActor.run { (NSApp.delegate as? AppDelegate)?.restartApp(installing: app) }
            } catch {
                await MainActor.run {
                    self.installCancelled()
                    self.tell("pxi \(r.version) was not installed", error.localizedDescription, page: r.page)
                }
            }
        }
    }

    /// The restart was cancelled (a window had unsaved edits) or the install failed.
    func installCancelled(discarding app: URL? = nil) {
        // fetch's work folder: <work>/x/pxi.app
        if let app { try? FileManager.default.removeItem(at: app.deletingLastPathComponent().deletingLastPathComponent()) }
        installing = false
        refresh()
    }

    struct Failure: LocalizedError {
        let errorDescription: String?
        init(_ s: String) { errorDescription = s }
    }

    /// Downloads and checks the new pxi.app; returns it, next to this one on the same volume.
    private static func fetch(_ r: Release) async throws -> URL {
        let fm = FileManager.default
        let me = Bundle.main.bundleURL
        let dir = me.deletingLastPathComponent()
        guard fm.isWritableFile(atPath: dir.path) else {
            throw Failure("pxi cannot replace itself in \(dir.path). Download it from the release page instead.")
        }
        let work = try fm.url(for: .itemReplacementDirectory, in: .userDomainMask, appropriateFor: me, create: true)
        do {
            let (tmp, resp) = try await Self.session.download(from: r.zip)
            guard (resp as? HTTPURLResponse)?.statusCode == 200 else { throw Failure("The download failed (\((resp as? HTTPURLResponse)?.statusCode ?? 0)).") }
            let zip = work.appendingPathComponent("pxi-mac.zip")
            try fm.moveItem(at: tmp, to: zip)
            if let sumURL = r.sum {
                let (data, sresp) = try await Self.session.data(from: sumURL)
                guard (sresp as? HTTPURLResponse)?.statusCode == 200,
                      let want = String(data: data, encoding: .utf8)?.split(whereSeparator: { $0 == " " || $0 == "\n" }).first?.lowercased()
                else { throw Failure("Could not read the download's checksum.") }
                let have = SHA256.hash(data: try Data(contentsOf: zip, options: .mappedIfSafe)).map { String(format: "%02x", $0) }.joined()
                guard have == want else { throw Failure("The download is damaged (its checksum does not match). Try again.") }
            }
            let out = work.appendingPathComponent("x")
            guard run("/usr/bin/ditto", ["-x", "-k", zip.path, out.path]) else { throw Failure("Could not unpack the download.") }
            let app = out.appendingPathComponent("pxi.app")
            let info = NSDictionary(contentsOf: app.appendingPathComponent("Contents/Info.plist"))
            guard info?["CFBundleIdentifier"] as? String == Bundle.main.bundleIdentifier else { throw Failure("The download is not pxi.") }
            guard info?["CFBundleShortVersionString"] as? String == r.version else { throw Failure("The download is not pxi \(r.version).") }
            guard run("/usr/bin/codesign", ["--verify", "--deep", "--strict", app.path]) else { throw Failure("The download's signature is not valid.") }
            try? fm.removeItem(at: zip)
            return app
        } catch {
            try? fm.removeItem(at: work)
            throw error
        }
    }

    private static func run(_ tool: String, _ args: [String]) -> Bool {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: tool)
        p.arguments = args
        p.standardOutput = FileHandle.nullDevice
        p.standardError = FileHandle.nullDevice
        guard (try? p.run()) != nil else { return false }
        p.waitUntilExit()
        return p.terminationStatus == 0
    }

    /// Run by AppDelegate as pxi quits: once this process is gone, swap the
    /// new app in (putting the old one back if that fails) and open it.
    static func relaunch(into new: URL) {
        let p = Process()
        p.executableURL = URL(fileURLWithPath: "/bin/sh")
        p.arguments = ["-c", """
            while kill -0 "$1" 2>/dev/null; do sleep 0.2; done
            work="$(dirname "$(dirname "$2")")"
            if mv "$0" "$work/old.app"; then
              if mv "$2" "$0"; then rm -rf "$work"; else mv "$work/old.app" "$0"; fi
            fi
            /usr/bin/open "$0"
            """, Bundle.main.bundlePath, String(ProcessInfo.processInfo.processIdentifier), new.path]
        try? p.run()
    }
}
