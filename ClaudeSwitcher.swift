// Claude Switcher: a menu bar app that keeps exactly one Claude account active on this Mac,
// in the Claude desktop app and in Claude Code (the `claude` command).
// Each extra account = its own desktop data folder (--user-data-dir) + its own Claude Code folder (CLAUDE_CONFIG_DIR).
// The main account uses Claude's normal folders. List and state live in ~/.config/claude-accounts.
import AppKit
import SwiftUI

// MARK: - Data

struct Profile: Codable, Identifiable, Equatable {
    var id: String
    var color: String
    var cli: String?   // nil = main account (~/.claude)
    var desk: String?  // nil = main account (Claude's normal data folder)
    var name: String?  // last name and plan seen, kept because the Claude app's copy gets compacted away
    var plan: String?
}

struct Store: Codable {
    var version = 2
    var profiles: [Profile]
}

struct Identity {
    var loggedIn = false
    var name: String?
    var email: String?
    var plan: String?
    var account: String?
}

let home = FileManager.default.homeDirectoryForCurrentUser.path
let cfgDir = home + "/.config/claude-accounts"
let photoDir = cfgDir + "/photos"
let claudeBundle = "com.anthropic.claudefordesktop"
let initialColor = "#D15F23"  // the color Claude gives a letter avatar when there is no photo
let palette = ["#D97757", "#4F7DD9", "#3E9B6E", "#9466E0", "#C9558A", "#B08A3E"]
// The terminal part (which account claude opens, folders, adding from the terminal) is the claude-switcher program,
// in Go, inside this app; it owns the account list. The app asks it for the list and for every change to it.
let switcherBin = Bundle.main.bundlePath + "/Contents/MacOS/claude-switcher"

/// The account list as claude-switcher answers it after every command: the profiles, the default and the folders.
struct SwitcherState: Decodable {
    var profiles: [Profile]
    var `default`: String
    var fixed: Bool
}

/// Runs claude-switcher with args; the state it answers, or the error it gave.
func switcher(_ args: [String]) -> Result<SwitcherState, Error> {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: switcherBin)
    p.arguments = args
    let out = Pipe(), err = Pipe()
    p.standardOutput = out
    p.standardError = err
    do { try p.run() } catch { return .failure(error) }
    let data = out.fileHandleForReading.readDataToEndOfFile()
    let msg = String(decoding: err.fileHandleForReading.readDataToEndOfFile(), as: UTF8.self)
    p.waitUntilExit()
    guard p.terminationStatus == 0 else {
        let text = msg.replacingOccurrences(of: "claude-switcher: ", with: "").trimmingCharacters(in: .whitespacesAndNewlines)
        return .failure(NSError(domain: "claude-switcher", code: Int(p.terminationStatus), userInfo: [NSLocalizedDescriptionKey: text]))
    }
    do { return .success(try JSONDecoder().decode(SwitcherState.self, from: data)) } catch { return .failure(error) }
}

/// One of an account's plan limits as claude-switcher reads them: how much is used (0-1) and when it starts over.
struct LimitWindow: Decodable, Equatable {
    var name: String
    var used: Double
    var reset: Date?
}

struct AccountLimits: Decodable, Equatable {
    var windows: [LimitWindow]?
    var atLimit: Bool?
    var error: String?
}

/// Every account's limits, from `claude-switcher limits`; it runs Claude Code to wake a login, so it needs claude's folder
/// on PATH, which an app started from the Finder doesn't have.
func readLimits(claude: String?) -> [String: AccountLimits]? {
    var env = ProcessInfo.processInfo.environment
    if let claude { env["PATH"] = (claude as NSString).deletingLastPathComponent + ":" + (env["PATH"] ?? "/usr/bin:/bin") }
    let r = run(switcherBin, ["limits"], env: env)
    guard r.code == 0 else { return nil }
    let d = JSONDecoder()
    d.dateDecodingStrategy = .iso8601
    return try? d.decode([String: AccountLimits].self, from: Data(r.out.utf8))
}

/// "5h 8%  ·  week 18%", and whether any of them is nearly used up.
func limitsText(_ l: AccountLimits) -> (text: String, high: Bool)? {
    guard let ws = l.windows, !ws.isEmpty else { return nil }
    let text = ws.map { "\($0.name) \(Int(($0.used * 100).rounded()))%" }.joined(separator: "  ·  ")
    return (l.atLimit == true ? text + "  ·  at its limit" : text, l.atLimit == true || ws.contains { $0.used >= 0.9 })
}

/// "5h resets at 02:30, week resets Tue 20:00", for the tooltip.
func limitsHelp(_ l: AccountLimits) -> String {
    let f = DateFormatter()
    f.setLocalizedDateFormatFromTemplate("EEE HH:mm")
    return (l.windows ?? []).compactMap { w in w.reset.map { "\(w.name) resets \(f.string(from: $0))" } }.joined(separator: ", ")
}

/// The folder after --user-data-dir= in a Claude command line, or nil for the main instance.
func userDataDir(from command: String) -> String? {
    guard let r = command.range(of: "--user-data-dir=") else { return nil }
    let rest = command[r.upperBound...]
    let end = rest.range(of: " --")?.lowerBound ?? rest.endIndex
    return String(rest[..<end]).trimmingCharacters(in: CharacterSet(charactersIn: "'\""))
}

/// "claude_max" -> "Max", "claude_ultra" -> "Ultra", "pro" -> "Pro".
func planName(_ s: String?) -> String? {
    guard var s, !s.isEmpty else { return nil }
    if s.hasPrefix("claude_") { s.removeFirst(7) }
    return s.split(separator: "_").map { $0.prefix(1).uppercased() + $0.dropFirst() }.joined(separator: " ")
}

@discardableResult
func run(_ path: String, _ args: [String], env: [String: String]? = nil) -> (code: Int32, out: String) {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: path)
    p.arguments = args
    if let env { p.environment = env }
    let pipe = Pipe()
    p.standardOutput = pipe
    p.standardError = Pipe()
    do { try p.run() } catch { return (-1, "") }
    let data = pipe.fileHandleForReading.readDataToEndOfFile()
    p.waitUntilExit()
    return (p.terminationStatus, String(decoding: data, as: UTF8.self))
}

func findClaude() -> String? {
    for c in [home + "/.local/bin/claude", "/opt/homebrew/bin/claude", "/usr/local/bin/claude"]
    where FileManager.default.isExecutableFile(atPath: c) { return c }
    let out = run("/bin/zsh", ["-ilc", "whence -p claude"]).out
    return out.split(separator: "\n").map { $0.trimmingCharacters(in: .whitespaces) }.last { $0.hasPrefix("/") }
}

func cliEnv(_ p: Profile) -> [String: String] {
    var env = ProcessInfo.processInfo.environment
    env["CLAUDE_CONFIG_DIR"] = p.cli
    return env
}

let mainDesk = home + "/Library/Application Support/Claude"
let accountsDir = home + "/.claude-accounts"

// MARK: - Names from earlier versions

// Earlier versions used Portuguese names on disk; the first launch of this one moves everything to the names above.

/// "principal" -> "main", "conta-3" -> "account-3", also at the start of a photo's file name ("conta-3-claude").
func migratedId(_ s: String) -> String {
    if s.hasPrefix("principal") { return "main" + s.dropFirst(9) }
    if s.hasPrefix("conta-") { return "account-" + s.dropFirst(6) }
    return s
}

/// "/Users/x/.claude-contas/conta-3/code" -> "/Users/x/.claude-accounts/account-3/code"; other paths stay.
func migratedPath(_ s: String) -> String {
    s.replacingOccurrences(of: "/.claude-contas/conta-", with: "/.claude-accounts/account-")
}

