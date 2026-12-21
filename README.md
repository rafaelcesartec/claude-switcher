<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/icon-dark.png">
    <img src="docs/icon-light.png" alt="Claude Switcher icon: two overlapping accounts, the front one with a spark" width="128">
  </picture>
</p>

# Claude Switcher

Use **more than one Claude account on the same computer**, say a personal one and a work one, without switching users or signing out and in again.

- **On a Mac,** a menu bar app opens each account's Claude app, side by side, each already signed in.
- **In the terminal** (Mac, Linux and Windows), you keep typing `claude`: it asks which account to open, or opens the account you set for that folder.
- **In VS Code,** the Claude Code chat opens the account you set for that folder too.

Each account's chats, settings, instructions and sign-in stay apart.

![Opening a second account's Claude next to the first from the menu bar](docs/demo.gif)

> Independent project, not affiliated with Anthropic. "Claude" is a trademark of Anthropic.

## Contents

- [Install](#install)
- [Accounts in the terminal](#accounts-in-the-terminal)
- [One account for a folder](#one-account-for-a-folder)
- [Default account](#default-account)
- [Every account's limits](#every-accounts-limits)
- [Add and delete accounts](#add-and-delete-accounts)
- [VS Code](#vs-code)
- [The Mac app](#the-mac-app)
- [Each account's own instructions and settings](#each-accounts-own-instructions-and-settings)
- [Reference](#reference)
- [How it works](#how-it-works)
- [Uninstall](#uninstall)
- [Limitations](#limitations)

## Install

### On a Mac, with the menu bar app

Needs macOS 14 or later on an Apple silicon Mac, the [Claude app for Mac](https://claude.ai/download), and, to build it, Xcode or the Command Line Tools (`xcode-select --install`) and [Go](https://go.dev/dl/) 1.26 or later (`brew install go`).

```bash
git clone https://github.com/rafaelcesartec/claude-switcher.git
cd claude-switcher
./build.sh --install
```

The app goes to `~/Applications` and shows up in the menu bar. To have it open when your Mac starts, add it in **System Settings → General → Login Items**.

The terminal part, `claude-switcher`, comes inside the app. Once you have a second account, the app copies it to `~/.local/bin/claude-switcher` and sets up `claude` in `~/.zshrc` and the Claude Code chat in VS Code by itself; open a new terminal (and reload VS Code) after that. The copy stays if you remove the app, so the terminal and VS Code keep working.

### Terminal only (Linux, Windows, or a Mac without the app)

Needs [Claude Code](https://code.claude.com) (the `claude` command) and [Go](https://go.dev/dl/) 1.26 or later.

```bash
go install github.com/rafaelcesartec/claude-switcher/cli/cmd/claude-switcher@latest
claude-switcher install
```

`go install` puts `claude-switcher` in `~/go/bin` (on Windows, `%USERPROFILE%\go\bin`); run it from there if that folder isn't on your PATH. `claude-switcher install` adds a few lines to the startup file of each shell you use (zsh, bash, fish, PowerShell) so `claude` goes through it, and one line to VS Code's settings so its Claude Code chat does too ([VS Code](#vs-code)). Then open a new terminal and [add your second account](#add-and-delete-accounts).

To check it worked, in a new terminal:

```bash
claude --account
```

It shows the account menu. Outside a terminal (in a script) it lists the accounts instead.

## Accounts in the terminal

You keep using `claude` exactly as before, with all of Claude Code's options. Before Claude Code starts, the account is picked in this order:

1. An account named on the command line: `claude --account engineer-1`.
2. The account set for this folder, or for the nearest folder above it ([one account for a folder](#one-account-for-a-folder)).
3. The default account, if `claude` is set to always open it ([default account](#default-account)).
4. Otherwise, a menu asks which account to open.

The menu:

```
✳ Claude  choose an account

➤ 1. Rafael        Max
  2. Engineer 1    Ultra

↑↓  |  Enter  |  1-2  |  F always in this folder  |  Q Quit
```

- Move with ↑↓, j/k or the mouse; open with Enter, a click or the account's number; leave with Q or Esc.
- **F** opens the selected account and makes it this folder's account from now on.

When an account was picked for you (by the folder) or by you, a line above Claude Code says which: `✳ Claude  Engineer 1 · Ultra`.

The menu never shows when there's no one to answer it: in scripts and pipes (`claude -p "…"`, `echo x | claude -p`), and for `claude update`, `install`, `-v` and `--help`. Those open the default account.

**Open another account once:** `claude --account <name or number>`, with Claude Code's options after it:

```bash
claude --account engineer-1
claude --account 2 -c
```

An account's name is its Claude name in lowercase with dashes (`Engineer 1` is `engineer-1`; a repeated name gets `-2`). `claude --account` in a script, or with a name that doesn't exist, lists the names and numbers.

## One account for a folder

Make `claude` (and the VS Code chat) always open one account in a folder and every folder inside it, without asking. Say your work account in your work projects.

**Set it:** in that folder, run `claude`, select the account and press **F**. Or run `claude --account`, select the account and press **F**.

**Change it:** do the same with the other account.

**Stop it:** in that folder, run `claude --account` and choose **Not in this folder**.

**See it:** `claude --account` shows `this folder` next to the folder's account.

- A folder inside another one that has an account uses the nearest one: set `~/work` and every project in it opens that account; set `~/work/client` too and that project opens its own.
- Nothing is written in the project itself: the folders and their accounts are kept in `~/.config/claude-accounts/folders.json`, so nothing ends up in the project's git.
- `claude --account <name>` still opens another account there, that time only.

## Default account

By default `claude` asks which account to open (outside a folder that has one). To have it open one account straight away instead:

- **Terminal:** `claude --account`, select the account, Enter.
- **Mac app:** in the panel, **Terminal**, choose the account.

To have it ask again: `claude --account` and **Ask each time**, or **Ask each time** under **Terminal** in the panel.

## Every account's limits

`claude --limits` shows how much of each account's plan limits is used, and when each starts over: the 5-hour one (when the plan has it), the weekly one and the weekly one of each model that has its own, such as Fable. The Mac app shows the same under each account in its panel (read when the panel opens, at most every 5 minutes; orange past 90%, and when each resets on hover).

```
  1) Rafael · Max        5h   9% · resets Mon 02:30   week  18% · resets Tue 06:00   Fable  18% · resets Tue 06:00
➤ 2) Engineer 1 · Ultra  week  18% · resets Tue 20:00   Fable   2% · resets Tue 20:00
➤ the account claude opens in this folder
```

They're read the way Claude Code's `/usage` reads them, with each account's own Claude Code login. A login that has been asleep for hours is woken first by Claude Code itself, with one tiny request it keeps no conversation of.

## Add and delete accounts

**Add (terminal, any system):** `claude --account`, choose **Add an account**, and sign in on the page that opens, with the account to add. It shows up in the list with its name and plan, and gets its own folder (`~/.claude-accounts/account-N/code`). Signing in again with an account that is already on the list adds nothing: it says which one it is.

**Add (Mac app):** **Add account** in the panel. An empty Claude opens on its sign-in screen; sign in there and the account shows up with its photo, name and plan. The first `claude` in the terminal with that account asks you to sign in to Claude Code too.

**Delete (terminal):** `claude --account`, select the account, press **D**, then **Delete**. It's signed out and its folders go to the Trash (on Linux and Windows, to `~/.claude-accounts/.trash`). The main account can't be deleted.

**Delete (Mac app):** right-click it, **Delete account…**. Its Claude quits first.

The main account is the one Claude already used before Claude Switcher, in its usual folders (`~/.claude`); deleting the others never touches it.

## VS Code

The Claude Code extension for VS Code runs its own copy of Claude Code, not the `claude` command, so on its own it always opens the main account. Claude Switcher can start it instead, so its chat opens [this folder's account](#one-account-for-a-folder) like `claude` does.

**Set up:** `claude-switcher install` does it (the Mac app runs it for you). In the user settings of each VS Code build it finds (VS Code, Insiders, VSCodium, Cursor), it adds:

```jsonc
// claude-switcher: Claude Code's chat opens this folder's account, like claude in the terminal
"claudeCode.claudeProcessWrapper": "/Users/you/.local/bin/claude-switcher",
```

with the path of `claude-switcher` on your computer (`~/.local/bin/claude-switcher` from the Mac app, `~/go/bin/claude-switcher` from `go install`). Then reload the window: Command Palette (Cmd/Ctrl+Shift+P) → **Developer: Reload Window**. If you had already set `claudeCode.claudeProcessWrapper` to another program, it's left as it is and `install` says so.

To set it by hand instead: Command Palette → **Preferences: Open User Settings (JSON)**, add the line above with the full path (`command -v claude-switcher` prints it; on Windows write it as `C:\\Users\\you\\go\\bin\\claude-switcher.exe`), and reload the window.

**Which account the chat opens:** this folder's account (the folder VS Code has open, or the nearest one above it that has an account); else the default account, if `claude` always opens it; else the main account, as before. Nothing asks: to use another account there, [change the folder's account](#one-account-for-a-folder) and reload the window. A `CLAUDE_CONFIG_DIR` set in the extension's own `claudeCode.environmentVariables` setting wins over all of this.

**Its sessions list:** the extension reads that list itself from the main account's `~/.claude/projects`. So in a folder with an account of its own, `claude` and the chat make the main account's folder for those conversations a link to that account's (moving any conversations already there into the account's), and the list shows the account's conversations. What both accounts have there, such as each one's memory of the folder, isn't mixed: the main account's waits beside the link, in a folder ending in `.main-account`. A folder that goes back to the main account gets its own list and memory back.

**What VS Code changes with this setting:** chats start in the default permission mode, and the chat can't read the editor's terminals or tabs. To go back, run `claude-switcher uninstall` (it also takes out the shells' lines) or delete the line, and reload the window.

## The Mac app

The panel in the menu bar lists your accounts the way Claude's own account picker does, with photo, name and plan.

- **Open an account:** click it. Its Claude opens next to the ones already open; if it's open already, its window comes to the front. A check marks each account whose Claude has a window open.
- **Close an account:** hover an open account and click the **×** that takes the check's place, or right-click it, **Close**.
- **Use only one account:** right-click it, **Use only this account**, or Option-click it. The other accounts' Claude quits and this one's opens.
- **Photo:** right-click, **Choose photo…**.
- **Its Claude Code folder:** right-click, **Open Claude Code folder**, where its `settings.json`, `CLAUDE.md` and skills live. In `~/.claude-accounts/` each added account also has a link named after it, such as `engineer-1 -> account-3`.
- **In the Dock:** an added account's Claude shows up as "Claude – account name", with Claude's own icon, which follows the light or dark look. Keep it in the Dock if you like: clicking it there opens that account while Claude Switcher runs.
- **Terminal:** sets the [default account](#default-account) for `claude`.

## Each account's own instructions and settings

Claude Code's "global" settings are per account here: each added account has its own folder (`~/.claude-accounts/account-N/code`, shown by **Open Claude Code folder**) with its own `CLAUDE.md`, `settings.json`, skills, plugins and history. The main account's `~/.claude/CLAUDE.md` doesn't apply to the others.

- To give an account its own instructions, write them in its `CLAUDE.md`.
- To have an account use the main account's instructions too, put this line in its `CLAUDE.md`: `@~/.claude/CLAUDE.md`.
- A project's own `CLAUDE.md` (inside the project folder) applies to every account that opens it.

Claude Code shows a notice once in each of these folders, that `~/.claude/CLAUDE.md` no longer loads there. Since that's on purpose, Claude Switcher marks it as seen before it opens an added account, so it doesn't show.

## Reference

`claude` and `claude --account` are all you need day to day. The program behind them:

| Command | What it does |
|---|---|
| `claude-switcher install` | Makes `claude` go through Claude Switcher in each shell's startup file, and VS Code's Claude Code chat in its settings. Safe to run again. `--copy` first copies the program to `~/.local/bin/claude-switcher` (Windows: `%LOCALAPPDATA%\Programs\claude-switcher`) and uses that copy. |
| `claude-switcher uninstall` | Takes those lines out of the shells and VS Code. Your accounts and settings stay. |
| `claude-switcher version` | Prints the version. |
| `claude-switcher profiles list` | Prints the account list, default and folders as JSON (what the Mac app reads). |

Files, all in `~/.config/claude-accounts/`:

| File | What's in it |
|---|---|
| `profiles.json` | The accounts: `id`, `name`, `plan`, `cli` (its Claude Code folder; none for the main account), `desk` (its Claude app folder, Mac only). |
| `active-cli` | The default account's Claude Code folder; empty for the main account. |
| `fixed` | When it exists, `claude` opens the default account instead of asking. |
| `folders.json` | Folders with an account of their own: `{"/absolute/folder": "account-id"}`. |

Prefer `claude --account` to editing these by hand; the program and the app change them under a lock.

## How it works

- Each account's Claude Code runs with `CLAUDE_CONFIG_DIR` set to that account's folder (`~/.claude-accounts/account-N/code`); the main account runs with nothing set. That's all that makes the accounts separate in Claude Code.
- The lines `claude-switcher install` adds sit between `# >>> claude-switcher >>>` and `# <<< claude-switcher <<<` (in `~/.zshrc`, `~/.bashrc`, `~/.config/fish/conf.d/claude-switcher.fish` and the PowerShell profile). They make `claude` call `claude-switcher run`, which picks the account and then becomes Claude Code itself (the real `claude` found on PATH), so signals, exit codes and the terminal behave as if you'd run Claude Code directly.
- On a Mac, each added account's Claude app opens with its own `--user-data-dir` (`~/.claude-accounts/account-N/app`), from its own copy of the Claude app in `~/.claude-accounts/account-N/dock.noindex/`, named after the account. The copy is an APFS clone, so it takes no disk space, and nothing inside the app changes, so Claude's signature and logins hold. It's made again when Claude updates or the account's name changes.
- The account list belongs to `claude-switcher`: the Mac app asks it for the list and for every change, under a lock, so a change made in a terminal and one made in the app never undo each other.
- Photo, name and plan are read from the files Claude itself saves on your computer. Claude Switcher never reads passwords or sign-in tokens, and sends nothing over the internet.

Earlier versions used other folder names. On its first launch this version moves their accounts to the folders above and replaces their `~/.zshrc` block; the old account folders become links to the new ones, because Claude Code keeps their paths.

## Uninstall

1. Quit the Mac app and move it to the Trash (otherwise it sets everything up again when it starts).
2. `claude-switcher uninstall` (with the Mac app it's `~/.local/bin/claude-switcher uninstall`), then open a new terminal and reload VS Code: `claude` and the VS Code chat are plain Claude Code again, on the main account.
3. Delete the program: `~/.local/bin/claude-switcher`, or `~/go/bin/claude-switcher` from `go install`.
4. To delete the added accounts' data as well, delete `~/.claude-accounts` and `~/.config/claude-accounts`. The main account is left as it was.

## App icon

<img src="docs/icon-light.png" alt="Light icon" width="96"> <img src="docs/icon-dark.png" alt="Dark icon" width="96">

The icon has a light and a dark version (macOS 26 and later pick one to match the system; older macOS uses `AppIcon.icns`). The build uses the compiled files in `icon/compiled/`, so it doesn't need Xcode. To change the icon, edit `icon/icon.swift` and regenerate it; this step needs Xcode, and it also redraws the two images above in `docs/`:

```bash
swiftc -O icon/icon.swift -o /tmp/claude-switcher-icon && /tmp/claude-switcher-icon icon
```

## Limitations

- The main account keeps Claude's own name. A Dock icon you kept for an added account opens it only while Claude Switcher runs; without it, that Claude opens the main account.
- Shells: zsh, bash, fish and PowerShell. Windows is built and tested automatically, not yet on a real Windows machine; there, PowerShell's profile is looked for in `Documents`, not in a Documents folder moved elsewhere (OneDrive), and account name links (`engineer-1 -> account-3`) aren't made.
- The mouse in the menu needs a terminal that says where its cursor is (most do); otherwise the menu works with the keyboard only.
- VS Code: only the Claude Code extension's chat, with the trade-offs VS Code lists for its `claudeProcessWrapper` setting. It won't delete sessions while it starts Claude Code through another program. While the Mac app runs, it sets the VS Code line up again on its next start if you take it out by hand.
- Photo, name and plan come from Claude's internal files. If Claude changes their format, an account may show only its initial and "Claude account" until the app is updated.

## License

[MIT](LICENSE)
