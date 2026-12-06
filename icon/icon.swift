// Draws the app icon (Claude's symbol inside a swap cycle) and writes icon/AppIcon.icns.
// Regenerate: swiftc -O icon/icon.swift -o /tmp/claude-switcher-icon && /tmp/claude-switcher-icon icon/AppIcon.icns
import AppKit

// Claude's symbol, the path of https://claude.com/icon.svg (248-unit viewBox; absolute M L H V C Z only)
let starPath = "M52.4285 162.873L98.7844 136.879L99.5485 134.602L98.7844 133.334H96.4921L88.7237 132.862L62.2346 132.153L39.3113 131.207L17.0249 130.026L11.4214 128.844L6.2 121.873L6.7094 118.447L11.4214 115.257L18.171 115.847L33.0711 116.911L55.485 118.447L71.6586 119.392L95.728 121.873H99.5485L100.058 120.337L98.7844 119.392L97.7656 118.447L74.5877 102.732L49.4995 86.1905L36.3823 76.62L29.3779 71.7757L25.8121 67.2858L24.2839 57.3608L30.6515 50.2716L39.3113 50.8623L41.4763 51.4531L50.2636 58.1879L68.9842 72.7209L93.4357 90.6804L97.0015 93.6343L98.4374 92.6652L98.6571 91.9801L97.0015 89.2625L83.757 65.2772L69.621 40.8192L63.2534 30.6579L61.5978 24.632C60.9565 22.1032 60.579 20.0111 60.579 17.4246L67.8381 7.49965L71.9133 6.19995L81.7193 7.49965L85.7946 11.0443L91.9074 24.9865L101.714 46.8451L116.996 76.62L121.453 85.4816L123.873 93.6343L124.764 96.1155H126.292V94.6976L127.566 77.9197L129.858 57.3608L132.15 30.8942L132.915 23.4505L136.608 14.4708L143.994 9.62643L149.725 12.344L154.437 19.0788L153.8 23.4505L150.998 41.6463L145.522 70.1215L141.957 89.2625H143.994L146.414 86.7813L156.093 74.0206L172.266 53.698L179.398 45.6635L187.803 36.802L193.152 32.5484H203.34L210.726 43.6549L207.415 55.1159L196.972 68.3492L188.312 79.5739L175.896 96.2095L168.191 109.585L168.882 110.689L170.738 110.53L198.755 104.504L213.91 101.787L231.994 98.7149L240.144 102.496L241.036 106.395L237.852 114.311L218.495 119.037L195.826 123.645L162.07 131.592L161.696 131.893L162.137 132.547L177.36 133.925L183.855 134.279H199.774L229.447 136.524L237.215 141.605L241.8 147.867L241.036 152.711L229.065 158.737L213.019 154.956L175.45 145.977L162.587 142.787H160.805V143.85L171.502 154.366L191.242 172.089L215.82 195.011L217.094 200.682L213.91 205.172L210.599 204.699L188.949 188.394L180.544 181.069L161.696 165.118H160.422V166.772L164.752 173.152L187.803 207.771L188.949 218.405L187.294 221.832L181.308 223.959L174.813 222.777L161.187 203.754L147.305 182.486L136.098 163.345L134.745 164.2L128.075 235.42L125.019 239.082L117.887 241.8L111.902 237.31L108.718 229.984L111.902 215.452L115.722 196.547L118.779 181.541L121.58 162.873L123.291 156.636L123.14 156.219L121.773 156.449L107.699 175.752L86.304 204.699L69.3663 222.777L65.291 224.431L58.2867 220.768L58.9235 214.27L62.8713 208.48L86.304 178.705L100.44 160.155L109.551 149.507L109.462 147.967L108.959 147.924L46.6977 188.512L35.6182 189.93L30.7788 185.44L31.4156 178.115L33.7079 175.752L52.4285 162.873Z"

func hex(_ s: String) -> NSColor {
    let v = UInt64(s.dropFirst(), radix: 16)!
    return NSColor(srgbRed: CGFloat((v >> 16) & 255) / 255, green: CGFloat((v >> 8) & 255) / 255, blue: CGFloat(v & 255) / 255, alpha: 1)
}
func pt(_ x: CGFloat, _ y: CGFloat) -> NSPoint { NSPoint(x: x, y: y) }
func + (a: NSPoint, b: NSPoint) -> NSPoint { pt(a.x + b.x, a.y + b.y) }
func - (a: NSPoint, b: NSPoint) -> NSPoint { pt(a.x - b.x, a.y - b.y) }
func * (a: NSPoint, k: CGFloat) -> NSPoint { pt(a.x * k, a.y * k) }