/// Moves an earlier version's accounts to the new names. It runs while the old perfis.json is there and removes it
/// last, so a run that fails is tried again on the next launch. Each moved account folder leaves a link at its old
/// path, because Claude Code keeps absolute paths (its plugins, a Claude opened before the move).
func migrateLegacyNames(home: String) throws {
    let fm = FileManager.default
    let oldCfg = home + "/.config/claude-contas", newCfg = home + "/.config/claude-accounts"
    let oldAcc = home + "/.claude-contas", newAcc = home + "/.claude-accounts"
    guard let data = fm.contents(atPath: oldCfg + "/perfis.json") else { return }
    var store = try JSONDecoder().decode(Store.self, from: data)
    let exists = { (path: String) in (try? fm.attributesOfItem(atPath: path)) != nil }  // a link, even a broken one, counts
    try fm.createDirectory(atPath: newAcc, withIntermediateDirectories: true)
    for e in (try? fm.contentsOfDirectory(atPath: oldAcc)) ?? [] {
        let from = oldAcc + "/" + e
        if let dest = try? fm.destinationOfSymbolicLink(atPath: from) {
            guard dest.hasPrefix("conta-") else { continue }  // a link this left behind (absolute) stays
            if !exists(newAcc + "/" + e) { try fm.createSymbolicLink(atPath: newAcc + "/" + e, withDestinationPath: migratedId(dest)) }
            try fm.removeItem(atPath: from)  // the name link (engineer-1 -> conta-3), now in the new folder
        } else if e.hasPrefix("conta-") {
            let to = newAcc + "/" + migratedId(e)
            try fm.moveItem(atPath: from, toPath: to)
            try fm.createSymbolicLink(atPath: from, withDestinationPath: to)
        }
    }
    try fm.createDirectory(atPath: newCfg, withIntermediateDirectories: true)
    for e in (try? fm.contentsOfDirectory(atPath: oldCfg)) ?? [] where e != "perfis.json" {
        let to = newCfg + "/" + (e == "fotos" ? "photos" : e)
        if !exists(to) { try fm.moveItem(atPath: oldCfg + "/" + e, toPath: to) }
    }
    let photos = newCfg + "/photos"
    for f in (try? fm.contentsOfDirectory(atPath: photos)) ?? [] where migratedId(f) != f {
        try? fm.removeItem(atPath: photos + "/" + migratedId(f))
        try fm.moveItem(atPath: photos + "/" + f, toPath: photos + "/" + migratedId(f))
    }
    if let a = try? String(contentsOfFile: newCfg + "/active-cli", encoding: .utf8) {
        try migratedPath(a).write(toFile: newCfg + "/active-cli", atomically: true, encoding: .utf8)
    }
    store.profiles = store.profiles.map { p in
        var p = p
        p.id = migratedId(p.id); p.cli = p.cli.map(migratedPath); p.desk = p.desk.map(migratedPath)
        return p
    }
    let enc = JSONEncoder()
    enc.outputFormatting = [.prettyPrinted, .sortedKeys]
    try enc.encode(store).write(to: URL(fileURLWithPath: newCfg + "/profiles.json"), options: .atomic)
    try fm.removeItem(atPath: oldCfg + "/perfis.json")
    if (try? fm.contentsOfDirectory(atPath: oldCfg))?.filter({ $0 != ".DS_Store" }).isEmpty == true { try? fm.removeItem(atPath: oldCfg) }
}

/// "Engineer 1" -> "engineer-1", "Rafaél Silva" -> "rafael-silva"; nil when nothing usable is left.
func folderSlug(_ name: String) -> String? {
    let s = name.folding(options: .diacriticInsensitive, locale: nil).lowercased()
        .components(separatedBy: CharacterSet.alphanumerics.inverted).filter { !$0.isEmpty }.joined(separator: "-")
    return s.isEmpty ? nil : s
}

/// Keeps one link named after the account (~/.claude-accounts/engineer-1 -> account-3) so its folder is easy to find.
/// The app keeps using the account-N path, so a renamed account only moves the link. A nil name removes it.
func syncNameLink(id: String, name: String?, in dir: String = accountsDir) {
    let fm = FileManager.default
    let mine = ((try? fm.contentsOfDirectory(atPath: dir)) ?? []).filter {
        (try? fm.destinationOfSymbolicLink(atPath: dir + "/" + $0)) == id
    }
    var want = name.flatMap(folderSlug)
    if let base = want {
        // a name already taken by a folder or another account's link gets -2, -3…
        var n = 2
        while let w = want, !mine.contains(w), (try? fm.attributesOfItem(atPath: dir + "/" + w)) != nil {
            want = base + "-\(n)"; n += 1
        }
    }
    for old in mine where old != want { try? fm.removeItem(atPath: dir + "/" + old) }
    if let want, !mine.contains(want) { try? fm.createSymbolicLink(atPath: dir + "/" + want, withDestinationPath: id) }
}

/// The saved account list, or nil when there is none yet. One that doesn't read is moved aside to .bad, never overwritten.
func readStore(_ path: String) throws -> Store? {
    guard let d = FileManager.default.contents(atPath: path) else { return nil }
    do { return try JSONDecoder().decode(Store.self, from: d) } catch {
        try? FileManager.default.removeItem(atPath: path + ".bad")
        try? FileManager.default.moveItem(atPath: path, toPath: path + ".bad")
        throw error
    }
}

func readJSON(_ path: String) -> [String: Any]? {
    FileManager.default.contents(atPath: path).flatMap { try? JSONSerialization.jsonObject(with: $0) as? [String: Any] }
}

/// The account signed in to this profile's Claude app (the app records it after login), or nil before any login.
func deskAccount(_ p: Profile) -> String? {
    readJSON((p.desk ?? mainDesk) + "/config.json")?["lastKnownAccountUuid"] as? String
}

/// Who is signed in: the Claude app decides; name and plan come from Claude Code's copy of the same account.
func readIdentity(_ p: Profile) -> Identity {
    var id = Identity()
    id.account = deskAccount(p)
    id.loggedIn = id.account != nil
    if let acc = readJSON((p.cli ?? home) + "/.claude.json")?["oauthAccount"] as? [String: Any],
       id.account == nil || acc["accountUuid"] as? String == id.account {
        id.name = acc["displayName"] as? String
        id.email = acc["emailAddress"] as? String
        // Claude shows the Max 20x tier as "Ultra"
        let tier = (acc["organizationRateLimitTier"] as? String) ?? (acc["userRateLimitTier"] as? String) ?? ""
        id.plan = tier.hasSuffix("max_20x") ? "Ultra" : planName(acc["organizationType"] as? String)
        id.account = id.account ?? acc["accountUuid"] as? String
    }
    if id.name == nil, id.loggedIn, let a = appIdentity(desk: p.desk ?? mainDesk) {
        id.name = a.name
        id.plan = a.plan
    }
    id.name = id.name ?? p.name
    id.plan = id.plan ?? p.plan
    return id
}

// MARK: - Name and plan the Claude app saved (IndexedDB, Chromium leveldb + snappy + V8 serialization)

func varint(_ b: [UInt8], _ i: inout Int) -> Int? {
    var r = 0, s = 0
    while i < b.count, s < 63 {
        let c = b[i]; i += 1
        r |= Int(c & 0x7f) << s; s += 7
        if c < 0x80 { return r }
    }
    return nil
}

func le(_ b: [UInt8], _ i: Int, _ k: Int) -> Int { (0..<k).reduce(0) { $0 | Int(b[i + $1]) << (8 * $1) } }

/// Raw snappy block starting at `start`; nil if the bytes aren't a valid one.
func snappy(_ b: [UInt8], from start: Int) -> [UInt8]? {
    var i = start
    guard let n = varint(b, &i), n > 0, n < 64 << 20 else { return nil }
    var o: [UInt8] = []
    o.reserveCapacity(n)
    while o.count < n {
        guard i < b.count else { return nil }
        let c = Int(b[i]); i += 1
        if c & 3 == 0 {
            var l = c >> 2
            if l >= 60 { let k = l - 59; guard i + k <= b.count else { return nil }; l = le(b, i, k); i += k }
            l += 1
            guard i + l <= b.count else { return nil }
            o += b[i..<i + l]; i += l
        } else {
            let l: Int, off: Int
            switch c & 3 {
            case 1: guard i < b.count else { return nil }; l = ((c >> 2) & 7) + 4; off = (c >> 5) << 8 | Int(b[i]); i += 1
            case 2: guard i + 2 <= b.count else { return nil }; l = (c >> 2) + 1; off = le(b, i, 2); i += 2
            default: guard i + 4 <= b.count else { return nil }; l = (c >> 2) + 1; off = le(b, i, 4); i += 4
            }
            guard off > 0, off <= o.count else { return nil }
            for _ in 0..<l { o.append(o[o.count - off]) }
        }
    }
    return o.count == n ? o : nil
}

/// The records of a leveldb .log, with its 32 KB block framing removed.
func leveldbLog(_ b: [UInt8]) -> [UInt8] {
    var out: [UInt8] = [], i = 0
    while i + 7 <= b.count {
        let end = (i / 32768 + 1) * 32768
        if end - i < 7 { i = end; continue }
        let n = le(b, i + 4, 2)
        if n == 0 && b[i + 6] == 0 { i = end; continue }
        guard i + 7 + n <= b.count else { break }
        out += b[i + 7..<i + 7 + n]; i += 7 + n
    }
    return out
}

func find(_ h: [UInt8], _ n: [UInt8], from: Int = 0) -> Int? {
    guard let f = n.first, h.count >= n.count else { return nil }
    var i = from
    while i <= h.count - n.count {
        if h[i] == f && h[i..<i + n.count].elementsEqual(n) { return i }
        i += 1
    }
    return nil
}

/// A V8-serialized string at `i` (one-byte or two-byte); nil for null or anything else.
func v8String(_ d: [UInt8], at i: Int) -> String? {
    guard i < d.count, d[i] == 0x22 || d[i] == 0x63 else { return nil }
    var j = i + 1
    guard let n = varint(d, &j), j + n <= d.count else { return nil }
    return String(bytes: d[j..<j + n], encoding: d[i] == 0x22 ? .isoLatin1 : .utf16LittleEndian)
}

