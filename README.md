<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/icon-dark.png">
    <img src="docs/icon-light.png" alt="Claude Switcher icon: two overlapping accounts, the front one with a spark" width="128">
  </picture>
</p>

# Claude Switcher

A small Mac menu bar app that lets you use **more than one Claude account on the same Mac**, one at a time or side by side, without switching macOS users, without the command line, and without installing another client.

In the terminal it works on **Mac, Linux and Windows**: you keep typing `claude`, and it asks which account to open, or opens the one you set for that folder (see [Terminal only](#terminal-only-linux-windows-or-a-mac-without-the-app)).

It shows your accounts the way Claude's own account picker does (photo, name and plan). Click an account and its Claude opens, already signed in, next to any other account's Claude that's open; nothing closes unless you ask. Each account's chats, projects and settings never mix.

![Opening a second account's Claude next to the first from the menu bar](docs/demo.gif)

> Independent project, not affiliated with Anthropic. "Claude" is a trademark of Anthropic.

## What it does

- **Open an account:** click it. Its Claude opens next to the ones already open, say a personal and a work account at once; if it's open already, its window comes to the front. A check marks each account whose Claude is open.
- **Close an account:** hover an open account and click the **×** that takes the check's place.
- **Switch to one account:** right-click it and choose **Use only this account**, or Option-click it. The other accounts' Claude quits and this one's opens.
- **Terminal:** `claude` is still Claude Code, with every option it has; first it asks which account to open, whatever Claude apps are open, or opens this folder's account or the default one, if you set them.
  - When it asks, a menu lists the accounts: move with ↑↓ (or j/k) or the mouse, open with Enter, a click or the account's number, leave with Q or Esc.
  - **One account for a folder:** press **F** on an account in that menu, and `claude` always opens it in this folder and the folders inside it, without asking, say your work account in your work projects. Nothing is written in the project itself.
  - `claude --account` opens the settings: the default account, so `claude` stops asking, or back to asking each time (**Terminal** in the panel sets the same); **F** for this folder's account, or stop using it here; **Add an account**, signing in from the terminal; **D** deletes an account.
  - `claude --account engineer-1` opens another account this time only; options after the name go to Claude Code, as in `claude --account engineer-1 -c`.
  - An account goes by its name in lowercase with dashes (`Engineer 1` is `engineer-1`) or by its number in the list.
  - **VS Code:** the Claude Code extension runs its own copy of Claude Code, not `claude`, so it opens the main account. To have its chat open this folder's account too, set `claudeCode.claudeProcessWrapper` in VS Code's user settings to the `claude-switcher` program (in the app, `~/Applications/Claude Switcher.app/Contents/MacOS/claude-switcher`). It opens this folder's account, else the default one if `claude` always opens it, else the main account. VS Code says this setting also starts chats in the default permission mode and takes away the chat's access to the terminal and tabs.
  - The account a folder set, or one you picked, shows on a line above Claude Code (`✳ Claude  Engineer 1 · Ultra`). Scripts and pipes (`claude -p`) never get the menu.
- **Find an account's settings:** right-click it and choose **Open Claude Code folder**, where its `settings.json`, `CLAUDE.md` and skills live. In `~/.claude-accounts/` each added account's folder also has a link named after it, such as `engineer-1 -> account-3`.
- **Tell them apart in the Dock:** an added account's Claude shows up as "Claude – account name", with Claude's own icon, which follows the light or dark look. Keep it in the Dock if you like: clicking it there opens that account.
- **Add an account:** opens an empty Claude on its sign-in screen, next to the ones already open. You sign in through Claude itself, and the account shows up in the list with its photo, name and plan.
- **Delete an account:** right-click it and choose **Delete account…**. Its Claude quits, it gets signed out and its folders go to the Trash.

## Requirements

- macOS 14 or later, on an Apple silicon Mac
- The [Claude app for Mac](https://claude.ai/download)
- Xcode or the Command Line Tools (`xcode-select --install`), and [Go](https://go.dev/dl/) 1.26 or later (`brew install go`), to build it

## Install

```bash
git clone https://github.com/rafaelcesartec/claude-switcher.git
cd claude-switcher
./build.sh --install
```

The app goes to `~/Applications` and shows up in the menu bar. To have it open when your Mac starts, add it in **System Settings → General → Login Items**.

### Terminal only (Linux, Windows, or a Mac without the app)

The terminal part is a program of its own, `claude-switcher`, in Go. With [Go](https://go.dev/dl/) installed:

```bash
go install github.com/rafaelcesartec/claude-switcher/cli/cmd/claude-switcher@latest
```

That puts `claude-switcher` in `~/go/bin` (on Windows, `%USERPROFILE%\go\bin`). Then, once:

```bash
claude-switcher install
```

It adds a few lines to the startup file of each shell you use (zsh, bash, fish, PowerShell), so `claude` goes through it. Open a new terminal, then `claude --account` and **Add an account** to sign in to the second one. `claude-switcher uninstall` takes the lines out again; your accounts stay.

## How it works

- The first account is the one Claude already uses, in its usual folders.
- Each new account gets its own folders in `~/.claude-accounts/account-N/`: `app` for the Claude app (`--user-data-dir`) and `code` for Claude Code (`CLAUDE_CONFIG_DIR`).
- The account list lives in `~/.config/claude-accounts/`: `profiles.json` (the accounts), `active-cli` and `fixed` (the default), `folders.json` (the folders with an account of their own).
- The terminal part is `claude-switcher` (in `cli/`, Go), inside the app at `Contents/MacOS/claude-switcher`. It owns the list: the app asks it for the list and for every change, under a lock, so a change made in a terminal and one made in the app never undo each other.
- An added account's Claude opens from its own copy of the Claude app, in `~/.claude-accounts/account-N/dock.noindex/`, named after the account. The copy is an APFS clone, so it takes no disk space, and nothing inside the app changes, so Claude's signature and logins hold. It's made again when Claude updates or the account's name changes.
- For `claude` to pick the account, a short block in `~/.zshrc` (and in other shells' startup files, if you use them), between the lines `# >>> claude-switcher >>>` and `# <<< claude-switcher <<<`, makes `claude` call `claude-switcher`, which then runs Claude Code itself with `CLAUDE_CONFIG_DIR` set to the account's folder. The app adds it once you have a second account; `claude-switcher uninstall` takes it out.
- Photo, name and plan are read from the files Claude itself saves on your Mac. The app never reads passwords or sign-in tokens, and sends nothing over the internet.

Earlier versions used other folder names. On its first launch this version moves their accounts to the folders above and replaces their `~/.zshrc` block; the old account folders become links to the new ones, because Claude Code keeps their paths.

## App icon

<img src="docs/icon-light.png" alt="Light icon" width="96"> <img src="docs/icon-dark.png" alt="Dark icon" width="96">

The icon has a light and a dark version (macOS 26 and later pick one to match the system; older macOS uses `AppIcon.icns`). The build uses the compiled files in `icon/compiled/`, so it doesn't need Xcode. To change the icon, edit `icon/icon.swift` and regenerate it; this step needs Xcode, and it also redraws the two images above in `docs/`:

```bash
swiftc -O icon/icon.swift -o /tmp/claude-switcher-icon && /tmp/claude-switcher-icon icon
```

## Limitations

- The main account keeps Claude's own name. A Dock icon you kept for an added account opens it only while Claude Switcher runs; without it, that Claude opens the main account.
- In the terminal: zsh, bash, fish and PowerShell. Windows is built and tested automatically, not yet on a real Windows machine; there, PowerShell's profile is looked for in `Documents`, not in a Documents folder moved elsewhere (OneDrive). Account name links (`engineer-1 -> account-3`) aren't made on Windows.
- The mouse in the menu needs a terminal that says where its cursor is (most do); otherwise the menu works with the keyboard only.
- Photo, name and plan come from Claude's internal files. If Claude changes their format, an account may show only its initial and "Claude account" until the app is updated.
- For an account added through the app, the `claude` command in Terminal asks you to sign in the first time. The Code tab inside the Claude app works normally.

## License

[MIT](LICENSE)
