# Dux Games

<div align="center">
  <img src="assets/dev.duxlabs.games.svg" alt="Dux Games" width="160">

### A launcher for Linux native games

Built with [dux-qt-runtime](https://github.com/duxlabs-dev/dux-qt-runtime) and [Go](https://go.dev/)

<img src="assets/screenshots/carousel.webp" alt="The carousel view" width="900">

</div>

Dux Games is a standalone game launcher for Linux. It looks and feels like the rest of the dux desktop and picks up Dux Shell's colors when DMS is running, but it works fine on its own. Not affiliated with [Dux Labs](https://duxlabs.dev).

## Features

**Game library**
Import from your games folders, Lutris, Steam and Heroic, or add games one by one. Search, sort and hide games, put them in collections, and see your playtime.

**Views**
Covers, banners, icons and a carousel, with a page for each game.

**Artwork**
Covers, banners, logos and icons from [SteamGridDB](https://www.steamgriddb.com). Needs a free API key.

**Steam**
Add any game to Steam, with its artwork. Steam starts it through Dux Games, so its settings and playtime stay here.

**Gamepad support**
Browse and play with Xbox, PlayStation and Nintendo controllers.

**System tray**
Close to the tray while you play, and stop or start games from there.

**Windows games**
Played through Wine or Proton, with each game in its own prefix. GE-Proton and Proton-CachyOS builds are downloaded and updated from the settings and started by [umu-launcher](https://github.com/Open-Wine-Components/umu-launcher), which needs Python. Games on Wine get [DXVK](https://github.com/doitsujin/dxvk) where Vulkan works. A Linux game that doesn't open can be started in the Steam runtime instead, through umu as well.

**Game installers**
Runs Windows and Linux installers and adds the game they leave behind. Windows games can get patches, DLL overrides and Wine's own settings later.

**Launch options**
Arguments, working folder and environment variables for each game, and MangoHud, GameMode or gamescope.

## Screenshots

| Covers | Banners |
| --- | --- |
| <img src="assets/screenshots/library.webp" alt="The covers view"> | <img src="assets/screenshots/banners.webp" alt="The banners view"> |

| Game page | Settings |
| --- | --- |
| <img src="assets/screenshots/game.webp" alt="The page of a game"> | <img src="assets/screenshots/settings.webp" alt="The appearance settings"> |

## Installation

Download the package for your distro from the [latest release](https://github.com/allanabiud/dux-games/releases/latest), then install it from the folder it is in:

| Distro | Command |
| --- | --- |
| Arch | `sudo pacman -U ./dux-games-*.pkg.tar.zst` |
| Fedora | `sudo dnf install ./dux-games-*.rpm` |
| Debian 13, Ubuntu 26.04 | `sudo apt install ./dux-games_*.deb` |

### From source

You need Go and dux-qt-runtime (the `dux-qt-runtime` package, `libdux-qt-runtime0` on Debian and Ubuntu).

```bash
git clone --recurse-submodules https://github.com/allanabiud/dux-games.git
cd dux-games
make
sudo make install
```

This installs to `/usr/local`. Use `make install PREFIX=~/.local` to install for your user only, and `make uninstall` with the same prefix to remove it.

Without the package, `make QTRUNTIME=1` builds and embeds dux-qt-runtime. See its [build dependencies](https://github.com/duxlabs-dev/dux-qt-runtime/blob/master/BUILD.md#dependencies).

On Debian and Ubuntu, gamepads also need `qml6-module-qttest`.

## Usage

```bash
dgames                          # Open the window
dgames restart
dgames kill
dgames ipc games.list           # Print the library as JSON
dgames ipc games.launch id=<id> # Start a game
dgames ipc games.stop id=<id>   # Stop it
```

### Keyboard

| Key | Action |
| --- | --- |
| Arrow keys, `Enter` | Move around and open a game |
| `Menu` or `Shift+F10` | Options for the selected game |
| `Ctrl+F` | Search |
| `Ctrl+1` to `Ctrl+4` | Covers, banners, icons, carousel |
| `Esc` | Clear the search, or go back |
| `F11` | Fullscreen |
| `Ctrl+Q` | Close the window |

### Gamepad

| Xbox | PlayStation | Nintendo | Action |
| --- | --- | --- | --- |
| D-pad, left stick | D-pad, left stick | D-pad, left stick | Move |
| A | ✕ | A | Select |
| B | ○ | B | Back |
| X | □ | Y | Play |
| Y | △ | X | Game options |
| LB, RB | L1, R1 | L, R | Previous and next tab |
| LT, RT | L2, R2 | ZL, ZR | Previous and next collection |
| Right stick click | R3 | Right stick click | Search |
| Start | Options | + | Settings |
| Back | Create | − | Menu: hidden games, fullscreen, close |

A on a text field opens an on-screen keyboard. Picking files needs a keyboard or mouse.

## Files

| Path | Content |
| --- | --- |
| `~/.local/share/dgames` | `library.json`, the artwork, and the prefixes and Proton builds for Windows games |
| `~/.config/dgames` | Settings and the SteamGridDB key |
| `~/.local/state/dgames/logs` | Game logs, when turned on in the settings |
| `~/.cache/dgames` | Thumbnails and unfinished downloads |

## Repository Structure

```
dux-games/
├── core/               # Go backend and the dgames CLI
│   ├── cmd/dgames/     # CLI commands and the entrypoint
│   └── internal/       # Library, scanner, runner, gamepads, SteamGridDB, IPC
├── quickshell/         # The UI
│   ├── Common/         # Theme, settings, paths
│   ├── Services/       # Bridges to the backend
│   ├── Widgets/        # Pieces used in several places
│   └── Modules/        # Window, library, game page, dialogs, gamepad, settings
├── dux-qml-common/     # Shared widget library (submodule, linked as quickshell/DCommon)
├── dux-qt-runtime/     # UI runtime (submodule, only built with QTRUNTIME=1)
├── distro/             # Arch, Fedora, Debian and Ubuntu packages
└── assets/             # Icons, desktop entry and screenshots
```

## Development

```bash
make run    # Build and run against the repo's QML, with hot reload
make test   # Go tests
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for setup and [CHANGELOG.md](CHANGELOG.md) for what changed.

## Credits

- [dux-app-starter](https://github.com/duxlabs-dev/dux-app-starter) and [dux-files](https://github.com/duxlabs-dev/dux-files) by [duxlabs-dev](https://github.com/duxlabs-dev) (MIT), which this is built from
- [Dux Music](https://github.com/Conava/dux-music) by [Conava](https://github.com/Conava) (MIT), which the tray icon is based on
- Game Hub in [dankapps](https://github.com/JDKamalakar/dankapps) by [JDKamalakar](https://github.com/JDKamalakar), for the idea

## License

MIT License - See [LICENSE](LICENSE) for details.