func v8Key(_ k: String) -> [UInt8] { [0x22, UInt8(k.utf8.count)] + Array(k.utf8) }

/// Plan from the account record: rate tiers and capabilities of its organizations (the best one wins).
func appPlan(_ d: [UInt8]) -> String? {
    var tiers: [String] = [], caps: [String] = []
    let tk = v8Key("rate_limit_tier"), ck = v8Key("capabilities")
    var i = 0
    while let k = find(d, tk, from: i) { i = k + tk.count; if let t = v8String(d, at: i) { tiers.append(t) } }
    i = 0
    while let k = find(d, ck, from: i) {
        i = k + ck.count
        guard i < d.count, d[i] == 0x41 else { continue }  // dense array
        var j = i + 1
        guard let n = varint(d, &j) else { continue }
        for _ in 0..<min(n, 64) {
            guard let c = v8String(d, at: j) else { break }
            caps.append(c)
            var q = j + 1; _ = varint(d, &q); j = q + (d[j] == 0x63 ? c.utf16.count * 2 : c.utf8.count)
        }
    }
    // Claude shows the Max 20x tier as "Ultra"
    if tiers.contains(where: { $0.hasSuffix("max_20x") }) { return "Ultra" }
    if tiers.contains(where: { $0.contains("max") }) || caps.contains("claude_max") { return "Max" }
    if tiers.contains(where: { $0.contains("pro") }) || caps.contains("claude_pro") { return "Pro" }
    return tiers.isEmpty ? nil : "Free"
}

/// Name and plan of the account the Claude app in `desk` signed in to, from the app's own saved account record.
/// shortcut: reads only the leveldb .log (fresh writes); after compaction the record is in .ldb tables, so callers keep the last result.
func appIdentity(desk: String) -> (name: String, plan: String?)? {
    let dir = desk + "/IndexedDB/https_claude.ai_0.indexeddb.leveldb"
    let logs = ((try? FileManager.default.contentsOfDirectory(atPath: dir)) ?? []).filter { $0.hasSuffix(".log") }.sorted()
    let fk = v8Key("full_name"), dk = v8Key("display_name")
    var found: (name: String, plan: String?)?
    for f in logs {
        guard let data = FileManager.default.contents(atPath: dir + "/" + f) else { continue }
        let b = leveldbLog([UInt8](data))
        var i = 0
        while let m = find(b, [0xFF, 0x11, 0x02], from: i) {  // Blink's "snappy-compressed value" envelope
            i = m + 3
            guard let d = snappy(b, from: i), let k = find(d, fk),
                  let full = v8String(d, at: k + fk.count), !full.isEmpty else { continue }
            var name = full.split(separator: " ").first.map(String.init) ?? full
            if let x = find(d, dk, from: k), let disp = v8String(d, at: x + dk.count), !disp.isEmpty { name = disp }
            found = (name, appPlan(d))  // later records are newer
        }
    }
    return found
}

struct Instance { let app: NSRunningApplication; let desk: String? }

/// Where an added account keeps its labelled copy of Claude, next to its data; .noindex keeps it out of Spotlight.
func dockDir(_ p: Profile) -> String? {
    p.desk.map { ($0 as NSString).deletingLastPathComponent + "/dock.noindex" }
}

/// The Claude app itself, never one of the labelled copies (they share its bundle id).
func claudeApp() -> URL? {
    NSWorkspace.shared.urlsForApplications(withBundleIdentifier: claudeBundle).first { !$0.path.contains("/dock.noindex/") }
}

func runningInstances() -> [Instance] {
    NSRunningApplication.runningApplications(withBundleIdentifier: claudeBundle)
        .filter { !$0.isTerminated }
        .map { app in
            let cmd = run("/bin/ps", ["-o", "command=", "-p", "\(app.processIdentifier)"]).out
            // a Claude opened before the folders got their new names still counts as its account's
            return Instance(app: app, desk: userDataDir(from: cmd.trimmingCharacters(in: .whitespacesAndNewlines)).map(migratedPath))
        }
}

// Closing Claude's window with the red button only hides it: the app keeps running. Public APIs can't tell a hidden
// window from a minimized one, so ask SkyLight (private, the window server's own library).
private let sky = dlopen("/System/Library/PrivateFrameworks/SkyLight.framework/SkyLight", RTLD_LAZY)
private let skyConn = dlsym(sky, "SLSMainConnectionID").map { unsafeBitCast($0, to: (@convention(c) () -> Int32).self) }
private let skyOrderedIn = dlsym(sky, "SLSWindowIsOrderedIn")
    .map { unsafeBitCast($0, to: (@convention(c) (Int32, UInt32, UnsafeMutablePointer<UInt8>) -> Int32).self) }
private let skyTags = dlsym(sky, "SLSGetWindowTags")
    .map { unsafeBitCast($0, to: (@convention(c) (Int32, UInt32, UnsafeMutablePointer<UInt64>, Int32) -> Int32).self) }
private let minimizedTag: UInt64 = 1 << 60  // set on minimized windows, not on hidden ones (seen on macOS 27)

/// Whether this Claude shows a window: on screen, minimized to the Dock, or hidden with Cmd-H.
/// shortcut: a window on another Space or in fullscreen wasn't tested; without SkyLight every running Claude counts as open.
func hasWindow(_ app: NSRunningApplication) -> Bool {
    guard !app.isHidden, let skyConn, let skyOrderedIn, let skyTags else { return true }
    let c = skyConn(), pid = app.processIdentifier
    let list = CGWindowListCopyWindowInfo([.optionAll], kCGNullWindowID) as? [[String: Any]] ?? []
    return list.contains { w in
        guard w[kCGWindowOwnerPID as String] as? pid_t == pid, w[kCGWindowLayer as String] as? Int == 0,
              let n = w[kCGWindowNumber as String] as? UInt32 else { return false }
        var on: UInt8 = 0, tags: UInt64 = 0
        return (skyOrderedIn(c, n, &on) == 0 && on != 0) || (skyTags(c, n, &tags, 64) == 0 && tags & minimizedTag != 0)
    }
}

/// Brings back the window of a Claude running with its window closed, the way clicking its Dock icon does.
func reopen(_ app: NSRunningApplication) {
    let ev = NSAppleEventDescriptor(eventClass: AEEventClass(kCoreEventClass), eventID: AEEventID(kAEReopenApplication),
                                    targetDescriptor: NSAppleEventDescriptor(processIdentifier: app.processIdentifier),
                                    returnID: AEReturnID(kAutoGenerateReturnID), transactionID: AETransactionID(kAnyTransactionID))
    _ = try? ev.sendEvent(options: [.noReply], timeout: 3)
    app.activate()
}

/// A photo the user picked wins; otherwise the one the Claude app downloaded for this account.
func photo(_ p: Profile) -> NSImage? {
    NSImage(contentsOfFile: photoDir + "/" + p.id) ?? NSImage(contentsOfFile: photoDir + "/" + p.id + "-claude")
}

/// The Claude app caches the account photo from claude.ai/api/account_avatar/<account>/…webp; pull its bytes out of the cache.
/// Only files changed after `since` are opened: the cache can hold 100k+ files, and reading dates is ~35x faster than opening them.
func cachedAvatar(desk: String, account: String, since: Date) -> Data? {
    let dir = desk + "/Cache/Cache_Data"
    let key = Data("claude.ai/api/account_avatar/\(account)/".utf8), riff = Data("RIFF".utf8)
    // plain names and lstat: URLs with prefetched dates would keep 100k+ objects (~150 MB) alive during the search
    guard let names = try? FileManager.default.contentsOfDirectory(atPath: dir) else { return nil }
    var best: (date: Date, data: Data)?
    for n in names where n.hasSuffix("_0") {
        let path = dir + "/" + n
        var st = stat()
        guard lstat(path, &st) == 0 else { continue }
        let date = Date(timeIntervalSince1970: TimeInterval(st.st_mtimespec.tv_sec) + TimeInterval(st.st_mtimespec.tv_nsec) / 1e9)
        guard date > since, let fh = FileHandle(forReadingAtPath: path) else { continue }
        let head = (try? fh.read(upToCount: 512)) ?? Data()
        try? fh.close()
        guard head.range(of: key) != nil, let all = FileManager.default.contents(atPath: path),
              let r = all.range(of: riff), r.lowerBound + 8 <= all.count else { continue }
        let size = all[(r.lowerBound + 4)..<(r.lowerBound + 8)].enumerated().reduce(0) { $0 | Int($1.element) << (8 * $1.offset) }
        let end = r.lowerBound + 8 + size
        guard end <= all.count else { continue }
        let img = Data(all[r.lowerBound..<end])
        guard NSImage(data: img) != nil else { continue }
        if best == nil || date > best!.date { best = (date, img) }
    }
    return best?.data
}

// MARK: - Model

