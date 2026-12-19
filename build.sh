#!/bin/zsh
# Builds "Claude Switcher.app" and runs its self-check. Pass --install to copy it to ~/Applications and open it.
set -e
cd "${0:A:h}"
APP="build/Claude Switcher.app"
rm -rf build
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
# light and dark icon (macOS 26+) plus the .icns older macOS uses; regenerate with icon/icon.swift
cp icon/compiled/Assets.car icon/compiled/AppIcon.icns icon/compiled/MenuBarIcon*.png "$APP/Contents/Resources/"
swiftc -O -swift-version 5 -parse-as-library -target arm64-apple-macos14 ClaudeSwitcher.swift -o "$APP/Contents/MacOS/ClaudeSwitcher"
# the terminal part (claude-switcher, in Go) goes inside the app; its tests run first
(cd cli && go test ./... >/dev/null && CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=1.0" \
  -o "../$APP/Contents/MacOS/claude-switcher" ./cmd/claude-switcher)
cat > "$APP/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
  <key>CFBundleName</key><string>Claude Switcher</string>
  <key>CFBundleIdentifier</key><string>local.claude-switcher</string>
  <key>CFBundleExecutable</key><string>ClaudeSwitcher</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleIconName</key><string>AppIcon</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundleShortVersionString</key><string>1.0</string>
  <key>CFBundleVersion</key><string>1</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
</dict></plist>
PLIST
codesign --force --sign - "$APP/Contents/MacOS/claude-switcher"
codesign --force --sign - "$APP"
"$APP/Contents/MacOS/ClaudeSwitcher" --check
if [[ "$1" == "--install" ]]; then
  mkdir -p ~/Applications
  osascript -e 'quit app id "local.claude-switcher"' 2>/dev/null || true
  rm -rf ~/Applications/"Claude Switcher.app"
  cp -R "$APP" ~/Applications/
  open ~/Applications/"Claude Switcher.app"
  echo "installed in ~/Applications"
fi
