## What is this?

Dux Games is an MIT-licensed game launcher for Linux, for native and Windows games and those of other launchers. It is a Go backend with a quickshell UI, built like the Dux Labs apps and sharing their look, but it is its own project and must work without Dux Shell.

## Repo Structure

Two parts that work together, plus the `dux-qml-common` submodule with the shared widgets (symlinked in as `quickshell/DCommon`) and the `dux-qt-runtime` submodule, the quickshell runtime fork.

### 1- core

Go backend and CLI. `dgames run` serves a unix socket and starts the UI as `dgames qs`.

- cmd/dgames/ - CLI commands and the entrypoint
- internal/backend/ - socket handlers (`routes()` lists them all), artwork, file dialogs. State goes to the UI over topics, and `replayState` sends it to a UI that subscribes later.
- internal/library/ - the stored games, `library.json`
- internal/scan/ - finds Linux games in a folder and what starts them
- internal/compat/ - finds, downloads and removes Proton builds, and prepares a Windows game for the runner. `fixes.go` finds the game in the list of umu's fixes that Proton builds carry, and `components.go` reads what winetricks offers from its script. umu-launcher starts Proton; its version and checksum are pinned in `manager.go`.
- internal/install/ - recognises installers and finds the game one left behind, by GOG's info file, shortcuts and new programs. `folder.go` finds Windows games to import the same way. GOG's Linux installers are unpacked by `gog.go`, other Linux ones run in a terminal. `backend/install.go` runs it; there is one installation at a time, kept in `install.json` until it is added or discarded.
- internal/launchers/ - reads the games of other launchers. What they start themselves has a `launcher` such as `lutris:12` or `heroic:legendary:ID` instead of an `exec`, and `runner/await.go` follows it by its process name. `shortcuts.go` adds our games to Steam's list, which Steam only takes while it is closed; Steam then starts them with `dgames play ID`.
- internal/runner/ - starts, follows and stops games. Each game is started by a small `dgames follow-game` process that outlives the app and records when the game ended.
- internal/backup/ - the library and the settings, the backups of saves, or both in one zip file, and putting them back. Artwork stays out, since it can be fetched again. `folder.go` keeps the backup folder: automatic ones are made when due, a minute after the app starts or when a game ends, never on a repeating timer. The SteamGridDB key stays out.
- internal/saves/ - backs up and puts back the saves of our own games, by the Ludusavi manifest of save locations. Only its first download is waited for; after that it is checked at most weekly in the background, and only scanned for the games asked about.
- internal/awake/ - keeps the screen awake while a game runs
- internal/osrelease/ - which distribution this is, to name the packages to install
- internal/gamepad/ - reads evdev devices
- internal/tray/ - tray icon and its menu
- internal/uihost/ - sits between the app and the UI process, so the UI can end while the app stays. The UI asks for that by exiting with 75.
- internal/sgdb/ - SteamGridDB client
- internal/shellembed/ - the QML tree embedded into the binary (`make sync-shell`, `dist/` is generated)
- internal/qtruntimeembed/ - libdux-qt-runtime.so embedded with `QTRUNTIME=1`. By default an installed one is loaded.

### 2- quickshell

- Common/ - Theme, SettingsData, SettingsDefaults, I18n, Paths
- Services/ - Backend (the socket client), Games, Artwork, Installer, Runners, Downloads, Gamepad, ToastService
- Widgets/ - artwork, buttons, menus and dialog bases that several modules use
- Modules/ - MainWindow and GamePage, with Library/, Dialogs/, Gamepad/ and Settings/ in folders of their own

`shell.qml` hands the app singletons to DCommon at startup. When bumping dux-qml-common, compare the stubs in its `Common/` and `Services/` with ours and add anything new.

### 3- distro

Packages for Arch, Fedora, Debian and Ubuntu. `stage.sh` puts together what they all contain, and each folder only adds what its format needs. All but Arch bundle dux-qt-runtime, which has to be built on the distro it is for. The Packages workflow builds, installs and starts every one of them.

## General Rules