@MainActor
final class Model: ObservableObject {
    @Published var store = Store(profiles: [])
    @Published var info: [String: Identity] = [:]
    @Published var activeId: String?  // the account the claude command in Terminal opens
    @Published var asks = false       // or the claude command asks which account each time
    @Published var busy: String?
    @Published var message: String?
    @Published var limits: [String: AccountLimits] = [:]
    private var limitsRead = Date.distantPast
    @Published var openIds: Set<String> = []  // accounts whose Claude app is running; several can run side by side
    @Published var windowIds: Set<String> = []  // of those, the ones showing a window: the check in the list
    private var instances: [(id: String, app: NSRunningApplication)] = []
    @Published var pendingId: String?   // an added account whose Claude app is waiting for the login
    @Published var photoVersion = 0 { didSet { photoCache = [:] } }
    var claude: String?
    private var pendingSince = Date()
    private var watchUntil = Date.distantPast  // just after a login: re-read name, plan and photo every 2 s

    init() {
        do { try migrateLegacyNames(home: home) } catch { message = "Couldn't move the accounts to their new folders: \(error.localizedDescription)" }
        load()
        ensureTerminal(update: store.profiles.count < 2)
        refreshRunning()
        // the Claude app gives no signal on login, so look at the waiting account every 2 s
        Timer.scheduledTimer(withTimeInterval: 2, repeats: true) { [weak self] _ in
            Task { @MainActor in
                guard let self else { return }
                self.checkPending()
                self.refreshWindows()  // closing a window sends no notification
                if Date() < self.watchUntil { self.refreshInfo() }
            }
        }
        // an account added earlier whose login never finished; one that ever showed a name did sign in, so it stays
        // even if Claude's own file stops saying so (a sign-out, a new Claude version)
        for p in store.profiles where p.cli != nil && p.name == nil && deskAccount(p) == nil
            && !runningInstances().contains(where: { $0.desk == p.desk }) {
            Task { await erase(p, logout: false) }
        }
        let nc = NSWorkspace.shared.notificationCenter
        for n in [NSWorkspace.didLaunchApplicationNotification, NSWorkspace.didTerminateApplicationNotification] {
            nc.addObserver(forName: n, object: nil, queue: .main) { [weak self] note in
                let app = note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication
                guard let app, app.bundleIdentifier == claudeBundle else { return }
                let launched = n == NSWorkspace.didLaunchApplicationNotification
                Task { @MainActor in
                    if launched { self?.reopenIfBare(app) } else { self?.refreshCopies() }
                    self?.refreshRunning()
                }
            }
        }
        Task.detached { let c = findClaude(); await MainActor.run { self.claude = c; self.refreshInfo() } }
    }

    var active: Profile? { store.profiles.first { $0.id == activeId } }
    func title(_ p: Profile) -> String { info[p.id]?.name ?? p.name ?? "Claude account" }

    /// Reads the list from claude-switcher, which owns it: a terminal may have changed it since.
    func load() {
        switch switcher(["profiles", "list"]) {
        case .success(let st): apply(st)
        case .failure(let e):
            // a list that doesn't read is moved aside (as profiles.json.bad) and the list starts over
            if (try? readStore(cfgDir + "/profiles.json")) == nil, case .success(let st) = switcher(["profiles", "list"]) {
                message = "The account list couldn't be read, so it starts over. The old one is kept as profiles.json.bad in \(cfgDir)."
                apply(st)
            } else {
                message = "Couldn't read the account list: \(e.localizedDescription)"
            }
        }
    }

    /// One change to the list, made by claude-switcher under its lock; the app takes the whole list it answers,
    /// so it never writes back a copy that would undo a change made in a terminal.
    @discardableResult
    func change(_ args: [String]) -> Bool {
        switch switcher(["profiles"] + args) {
        case .success(let st):
            apply(st)
            return true
        case .failure(let e):
            message = "Couldn't save the account list: \(e.localizedDescription)"
            return false
        }
    }

    func apply(_ st: SwitcherState) {
        if store.profiles != st.profiles { store = Store(profiles: st.profiles) }
        activeId = store.profiles.first { ($0.cli ?? "") == st.default }?.id
        asks = !st.fixed
    }

    /// Under Terminal in the panel: the claude command asks which account each time, or opens this one.
    /// `claude --account` in Terminal changes the same setting.
    func setTerminal(ask: Bool, account p: Profile?) {
        if ask { change(["default", "--ask"]) } else if let p { change(["default", "--id", p.id]) }
        if p?.cli != nil { ensureTerminal() }
    }

    func refresh() { load(); refreshRunning(); refreshInfo(); refreshLimits() }

    /// Reads every account's limits when the panel opens, at most every 5 minutes: each read is one tiny request per
    /// account, spent from it.
    func refreshLimits() {
        guard Date().timeIntervalSince(limitsRead) > 300 else { return }
        limitsRead = Date()
        let claude = claude
        Task.detached {
            guard let l = readLimits(claude: claude) else {
                await MainActor.run { self.limitsRead = .distantPast }  // try again on the next open
                return
            }
            await MainActor.run { if self.limits != l { self.limits = l } }
        }
    }

    func refreshRunning() {
        let found = runningInstances().compactMap { i in store.profiles.first { $0.desk == i.desk }.map { (p: $0, app: i.app) } }
        let open = found.map(\.p)
        openIds = Set(open.map(\.id))
        instances = found.map { ($0.p.id, $0.app) }
        refreshWindows()
    }

    /// Only the check: the terminal and Close still follow the running Claude (its window may just be closed).
    func refreshWindows() {
        let ids = Set(instances.filter { !$0.app.isTerminated && hasWindow($0.app) }.map(\.id))
        if ids != windowIds { windowIds = ids }
    }

    private var lastPhotoScan: [String: Date] = [:]
    private var refreshing = false  // one refresh at a time: a first photo search can take 10 s+

    /// When this account's photo search is due, the date to search from (cache files older than the last search
    /// or than the saved photo are skipped); at most every 10 minutes per account, every 6 s until a photo is found.
    func photoSince(_ id: String) -> Date? {
        let saved = (try? FileManager.default.attributesOfItem(atPath: photoDir + "/" + id + "-claude"))?[.modificationDate] as? Date
        if let t = lastPhotoScan[id], Date().timeIntervalSince(t) < (saved == nil ? 6 : 600) { return nil }
        let since = max(lastPhotoScan[id] ?? .distantPast, saved ?? .distantPast)
        lastPhotoScan[id] = Date()
        return since
    }

    func refreshInfo() {
        guard !refreshing else { return }
        refreshing = true
        let profiles = store.profiles
        Task.detached {
            var ids: [Identity] = []
            for p in profiles {
                let i = readIdentity(p)
                ids.append(i)
                if p.cli != nil { syncNameLink(id: p.id, name: i.name) }
                await MainActor.run {
                    self.info[p.id] = i
                    if let k = self.store.profiles.firstIndex(where: { $0.id == p.id }), let name = i.name,
                       self.store.profiles[k].name != name || self.store.profiles[k].plan != i.plan {
                        self.change(["set", "--id", p.id, "--name", name, "--plan", i.plan ?? ""])
                    }
                }
            }
            // names first: a first photo search opens the whole Claude cache
            for (p, i) in zip(profiles, ids) {
                if let account = i.account, let since = await self.photoSince(p.id),
                   let img = cachedAvatar(desk: p.desk ?? mainDesk, account: account, since: since) {
                    try? FileManager.default.createDirectory(atPath: photoDir, withIntermediateDirectories: true)
                    FileManager.default.createFile(atPath: photoDir + "/" + p.id + "-claude", contents: img)
                    await MainActor.run { self.photoVersion += 1 }
                }
            }
            await MainActor.run { self.refreshing = false }
        }
    }

    private var photoCache: [String: NSImage?] = [:]

    /// The account photo, read from disk once per change instead of on every redraw.
    func picture(_ p: Profile) -> NSImage? {
        if let c = photoCache[p.id] { return c }
        let img = photo(p)
        photoCache[p.id] = img
        return img
    }

    // MARK: closing and opening Claude

    /// Asks every Claude instance in `list` to quit (Claude's own dialog may cancel) and waits up to 20 s.
    func quit(_ list: [Instance]) async -> Bool {
        for i in list { i.app.terminate() }
        for _ in 0..<80 {
            if list.allSatisfy({ $0.app.isTerminated }) { return true }
            try? await Task.sleep(nanoseconds: 250_000_000)
        }
        return false
    }

    /// Opens this account's Claude next to the ones already open, or brings it to the front if it is open;
    /// the terminal keeps its own account (Terminal in the panel). Nothing else closes: an account's Claude closes only when asked to.
    func use(_ p: Profile) {
        guard busy == nil, pendingId == nil else { return }
        message = nil
        if let mine = runningInstances().first(where: { $0.desk == p.desk }) {
            if hasWindow(mine.app) { mine.app.activate() } else { reopen(mine.app) }
            return
        }
        busy = p.id
        Task {
            defer { busy = nil; refresh() }
            do {
                try await launch(p)
            } catch { message = "Couldn't open Claude: \(error.localizedDescription)" }
        }
    }

