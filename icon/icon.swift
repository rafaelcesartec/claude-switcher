// Draws the app icon (two overlapping accounts, the front one with a spark) and writes icon/AppIcon.icns.
// Regenerate: swiftc -O icon/icon.swift -o /tmp/claude-switcher-icon && /tmp/claude-switcher-icon icon
import AppKit

func hex(_ s: String) -> NSColor {
    let v = UInt64(s.dropFirst(), radix: 16)!
    return NSColor(srgbRed: CGFloat((v >> 16) & 255) / 255, green: CGFloat((v >> 8) & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1)
}
func pt(_ x: CGFloat, _ y: CGFloat) -> NSPoint { NSPoint(x: x, y: y) }

func disc(_ c: NSPoint, _ r: CGFloat) -> NSBezierPath { NSBezierPath(ovalIn: NSRect(x: c.x - r, y: c.y - r, width: 2 * r, height: 2 * r)) }

/// Paints with `color`, or clears (cuts through what's already drawn) when color is nil.
func paint(_ color: NSColor?, _ draw: () -> Void) {
    NSGraphicsContext.current!.compositingOperation = color == nil ? .clear : .sourceOver
    (color ?? .black).setFill()
    (color ?? .black).setStroke()
    draw()
    NSGraphicsContext.current!.compositingOperation = .sourceOver
}

/// A spark of round strokes through c, `radius` from center to tip: our own mark, not Claude's logo.
func spark(at c: NSPoint, radius r: CGFloat, width w: CGFloat, strokes n: Int = 6) {
    for i in 0..<n {
        let t = CGFloat(i) * .pi / CGFloat(n) + .pi / 2, d = pt(cos(t) * r, sin(t) * r)
        let l = NSBezierPath()
        l.move(to: pt(c.x - d.x, c.y - d.y))
        l.line(to: pt(c.x + d.x, c.y + d.y))
        l.lineWidth = w
        l.lineCapStyle = .round
        l.stroke()
    }
}

// the two accounts, in 1024 units: the back one, and the front one with a gap around it
let back = (c: pt(363, 560), r: CGFloat(214)), front = (c: pt(599, 464), r: CGFloat(236)), gap: CGFloat = 40

/// A layer on a transparent canvas, drawn in 1024 units and rendered at `size` px; for the app icon the system
/// draws the rounded square, background, glass and shadow around it.
func layer(size: Int = 1024, _ draw: () -> Void) -> Data {
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8, samplesPerPixel: 4,
                               hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    NSGraphicsContext.saveGraphicsState()
    NSGraphicsContext.current = NSGraphicsContext(bitmapImageRep: rep)
    let t = NSAffineTransform()
    t.scale(by: CGFloat(size) / 1024)
    t.concat()
    draw()
    NSGraphicsContext.restoreGraphicsState()
    return rep.representation(using: .png, properties: [:])!
}

/// "#RRGGBB" as Icon Composer writes colors.
func solid(_ h: String) -> [String: String] {
    let c = hex(h)
    return ["solid": String(format: "srgb:%.5f,%.5f,%.5f,1.00000", c.redComponent, c.greenComponent, c.blueComponent)]
}

/// Light theme: ivory background, dark back account. Dark theme: dark background, ivory back account. The front one keeps its color.
func light(_ l: String, dark d: String) -> [[String: Any]] { [["value": solid(l)], ["appearance": "dark", "value": solid(d)]] }

guard CommandLine.arguments.count == 2 else { print("usage: icon <icon/ folder>"); exit(1) }
let dir = URL(fileURLWithPath: CommandLine.arguments[1])
let bundle = dir.appendingPathComponent("AppIcon.icon"), assets = bundle.appendingPathComponent("Assets")
let compiled = dir.appendingPathComponent("compiled")
let fm = FileManager.default
for d in [bundle, compiled] { try? fm.removeItem(at: d) }
for d in [assets, compiled] { try! fm.createDirectory(at: d, withIntermediateDirectories: true) }

try! layer {
    paint(.white) { disc(back.c, back.r).fill() }
    paint(nil) { disc(front.c, front.r + gap).fill() }
}.write(to: assets.appendingPathComponent("back.png"))
try! layer {
    paint(hex("#D97757")) { disc(front.c, front.r).fill() }
    paint(hex("#F4F1EA")) { spark(at: front.c, radius: 130, width: 30) }
}.write(to: assets.appendingPathComponent("front.png"))
// the menu bar symbol (18 pt): one color, used as a template image so macOS tints it to match the menu bar
for (px, suffix) in [(18, ""), (36, "@2x")] {
    try! layer(size: px) {
        let k: CGFloat = 1.3, o = pt(512, 512)  // bigger than in the app icon: the menu bar has no rounded square around it
        let s = { (q: NSPoint) in pt(o.x + (q.x - o.x) * k, o.y + (q.y - o.y) * k) }
        paint(.black) { disc(s(back.c), back.r * k).fill() }
        paint(nil) { disc(s(front.c), (front.r + gap) * k).fill() }
        paint(.black) { disc(s(front.c), front.r * k).fill() }
        paint(nil) { spark(at: s(front.c), radius: 140 * k, width: 70 * k, strokes: 3) }  // 3 strokes: 6 blur at 18 pt
    }.write(to: compiled.appendingPathComponent("MenuBarIcon\(suffix).png"))
}
let manifest: [String: Any] = [
    "fill": solid("#F4F1EA"),
    "fill-specializations": light("#F4F1EA", dark: "#2A2826"),
    "groups": [[
        "name": "Foreground",
        "layers": [
            ["name": "front", "image-name": "front.png", "glass": false],
            ["name": "back", "image-name": "back.png", "glass": false, "fill-specializations": light("#2E2C29", dark: "#ECEAE4")],
        ],
        "shadow": ["kind": "neutral", "opacity": 0.5],
        "translucency": ["enabled": false, "value": 0.5],
        "specular": true,
    ]],
    "supported-platforms": ["squares": ["macOS"]],
]
try! JSONSerialization.data(withJSONObject: manifest, options: [.prettyPrinted, .sortedKeys]).write(to: bundle.appendingPathComponent("icon.json"))

@discardableResult
func run(_ tool: String, _ args: [String]) -> Int32 {
    let p = Process()
    p.executableURL = URL(fileURLWithPath: tool)
    p.arguments = args
    p.standardOutput = FileHandle.nullDevice
    try! p.run()
    p.waitUntilExit()
    return p.terminationStatus
}

// Assets.car (light and dark icons, macOS 26+) and AppIcon.icns (older macOS)
guard run("/usr/bin/xcrun", ["actool", bundle.path, "--compile", compiled.path, "--platform", "macosx", "--minimum-deployment-target", "14.0",
                              "--app-icon", "AppIcon", "--output-partial-info-plist", fm.temporaryDirectory.appendingPathComponent("AppIcon.plist").path]) == 0
else { print("actool failed"); exit(1) }
print("saved in \(compiled.path)")

// the light and dark icon the README shows, drawn by Icon Composer's ictool (it ships inside Xcode)
let xcode = URL(fileURLWithPath: "/Applications/Xcode.app/Contents/Applications/Icon Composer.app/Contents/Executables/ictool")
let docs = dir.deletingLastPathComponent().appendingPathComponent("docs")
for (rendition, name) in [("Default", "icon-light.png"), ("Dark", "icon-dark.png")] {
    let out = docs.appendingPathComponent(name).path
    let ok = run(xcode.path, [bundle.path, "--export-image", "--output-file", out, "--platform", "macOS", "--rendition", rendition,
                              "--width", "256", "--height", "256", "--scale", "1"]) == 0
    print(ok ? "saved \(out)" : "ictool failed for \(name)")
}
