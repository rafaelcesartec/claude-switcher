<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/icon-dark.png">
    <img src="docs/icon-light.png" alt="Claude Switcher icon: Claude's symbol inside two switch arrows" width="128">
  </picture>
</p>

# Claude Switcher

A small Mac menu bar app that lets you use **more than one Claude account on the same Mac**, one at a time, without switching macOS users, without the command line, and without installing another client.

It shows your accounts the way Claude's own account picker does (photo, name and plan). Click an account and the Claude app quits and reopens already signed in to it. Each account's chats, projects and settings never mix.

![Switching from the personal account to the work one from the menu bar](docs/demo.gif)

> Independent project, not affiliated with Anthropic. "Claude" is a trademark of Anthropic.

## What it does

- **Switch accounts:** quits the current account's Claude and opens the chosen one's. The `claude` command in Terminal switches to the same account.
- **Add an account:** opens an empty Claude on its sign-in screen. You sign in through Claude itself, and the account shows up in the list with its photo, name and plan.
- **Delete an account:** quits its Claude, signs it out and moves its folders to the Trash.

## Requirements

- macOS 14 or later, on an Apple silicon Mac
- The [Claude app for Mac](https://claude.ai/download)
- Xcode or the Command Line Tools (`xcode-select --install`), to build it

## Install

```bash
git clone https://github.com/rafaelcesartec/claude-switcher.git
cd claude-switcher
./build.sh --install
```

The app goes to `~/Applications` and shows up in the menu bar. To have it open when your Mac starts, add it in **System Settings → General → Login Items**.

## How it works

- The first account is the one Claude already uses, in its usual folders.
- Each new account gets its own folders in `~/.claude-contas/conta-N/`: `app` for the Claude app (`--user-data-dir`) and `code` for Claude Code (`CLAUDE_CONFIG_DIR`).
- The account list lives in `~/.config/claude-contas/`.
- For the `claude` command to follow the chosen account, the app adds a short block to `~/.zshrc`, between the lines `# >>> alternador-de-contas >>>` and `# <<< alternador-de-contas <<<`. To remove it, delete that block.
- Photo, name and plan are read from the files Claude itself saves on your Mac. The app never reads passwords or sign-in tokens, and sends nothing over the internet.

These folder and file names are in Portuguese because earlier versions created them; they are kept so existing accounts keep working.

## App icon

<img src="docs/icon-light.png" alt="Light icon" width="96"> <img src="docs/icon-dark.png" alt="Dark icon" width="96">

The icon has a light and a dark version (macOS 26 and later pick one to match the system; older macOS uses `AppIcon.icns`). The build uses the compiled files in `icon/compiled/`, so it doesn't need Xcode. To change the icon, edit `icon/icon.swift` and regenerate it; this step needs Xcode, and it also redraws the two images above in `docs/`:

```bash
swiftc -O icon/icon.swift -o /tmp/claude-switcher-icon && /tmp/claude-switcher-icon icon
```

## Limitations

- Works only with `zsh`, the default macOS shell.
- Photo, name and plan come from Claude's internal files. If Claude changes their format, an account may show only its initial and "Claude account" until the app is updated.
- For an account added through the app, the `claude` command in Terminal asks you to sign in the first time. The Code tab inside the Claude app works normally.

## License

[MIT](LICENSE)