    /// Working with one account: closes the other accounts' Claude, then opens this one (or brings it forward).
    func useOnly(_ p: Profile) {
        guard busy == nil, pendingId == nil else { return }
        message = nil
        busy = p.id
        let others = runningInstances().filter { $0.desk != p.desk }
        Task {
            let closed = await quit(others)
            busy = nil
            if closed { use(p) } else {
                message = "Another account's Claude didn't quit (it may have been canceled in Claude itself)."
                refresh()
            }
        }
    }

    /// Quits this account's Claude the way its own Quit does (Claude may ask first).
    func close(_ p: Profile) {
        guard busy == nil, pendingId == nil else { return }
        let mine = runningInstances().filter { $0.desk == p.desk }
        guard !mine.isEmpty else { return }
        message = nil
        busy = p.id
        Task {
            defer { busy = nil; refresh() }
            if !(await quit(mine)) { message = "This account's Claude didn't quit (it may have been canceled in Claude itself)." }
        }
    }

    /// Makes the shell's claude, and VS Code's Claude Code chat, go through claude-switcher (its install adds one marked block, once).
    /// update: only rewrites a block that is there already, never adds one.
    func ensureTerminal(update: Bool = false) {
        // --copy: the shells and VS Code call a copy in ~/.local/bin, so they keep working if the app goes
        let args = ["install", "--quiet", "--copy"] + (update ? ["--update"] : [])
        Task.detached { _ = run(switcherBin, args) }
    }

    func launch(_ p: Profile, labelled: Bool = true) async throws {
        guard var url = claudeApp() else {
            throw NSError(domain: "claude-switcher", code: 1, userInfo: [NSLocalizedDescriptionKey: "the Claude app isn't installed"])
        }
        let cfg = NSWorkspace.OpenConfiguration()
        cfg.activates = true
        // always a new instance: with another account's Claude open, opening the main one would only bring that one forward
        cfg.createsNewApplicationInstance = true
        if let desk = p.desk, let cli = p.cli {
            try FileManager.default.createDirectory(atPath: desk, withIntermediateDirectories: true)
            cfg.arguments = ["--user-data-dir=\(desk)"]
            // keeps the Code tab of this Claude on the same account as the terminal
            cfg.environment = ["CLAUDE_CONFIG_DIR": cli]
            if labelled, let copy = labelledCopy(of: url, for: p) { url = copy }
        }
        _ = try await NSWorkspace.shared.openApplication(at: url, configuration: cfg)
    }

    /// An added account's Claude opens from its own copy of Claude.app, named after the account, so the Dock and
    /// Cmd-Tab tell the open accounts apart. It keeps Claude's own icon, which follows the light or dark look even
    /// while it runs; an icon of our own would stay in the look it was drawn in until that Claude quits.
    /// The copy is an APFS clone: it takes no disk space, and nothing inside the bundle changes, so Claude's
    /// signature and its saved logins still hold. nil = no copy (not APFS): open Claude itself.
    func labelledCopy(of claude: URL, for p: Profile) -> URL? {
        guard let dir = dockDir(p) else { return nil }
        let fm = FileManager.default
        let name = "Claude – " + title(p).replacingOccurrences(of: "/", with: "-").replacingOccurrences(of: ":", with: "-")
        let copy = dir + "/" + name + ".app"
        let version = { (app: String) in NSDictionary(contentsOfFile: app + "/Contents/Info.plist")?["CFBundleVersion"] as? String }
        // macOS doesn't let us change an app that has run, so a renamed account, an updated Claude or a copy from an
        // older version with an icon of its own (the "Icon\r" file) means cloning again
        let fresh = fm.fileExists(atPath: copy) && !fm.fileExists(atPath: copy + "/Icon\r") && version(copy) == version(claude.path)
        if !fresh {
            try? fm.removeItem(atPath: dir)  // old copies of this account go with the folder
            try? fm.createDirectory(atPath: dir, withIntermediateDirectories: true)
            guard clonefile(claude.path, copy, 0) == 0 else { return nil }
        }
        return URL(fileURLWithPath: copy)
    }

    /// Brings the labelled copies of accounts whose Claude is closed up to date (a running one can't change).
    func refreshCopies() {
        guard let claude = claudeApp() else { return }
        let open = Set(runningInstances().compactMap(\.desk))
        for p in store.profiles where p.desk.map({ !open.contains($0) }) == true
            && dockDir(p).map({ FileManager.default.fileExists(atPath: $0) }) == true {
            _ = labelledCopy(of: claude, for: p)
        }
    }

    /// A labelled copy opened from the Dock (a tile kept there) starts without its account's folder and would show
    /// the main account: quit it and open the account it belongs to.
    func reopenIfBare(_ app: NSRunningApplication) {
        guard let dir = app.bundleURL.map({ migratedPath($0.deletingLastPathComponent().standardizedFileURL.path) }),
              let p = store.profiles.first(where: { dockDir($0).map { URL(fileURLWithPath: $0).standardizedFileURL.path } == dir })
        else { return }
        let cmd = run("/bin/ps", ["-o", "command=", "-p", "\(app.processIdentifier)"]).out
        guard userDataDir(from: cmd.trimmingCharacters(in: .whitespacesAndNewlines)).map(migratedPath) != p.desk else { return }
        Task {
            guard await quit([Instance(app: app, desk: nil)]) else { return }
            // let the Dock drop the quit one first, or the account's Claude gets a second tile beside the kept one
            try? await Task.sleep(nanoseconds: 1_000_000_000)
            use(p)
        }
    }

    // MARK: adding: the login happens in the Claude app itself

    /// Opens an empty Claude on its login screen, next to the ones already open; the account shows up once that login
    /// is done. The browser's sign-in hands back to the newest Claude, and a Claude that didn't start a sign-in ignores it.
    func addAccount() {
        guard pendingId == nil, busy == nil else { return }
        var n = 2
        while store.profiles.contains(where: { $0.id == "account-\(n)" }) { n += 1 }
        let id = "account-\(n)"
        let p = Profile(id: id, color: palette[(n - 1) % palette.count],
                        cli: accountsDir + "/\(id)/code", desk: accountsDir + "/\(id)/app")
        guard change(["add", "--id", id, "--color", p.color, "--cli", p.cli!, "--desk", p.desk!]) else { return }
        ensureTerminal()
        message = nil
        busy = p.id
        Task {
            defer { busy = nil }
            do {
                // Claude itself, not a labelled copy: the login's claude:// link goes to Claude's own bundle
                try await launch(p, labelled: false)
                pendingId = p.id
                pendingSince = Date()
            } catch {
                message = "Couldn't open Claude: \(error.localizedDescription)"
                await erase(p, logout: false)
            }
        }
    }

    /// Watches the account being added: done once its Claude app records a login, dropped if that Claude closes first.
    func checkPending() {
        guard let id = pendingId, let p = store.profiles.first(where: { $0.id == id }) else { return }
        if let acc = deskAccount(p) {
            pendingId = nil
            if let dup = store.profiles.first(where: { $0.id != p.id && (info[$0.id]?.account ?? deskAccount($0)) == acc }) {
                message = "That account was already on the list."
                Task {
                    _ = await quit(runningInstances().filter { $0.desk == p.desk })
                    await erase(p, logout: false)
                    use(dup)
                }
            } else {
                lastPhotoScan[p.id] = nil
                watchUntil = Date().addingTimeInterval(120)
                refreshInfo()
            }
        } else if Date().timeIntervalSince(pendingSince) > 15, !runningInstances().contains(where: { $0.desk == p.desk }) {
            pendingId = nil
            Task { await erase(p, logout: false) }
        }
    }

    func cancelAdd() {
        guard let id = pendingId, let p = store.profiles.first(where: { $0.id == id }) else { return }
        pendingId = nil
        Task {
            _ = await quit(runningInstances().filter { $0.desk == p.desk })
            await erase(p, logout: false)
        }
    }

    // MARK: deleting

    func delete(_ p: Profile) {
        guard p.cli != nil, busy == nil, pendingId == nil else { return }
        busy = p.id
        message = nil
        Task {
            defer { busy = nil; refresh() }
            let mine = runningInstances().filter { $0.desk == p.desk }
            guard await quit(mine) else {
                message = "This account's Claude didn't quit. Nothing was deleted."
                return
            }
            await erase(p, logout: true)
        }
    }

    /// Signs the account out of Claude Code (clears its saved login), moves its folders to the Trash and drops it from the list.
    func erase(_ p: Profile, logout: Bool) async {
        guard p.cli != nil else { return }
        if logout, let claude {
            await Task.detached { _ = run(claude, ["auth", "logout"], env: cliEnv(p)) }.value
        }
        let fm = FileManager.default
        syncNameLink(id: p.id, name: nil)
        if let dir = dockDir(p) { try? fm.removeItem(atPath: dir) }  // the labelled copy of Claude, made again when needed
        for path in [p.desk, p.cli, photoDir + "/" + p.id, photoDir + "/" + p.id + "-claude"].compactMap({ $0 }) where fm.fileExists(atPath: path) {
            try? fm.trashItem(at: URL(fileURLWithPath: path), resultingItemURL: nil)
        }
        let parent = accountsDir + "/" + p.id
        if (try? fm.contentsOfDirectory(atPath: parent))?.isEmpty == true { try? fm.removeItem(atPath: parent) }
        info[p.id] = nil
        change(["remove", "--id", p.id])  // also the default and the folders that used it
    }