/// Claude's symbol centered at c, `radius` from center to tip.
func star(at c: NSPoint, radius: CGFloat, color: NSColor) {
    let k = radius / 118
    let map = { (q: NSPoint) in pt(c.x + (q.x - 124) * k, c.y - (q.y - 124) * k) }  // SVG y points down
    var tokens: [String] = []
    let sc = Scanner(string: starPath)
    while !sc.isAtEnd {
        if let l = sc.scanCharacters(from: .letters) { tokens += l.map(String.init) } else if let d = sc.scanDouble() { tokens.append(String(d)) }
    }
    let p = NSBezierPath()
    var i = 0, cur = pt(0, 0), cmd = ""
    func num() -> CGFloat { i += 1; return CGFloat(Double(tokens[i - 1])!) }
    while i < tokens.count {
        if Double(tokens[i]) == nil { cmd = tokens[i]; i += 1 }
        switch cmd {
        case "M": cur = pt(num(), num()); p.move(to: map(cur)); cmd = "L"
        case "L": cur = pt(num(), num()); p.line(to: map(cur))
        case "H": cur.x = num(); p.line(to: map(cur))
        case "V": cur.y = num(); p.line(to: map(cur))
        case "C":
            let a = pt(num(), num()), b = pt(num(), num())
            cur = pt(num(), num())
            p.curve(to: map(cur), controlPoint1: map(a), controlPoint2: map(b))
        default: p.close()
        }
    }
    color.setFill()
    p.fill()
}

/// Two arcs with arrowheads chasing each other around c: the "switch".
func swapArrows(at c: NSPoint, radius r: CGFloat, width w: CGFloat, color: NSColor) {
    color.setStroke()
    color.setFill()
    for (a0, a1) in [(CGFloat(28), CGFloat(146)), (CGFloat(208), CGFloat(326))] {
        let arc = NSBezierPath()
        arc.appendArc(withCenter: c, radius: r, startAngle: a0, endAngle: a1)
        arc.lineWidth = w
        arc.lineCapStyle = .round
        arc.stroke()
        let t = a1 * .pi / 180
        let e = c + pt(cos(t), sin(t)) * r, tan = pt(-sin(t), cos(t)), nor = pt(cos(t), sin(t))
        let head = NSBezierPath()
        head.move(to: e + tan * (w * 1.35))
        head.line(to: e + nor * (w * 1.2) - tan * (w * 0.1))
        head.line(to: e - nor * (w * 1.2) - tan * (w * 0.1))
        head.close()
        head.fill()
    }
}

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

/// Light theme: ivory background, dark arrows. Dark theme: dark background, ivory arrows. The symbol keeps its color.
func light(_ l: String, dark d: String) -> [[String: Any]] { [["value": solid(l)], ["appearance": "dark", "value": solid(d)]] }

guard CommandLine.arguments.count == 2 else { print("usage: icon <icon/ folder>"); exit(1) }
let dir = URL(fileURLWithPath: CommandLine.arguments[1])
let bundle = dir.appendingPathComponent("AppIcon.icon"), assets = bundle.appendingPathComponent("Assets")
let compiled = dir.appendingPathComponent("compiled")
let fm = FileManager.default
for d in [bundle, compiled] { try? fm.removeItem(at: d) }
for d in [assets, compiled] { try! fm.createDirectory(at: d, withIntermediateDirectories: true) }

try! layer { swapArrows(at: pt(512, 512), radius: 342, width: 64, color: .white) }.write(to: assets.appendingPathComponent("arrows.png"))
try! layer { star(at: pt(512, 512), radius: 230, color: hex("#D97757")) }.write(to: assets.appendingPathComponent("star.png"))
// the menu bar symbol (18 pt): one color, used as a template image so macOS tints it to match the menu bar
for (px, suffix) in [(18, ""), (36, "@2x")] {
    try! layer(size: px) {
        swapArrows(at: pt(512, 512), radius: 370, width: 96, color: .black)
        star(at: pt(512, 512), radius: 220, color: .black)
    }.write(to: compiled.appendingPathComponent("MenuBarIcon\(suffix).png"))
}
let manifest: [String: Any] = [
    "fill": solid("#F4F1EA"),
    "fill-specializations": light("#F4F1EA", dark: "#2A2826"),
    "groups": [[
        "name": "Foreground",
        "layers": [
            ["name": "star", "image-name": "star.png", "glass": false],
            ["name": "arrows", "image-name": "arrows.png", "glass": false, "fill-specializations": light("#2E2C29", dark: "#ECEAE4")],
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