- Keep it simple. Do not overcomplicate things.
- Resource usage matters. This runs beside games. Audit any change for idle CPU, timers, extra processes and retained memory. The window lets go of its artwork while a game runs or ends its whole process, and nothing should poll while idle. Menus and dialogs of the main window go in an `OnDemand`, which builds them when `get()` first asks for them.
- `core` and `quickshell` share the socket protocol. Changing one means checking the other.
- Never modify, move or delete a game's own files. The only exceptions are setting the executable bit, deleting a Windows game's prefix, and putting back a game's saves, each after the user agreed. Saves are backed up before they are replaced, and before a prefix is deleted unless the user turned that off.
- Everything has to work with mouse, keyboard and gamepad. See below.
- QML uses Theme tokens instead of hardcoded colors, spacing or other constants.
- Use the D* widgets in DCommon/ instead of raw ListView/Flickable/ScrollView. Do not edit DCommon/ here, it belongs to dux-qml-common.
- All user-facing text goes through `I18n.tr()`. Keep it short and plain: "F11 toggles fullscreen", not a sentence explaining the feature.
- Go must build and test with `CGO_ENABLED=0`. No cgo dependencies.
- Do not start editing code in response to a question.
- Avoid comments where names and code can say it. If one is needed, keep it to a line or two.
- Use guard statements. Prefer switch/case over if/else chains.
- Tests cover real input and output, use testify, and run sandboxed: no network, no system services, `t.TempDir()`.
- Point out glaring issues we missed.
- No library for a simple problem. Use a modern one for a complex, common problem.
- Never commit, push or open a PR unless explicitly asked to.

## Input and focus

- The backend reads gamepads only while the window is active, so games get them to themselves. The UI turns presses into key events (`KeySender.qml`), and `PadNavigator.qml` decides where they go. `Gamepad.qml` hands presses on after the socket's handler returns, since sending keys runs the event loop and a reply coming in meanwhile would wait in the socket.
- A control the gamepad should reach needs `activeFocusOnTab` or a focusable D* widget, and has to act on Return.
- `PadKeyboard.qml` types into the focused field, which keeps the focus. Pages and dialogs leave `Gamepad.bottomInset` free at the bottom, which the keyboard or the bar of button hints covers. Hints go in that bar (`PadHints.qml`, set in MainWindow), shown only while `Gamepad.hinting`, with buttons drawn by `PadButton`.
- Use `MenuAction` for menu rows, not `DMenuItem`. A `DMenuItem` keeps the focus after a click, so Return runs it again the next time the menu opens.
- A new dialog goes into the `dialogs` list in MainWindow, which the gamepad follows. It moves in the first one open, so a dialog that opens over another comes before it.
- Dropdowns open in a window of their own, so the gamepad changes their value in place: left and right, or A. Left and right go to a control right beside a dropdown instead, so put dropdowns one above the other rather than side by side.

## Names

- `dgames` - binary, socket, config and data folders. `DGAMES_` prefixes the env vars.
- `io.github.allanabiud.DuxGames` - app id and desktop entry
- `dev.duxlabs.games` - icon name. It has to start with `dev.duxlabs.`, Dux Icons only recolors those.

## Common Commands

- `make run` - run against the repo's QML with hot reload
- `make` - release build with the UI embedded
- `make test`, `make fmt`, `make vet`, `make lint`

Do not run `make` and the Go tests at the same time, `make` recreates the embedded files. Test against a copy of the library by setting the `XDG_*_HOME` variables, never the user's own.

## Changelog

Add a line under Unreleased in `CHANGELOG.md` for anything a user would notice. Fixes for things that were never released don't need one.

## Releasing

Rename Unreleased in `CHANGELOG.md` to `## v1.2.3 (date)`, commit, then push a tag of that name. The Packages workflow publishes it as a pre-release with that section as its notes; it becomes a full release once tested, by hand on GitHub. Only when explicitly asked to.

## Commit Messages

Commit messages start with the part they touched, followed by a short lowercase explanation:

gamepad: close menus with the button that opened them
scan: read game names from gog installs

Description only if required, in simple language.