    /// Shows the folder that holds this account's settings.json, CLAUDE.md, skills… in Finder.
    func openFolder(_ p: Profile) {
        let dir = p.cli ?? home + "/.claude"
        try? FileManager.default.createDirectory(atPath: dir, withIntermediateDirectories: true)
        NSWorkspace.shared.open(URL(fileURLWithPath: dir))
    }

    func choosePhoto(_ p: Profile) {
        let panel = NSOpenPanel()
        panel.allowedContentTypes = [.image]
        NSApp.activate(ignoringOtherApps: true)
        guard panel.runModal() == .OK, let url = panel.url, NSImage(contentsOf: url) != nil else { return }
        try? FileManager.default.createDirectory(atPath: photoDir, withIntermediateDirectories: true)
        let dest = URL(fileURLWithPath: photoDir + "/" + p.id)
        try? FileManager.default.removeItem(at: dest)
        try? FileManager.default.copyItem(at: url, to: dest)
        photoVersion += 1
    }
}

// MARK: - Look (Claude's sidebar, light or dark like the system)

extension Color {
    init(hex: String) {
        let v = UInt64(hex.dropFirst(), radix: 16) ?? 0x888888
        self.init(red: Double((v >> 16) & 255) / 255, green: Double((v >> 8) & 255) / 255, blue: Double(v & 255) / 255)
    }
    /// One color for the light look and one for the dark; the panel follows the system's.
    init(light: String, dark: String) {
        self.init(nsColor: NSColor(name: nil) { a in
            NSColor(Color(hex: a.bestMatch(from: [.aqua, .darkAqua]) == .darkAqua ? dark : light))
        })
    }
    static let bg = Color(light: "#F5F4ED", dark: "#1F1E1D"), hover = Color(light: "#E8E6DC", dark: "#2C2B28")
    static let ink = Color(light: "#1F1E1D", dark: "#ECEAE4"), mute = Color(light: "#73726C", dark: "#9B978E")
    static let line = Color(light: "#DEDCD1", dark: "#34322F"), accent = Color(light: "#C96442", dark: "#D97757")
    static let danger = Color(light: "#C4463A", dark: "#E5675A")
}

/// The app's symbol (made by icon/icon.swift), as a template so macOS tints it to match the menu bar.
let menuSymbol: NSImage = {
    let img = Bundle.main.image(forResource: "MenuBarIcon") ?? NSImage(size: NSSize(width: 18, height: 18))
    img.size = NSSize(width: 18, height: 18)
    img.isTemplate = true
    return img
}()

/// The app icon for the panel header, copied to a plain bitmap: drawn directly, the system's icon image dims the
/// whole SwiftUI panel. The system hands out the icon in its current light or dark look, so one copy per look.
@MainActor private var appIcons: [Bool: NSImage] = [:]
@MainActor func appIcon(dark: Bool) -> NSImage {
    if let i = appIcons[dark] { return i }
    let src = NSWorkspace.shared.icon(forFile: Bundle.main.bundlePath)
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: 64, pixelsHigh: 64, bitsPerSample: 8, samplesPerPixel: 4,
                               hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    src.draw(in: NSRect(x: 0, y: 0, width: 64, height: 64))
    NSGraphicsContext.restoreGraphicsState()
    let img = NSImage(size: NSSize(width: 32, height: 32))
    img.addRepresentation(rep)
    appIcons[dark] = img
    return img
}

func menuBadge(letter: String, hex: String, photo: NSImage?) -> NSImage {
    let s: CGFloat = 18
    let img = NSImage(size: NSSize(width: s, height: s), flipped: false) { r in
        let circle = NSBezierPath(ovalIn: r.insetBy(dx: 0.5, dy: 0.5))
        if let photo {
            circle.addClip()
            photo.draw(in: r, from: .zero, operation: .sourceOver, fraction: 1)
            return true
        }
        let v = UInt64(hex.dropFirst(), radix: 16) ?? 0x888888
        NSColor(red: CGFloat((v >> 16) & 255) / 255, green: CGFloat((v >> 8) & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1).setFill()
        circle.fill()
        let str = NSAttributedString(string: letter, attributes: [.font: NSFont.systemFont(ofSize: 10, weight: .bold), .foregroundColor: NSColor.white])
        let z = str.size()
        str.draw(at: NSPoint(x: (s - z.width) / 2, y: (s - z.height) / 2))
        return true
    }
    img.isTemplate = false
    return img
}

struct Avatar: View {
    let letter: String, color: String, photo: NSImage?, size: CGFloat
    var body: some View {
        Group {
            if let photo {
                Image(nsImage: photo).resizable().scaledToFill()
            } else {
                Color(hex: color).overlay(Text(letter).font(.system(size: size * 0.45, weight: .semibold)).foregroundColor(.white))
            }
        }
        .frame(width: size, height: size).clipShape(Circle())
    }
}

struct Hover<Content: View>: View {
    @ViewBuilder var content: (Bool) -> Content
    @State private var over = false
    var body: some View {
        content(over)
            .padding(.horizontal, 10).padding(.vertical, 7)
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(RoundedRectangle(cornerRadius: 8).fill(over ? Color.hover : .clear))
            .contentShape(Rectangle())
            .onHover { over = $0 }
    }
}

struct Panel: View {
    @ObservedObject var m: Model
    @Environment(\.colorScheme) private var scheme
    @State private var confirmDelete: String?

    var body: some View {
        VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 8) {
                Image(nsImage: appIcon(dark: scheme == .dark)).resizable().frame(width: 22, height: 22)
                Text("Claude Switcher").font(.system(size: 13, weight: .semibold)).foregroundColor(.ink)
            }
            .padding(.horizontal, 10).padding(.top, 4)
            Divider().overlay(Color.line).padding(.vertical, 6)
            ForEach(m.store.profiles.filter { $0.id != m.pendingId }) { p in row(p) }
            if m.pendingId != nil {
                VStack(alignment: .leading, spacing: 8) {
                    Text("Sign in in the Claude window that opened").foregroundColor(.ink)
                    Text("The account shows up here as soon as you're signed in.")
                        .font(.system(size: 11)).foregroundColor(.mute).fixedSize(horizontal: false, vertical: true)
                    HStack { ProgressView().controlSize(.small); Spacer(); Button("Cancel") { m.cancelAdd() } }
                }
                .padding(10).background(RoundedRectangle(cornerRadius: 8).fill(Color.hover))
            } else {
                Hover { _ in
                    HStack(spacing: 10) {
                        Image(systemName: "plus").frame(width: 30).foregroundColor(.mute)
                        Text("Add account").foregroundColor(.ink)
                    }
                }
                .onTapGesture { m.addAccount() }
                .rowButton("Add account") { m.addAccount() }
            }
            if let msg = m.message { note(msg) }
            Divider().overlay(Color.line).padding(.vertical, 6)
            let ready = m.store.profiles.filter { $0.cli == nil || $0.name != nil }
            if ready.count > 1 { terminalRow(ready) }  // with one account there is nothing to choose
            Hover { _ in Text("Quit").foregroundColor(.mute).padding(.leading, 40) }
                .onTapGesture { NSApp.terminate(nil) }
                .rowButton("Quit Claude Switcher") { NSApp.terminate(nil) }
        }
        .font(.system(size: 13.5))
        .padding(8)
        .frame(width: 300)
        .background(Color.bg)
        .onAppear { confirmDelete = nil; m.refresh() }
    }

    @ViewBuilder
    func row(_ p: Profile) -> some View {
        // checked: every account whose Claude shows a window (the Terminal row shows the claude command's account)
        let i = m.info[p.id], on = m.windowIds.contains(p.id)
        if confirmDelete == p.id {
            VStack(alignment: .leading, spacing: 8) {
                Text("Delete \(m.title(p)) from this Mac?").foregroundColor(.ink)
                Text("This account's Claude quits, it gets signed out, and its folders go to the Trash.")
                    .font(.system(size: 11)).foregroundColor(.mute).fixedSize(horizontal: false, vertical: true)
                HStack {
                    Spacer()
                    Button("Cancel") { confirmDelete = nil }
                    Button("Delete") { confirmDelete = nil; m.delete(p) }.tint(.danger).buttonStyle(.borderedProminent)
                }
            }
            .padding(10).background(RoundedRectangle(cornerRadius: 8).fill(Color.hover))
        } else {
            Hover { over in
                HStack(spacing: 10) {
                    Avatar(letter: String(m.title(p).prefix(1)).uppercased(), color: initialColor, photo: m.picture(p), size: 30)
                        .id(m.photoVersion)
                    VStack(alignment: .leading, spacing: 1) {
                        HStack(spacing: 0) {
                            Text(m.title(p)).foregroundColor(.ink).lineLimit(1)
                            if let plan = i?.plan { Text(" · " + plan).foregroundColor(.mute).lineLimit(1) }
                        }
                        if let l = m.limits[p.id], let t = limitsText(l) {
                            Text(t.text).font(.system(size: 11)).foregroundColor(t.high ? .accent : .mute).lineLimit(1)
                                .help(limitsHelp(l))
                        }
                    }
                    Spacer(minLength: 4)
                    let open = m.openIds.contains(p.id)
                    if m.busy == p.id {
                        ProgressView().controlSize(.small)
                    } else if over && open {
                        Button { m.close(p) } label: {
                            Image(systemName: "xmark").font(.system(size: 9, weight: .bold)).foregroundColor(.ink)
                                .frame(width: 18, height: 18).background(Circle().fill(Color.line))
                        }
                        .buttonStyle(.plain).help("Close this account's Claude")
                    } else if on {
                        Image(systemName: "checkmark").font(.system(size: 12, weight: .semibold)).foregroundColor(.accent)
                            .help("This account's Claude is open")
                    }
                }
            }
            // ⌥-click: work with only this account
            .onTapGesture { NSEvent.modifierFlags.contains(.option) ? m.useOnly(p) : m.use(p) }
            .rowButton([m.title(p), i?.plan, m.limits[p.id].flatMap(limitsText)?.text, m.openIds.contains(p.id) ? "open" : nil,
                        p.id == m.activeId ? "used by the claude command in Terminal" : nil].compactMap { $0 }.joined(separator: ", ")) { m.use(p) }
            .accessibilityActions {
                if m.openIds.contains(where: { $0 != p.id }) { Button("Use only this account") { m.useOnly(p) } }
                if m.openIds.contains(p.id) { Button("Close") { m.close(p) } }
                Button("Choose photo…") { m.choosePhoto(p) }
                Button("Open Claude Code folder") { m.openFolder(p) }
                if p.cli != nil { Button("Delete account…") { confirmDelete = p.id } }
            }
            .contextMenu {
                if m.openIds.contains(where: { $0 != p.id }) { Button("Use only this account") { m.useOnly(p) } }
                if m.openIds.contains(p.id) { Button("Close") { m.close(p) } }
                Divider()
                Button("Choose photo…") { m.choosePhoto(p) }
                Button("Open Claude Code folder") { m.openFolder(p) }
                if p.cli != nil { Button("Delete account…", role: .destructive) { confirmDelete = p.id } }
            }
        }
    }

    /// Which account the claude command in Terminal opens; the row says what happens now, the menu changes it.
    func terminalRow(_ accounts: [Profile]) -> some View {
        let fixed = m.asks ? nil : accounts.first { $0.id == m.activeId }
        let effect = fixed.map { "opens \(m.title($0))" } ?? "asks which account"
        let cmd = Text("claude").font(.system(size: 11, design: .monospaced))
        return Hover { _ in
            Menu {
                Picker("", selection: Binding(get: { fixed?.id ?? "ask" },
                                              set: { v in m.setTerminal(ask: v == "ask", account: accounts.first { $0.id == v }) })) {
                    Text("Ask each time").tag("ask")
                    Section("Always open") {
                        ForEach(accounts) { p in Text(m.title(p)).tag(p.id) }
                    }
                }
                .pickerStyle(.inline).labelsHidden()
                Divider()
                Text("In Terminal: claude --account")
            } label: {
                HStack(spacing: 10) {
                    Image(systemName: "terminal").frame(width: 30).foregroundColor(.mute)
                    VStack(alignment: .leading, spacing: 1) {
                        Text("Terminal").foregroundColor(.ink)
                        Text("\(cmd) \(effect)").font(.system(size: 11)).foregroundColor(.mute).lineLimit(1)
                    }
                    Spacer(minLength: 4)
                    Image(systemName: "chevron.up.chevron.down").font(.system(size: 10, weight: .semibold)).foregroundColor(.mute)
                }
                .contentShape(Rectangle())
            }
            .menuStyle(.button).buttonStyle(.plain).menuIndicator(.hidden)
        }
        .accessibilityLabel("Terminal: claude \(effect)")
    }

    func note(_ s: String) -> some View {
        Text(s).font(.system(size: 11)).foregroundColor(.accent)
            .fixedSize(horizontal: false, vertical: true).padding(.horizontal, 10).padding(.vertical, 4)
    }
}

extension View {
    /// A row that acts on a click, read by VoiceOver as one button.
    func rowButton(_ label: String, action: @escaping () -> Void) -> some View {
        accessibilityElement(children: .ignore).accessibilityLabel(label).accessibilityAddTraits(.isButton)
            .accessibilityAction(.default, action)
    }
}

/// Hosts the panel in a view that takes the first click. After a click brings an account's Claude to the front,
/// the panel stays open but inactive, and AppKit would spend the next click only on activating it again.
final class FirstClickHostingView<V: View>: NSHostingView<V> {
    override func acceptsFirstMouse(for event: NSEvent?) -> Bool { true }
}

struct FirstClick<V: View>: NSViewRepresentable {
    let content: V
    func makeNSView(context: Context) -> FirstClickHostingView<V> {
        let v = FirstClickHostingView(rootView: content)
        v.sizingOptions = [.intrinsicContentSize]
        return v
    }
    func updateNSView(_ v: FirstClickHostingView<V>, context: Context) { v.rootView = content }
    func sizeThatFits(_ proposal: ProposedViewSize, nsView v: FirstClickHostingView<V>, context: Context) -> CGSize? { v.fittingSize }
}

// MARK: - App

struct ClaudeSwitcherApp: App {
    @StateObject private var m = Model()
    var body: some Scene {
        MenuBarExtra {
            FirstClick(content: Panel(m: m))
        } label: {
            let p = m.active
            let letter = String((p.map { m.title($0) } ?? "?").prefix(1)).uppercased()
            HStack(spacing: 4) {
                Image(nsImage: menuSymbol)
                Image(nsImage: menuBadge(letter: letter, hex: initialColor, photo: p.flatMap(m.picture)))
                    .id(m.photoVersion)
            }
        }
        .menuBarExtraStyle(.window)
    }
}

func selfCheck() {
    precondition(snappy([5, 0x10] + Array("abcde".utf8), from: 0) == Array("abcde".utf8))
    precondition(snappy([9, 0x08] + Array("abc".utf8) + [0x09, 0x03], from: 0) == Array("abcabcabc".utf8))
    precondition(snappy([9, 0x08] + Array("abc".utf8) + [0x09, 0x09], from: 0) == nil)
    precondition(v8String([0x63, 4, 0x52, 0, 0xE9, 0], at: 0) == "Ré" && v8String([0x30], at: 0) == nil)
    let rec: [UInt8] = v8Key("capabilities") + [0x41, 2, 0x22, 4] + Array("chat".utf8) + [0x22, 10] + Array("claude_pro".utf8) + [0x24, 0, 2]
        + v8Key("rate_limit_tier") + [0x22, 17] + Array("default_claude_ai".utf8)
    precondition(appPlan(rec) == "Pro")
    precondition(appPlan(v8Key("rate_limit_tier") + [0x22, 22] + Array("default_claude_max_20x".utf8)) == "Ultra")
    precondition(userDataDir(from: "/Applications/Claude.app/Contents/MacOS/Claude --user-data-dir=/Users/x/a b --foo") == "/Users/x/a b")
    precondition(userDataDir(from: "/Applications/Claude.app/Contents/MacOS/Claude --user-data-dir=/Users/x/.claude-accounts/account-2/app") == "/Users/x/.claude-accounts/account-2/app")
    precondition(userDataDir(from: "/Applications/Claude.app/Contents/MacOS/Claude") == nil)
    precondition(planName("claude_max") == "Max" && planName("claude_ultra") == "Ultra" && planName("pro") == "Pro" && planName(nil) == nil)
    precondition(planName("claude_team_plus") == "Team Plus")
    // claude-switcher limits, as it answers: dates with an offset, an account whose limits couldn't be read
    let ld = JSONDecoder()
    ld.dateDecodingStrategy = .iso8601
    let lim = try! ld.decode([String: AccountLimits].self, from: Data(#"{"main":{"windows":[{"name":"5h","used":0.08,"reset":"2026-12-21T02:30:00-03:00"},{"name":"week","used":0.926,"reset":"2026-12-22T06:00:00-03:00"}],"atLimit":false},"account-3":{"windows":null,"atLimit":false,"error":"not signed in to Claude Code"}}"#.utf8))
    precondition(limitsText(lim["main"]!)! == ("5h 8%  ·  week 93%", true) && lim["main"]!.windows![0].reset != nil)
    precondition(limitsText(lim["account-3"]!) == nil)
    precondition(folderSlug("Engineer 1") == "engineer-1" && folderSlug("  Rafaél  Silva! ") == "rafael-silva" && folderSlug("!!") == nil)
    // name links, in a scratch folder: made, kept, a taken name gets -2, renamed, nil removes
    let tmp = NSTemporaryDirectory() + "claude-switcher-check-\(getpid())"
    let fm = FileManager.default
    try? fm.createDirectory(atPath: tmp + "/account-3", withIntermediateDirectories: true)
    defer { try? fm.removeItem(atPath: tmp) }
    let links = { Set((try? fm.contentsOfDirectory(atPath: tmp)) ?? []).subtracting(["account-3"]) }
    syncNameLink(id: "account-3", name: "Engineer 1", in: tmp)
    precondition(links() == ["engineer-1"] && (try? fm.destinationOfSymbolicLink(atPath: tmp + "/engineer-1")) == "account-3")
    precondition(fm.fileExists(atPath: tmp + "/engineer-1/"))
    syncNameLink(id: "account-3", name: "Engineer 1", in: tmp)
    precondition(links() == ["engineer-1"])
    syncNameLink(id: "account-4", name: "Engineer 1", in: tmp)
    precondition(links() == ["engineer-1", "engineer-1-2"])
    syncNameLink(id: "account-3", name: "Eng Two", in: tmp)
    precondition(links() == ["eng-two", "engineer-1-2"])
    syncNameLink(id: "account-4", name: nil, in: tmp)
    precondition(links() == ["eng-two"])
    // the terminal part ships inside the app, and its answer decodes into the app's own types (in a scratch home)
    let sw = Process(), swOut = Pipe()
    sw.executableURL = URL(fileURLWithPath: switcherBin)
    sw.arguments = ["profiles", "list"]
    sw.environment = ["HOME": tmp + "/sw"]
    sw.standardOutput = swOut
    try! sw.run()
    let swData = swOut.fileHandleForReading.readDataToEndOfFile()
    sw.waitUntilExit()
    precondition(sw.terminationStatus == 0, "claude-switcher doesn't run")
    precondition((try? JSONDecoder().decode(SwitcherState.self, from: swData))?.profiles.map(\.id) == ["main"], "claude-switcher's list doesn't decode")
    // an earlier version's folders, in a scratch home: moved once, links left at the old paths, a second run does nothing
    let h = tmp + "/home", oldAcc = h + "/.claude-contas", oldCfg = h + "/.config/claude-contas"
    let newAcc = h + "/.claude-accounts", newCfg = h + "/.config/claude-accounts"
    try! fm.createDirectory(atPath: oldAcc + "/conta-3/code", withIntermediateDirectories: true)
    try! fm.createSymbolicLink(atPath: oldAcc + "/engineer-1", withDestinationPath: "conta-3")
    try! fm.createDirectory(atPath: oldCfg + "/fotos", withIntermediateDirectories: true)
    for f in ["fotos/principal-claude", "fotos/conta-3", "fixed"] { fm.createFile(atPath: oldCfg + "/" + f, contents: Data()) }
    try! (oldAcc + "/conta-3/code").write(toFile: oldCfg + "/active-cli", atomically: true, encoding: .utf8)
    let old = Store(profiles: [Profile(id: "principal", color: palette[0]),
                               Profile(id: "conta-3", color: palette[2], cli: oldAcc + "/conta-3/code", desk: oldAcc + "/conta-3/app", name: "Engineer 1")])
    fm.createFile(atPath: oldCfg + "/perfis.json", contents: try! JSONEncoder().encode(old))
    for _ in 0..<2 { try! migrateLegacyNames(home: h) }
    let moved = try! JSONDecoder().decode(Store.self, from: fm.contents(atPath: newCfg + "/profiles.json")!)
    precondition(moved.profiles.map(\.id) == ["main", "account-3"] && moved.profiles[1].cli == newAcc + "/account-3/code"
        && moved.profiles[1].desk == newAcc + "/account-3/app" && moved.profiles[1].name == "Engineer 1")
    precondition(!fm.fileExists(atPath: oldCfg) && fm.fileExists(atPath: newCfg + "/fixed"))
    precondition(Set(try! fm.contentsOfDirectory(atPath: newCfg + "/photos")) == ["main-claude", "account-3"])
    precondition((try? String(contentsOfFile: newCfg + "/active-cli", encoding: .utf8)) == newAcc + "/account-3/code")
    precondition(fm.fileExists(atPath: oldAcc + "/conta-3/code") && (try? fm.destinationOfSymbolicLink(atPath: newAcc + "/engineer-1")) == "account-3")
    syncNameLink(id: "account-3", name: "Engineer 1", in: newAcc)
    precondition(Set(try! fm.contentsOfDirectory(atPath: newAcc)) == ["account-3", "engineer-1"])
    // the account list: none yet is nil, a good one reads, a broken one is moved aside instead of read as empty
    let list = tmp + "/profiles.json"
    precondition(try! readStore(list) == nil)
    fm.createFile(atPath: list, contents: try! JSONEncoder().encode(moved))
    precondition(try! readStore(list)?.profiles.map(\.id) == ["main", "account-3"])
    fm.createFile(atPath: list, contents: Data("{\"profiles\": [".utf8))
    precondition((try? readStore(list)) == nil && !fm.fileExists(atPath: list) && fm.fileExists(atPath: list + ".bad"))
    // the window rule, on a window of our own (invisible): shown and minimized count, closed (ordered out) doesn't
    NSApplication.shared.setActivationPolicy(.accessory)
    let w = NSWindow(contentRect: NSRect(x: 0, y: 0, width: 200, height: 200), styleMask: [.titled, .miniaturizable], backing: .buffered, defer: false)
    w.isReleasedWhenClosed = false
    w.alphaValue = 0
    let me = NSRunningApplication.current, settle = { RunLoop.main.run(until: Date().addingTimeInterval(1)) }
    w.orderFront(nil); settle()
    precondition(hasWindow(me), "window shown")
    w.miniaturize(nil); settle()
    precondition(hasWindow(me), "window minimized")
    w.deminiaturize(nil); settle(); w.orderOut(nil); settle()
    precondition(!hasWindow(me), "window closed")
    print("self-check ok")
}

/// Renders the panel with this Mac's real accounts to a PNG, to look at it without opening the menu.
@MainActor
func snapshot(to path: String) {
    let m = Model()
    RunLoop.main.run(until: Date().addingTimeInterval(8))
    let r = ImageRenderer(content: Panel(m: m))
    r.scale = 2
    guard let img = r.nsImage, let tiff = img.tiffRepresentation,
          let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:]) else { print("failed"); return }
    FileManager.default.createFile(atPath: path, contents: png)
    print("saved", path)
}

/// Opens a throwaway account's Claude next to the main one, checks it, and closes only that one.
@MainActor
func launchTest(dir: String) {
    let m = Model()
    let p = Profile(id: "test", color: palette[1], cli: dir + "/code", desk: dir + "/app")
    var result = "failed"
    Task {
        let mainPids = Set(runningInstances().filter { $0.desk == nil }.map { $0.app.processIdentifier })
        do { try await m.launch(p) } catch { result = "launch: \(error)"; return }
        var mine: [Instance] = []
        for _ in 0..<40 where mine.isEmpty {
            try? await Task.sleep(nanoseconds: 250_000_000)
            mine = runningInstances().filter { $0.desk == p.desk }
        }
        guard mine.count == 1 else { result = "test instances: \(mine.count)"; return }
        guard mine[0].app.bundleURL?.path.contains("/dock.noindex/Claude – ") == true else { result = "not opened from the labelled copy"; return }
        let env = run("/bin/ps", ["-E", "-o", "command=", "-p", "\(mine[0].app.processIdentifier)"]).out
        guard env.contains("CLAUDE_CONFIG_DIR=" + p.cli!) else { result = "CLAUDE_CONFIG_DIR missing"; return }
        try? await Task.sleep(nanoseconds: 3_000_000_000)
        guard await m.quit(mine) else { result = "didn't quit"; return }
        let stillMain = Set(runningInstances().filter { $0.desk == nil }.map { $0.app.processIdentifier })
        result = stillMain == mainPids ? "ok: opened from the labelled copy with the right folder and CLAUDE_CONFIG_DIR, quit only that one" : "the main Claude changed!"
    }
    RunLoop.main.run(until: Date().addingTimeInterval(25))
    print(result)
}

@main
enum Main {
    static func main() {
        let args = CommandLine.arguments
        if args.contains("--check") { selfCheck(); exit(0) }
        if let i = args.firstIndex(of: "--launch-test"), i + 1 < args.count { MainActor.assumeIsolated { launchTest(dir: args[i + 1]) }; exit(0) }
        if let i = args.firstIndex(of: "--snapshot"), i + 1 < args.count { MainActor.assumeIsolated { snapshot(to: args[i + 1]) }; exit(0) }
        ClaudeSwitcherApp.main()
    }
}
