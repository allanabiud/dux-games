# Dux Games

<div align="center">
  <img src="assets/dev.duxlabs.games.svg" alt="Dux Games" width="160">

### A game launcher for Linux

Built with [dux-qt-runtime](https://github.com/duxlabs-dev/dux-qt-runtime) and [Go](https://go.dev/)

<img src="assets/screenshots/carousel.webp" alt="The carousel view" width="900">

</div>

Your Linux and Windows games in one place, with those from Steam, Lutris and Heroic. Uses Dux Shell's colors when it runs, and works without it. Not affiliated with [Dux Labs](https://duxlabs.dev).

## Features

**Game library**
Import from your games folders, Steam, Lutris and Heroic, or add games one by one. Search, sort and hide games, put them in collections, and see your playtime.

**Views**
Covers, banners, icons, a list and a carousel, with the chosen game in a bar below them, a page for each game with a gamepad, and tabs for your collections.

**Artwork**
Covers, banners, logos and icons from [SteamGridDB](https://www.steamgriddb.com). Needs a free API key.

**Windows games**
Played through Wine or Proton, with each game in its own prefix. Get and update GE-Proton and Proton-CachyOS from the settings.

**Game installers**
Runs Windows and Linux installers and adds the game they leave behind.

**Steam**
Add any game to Steam, with its artwork.

**Saves**
Backs up the saves of a game when it ends and puts them back when asked, for games it starts itself. Where games save comes from the [Ludusavi manifest](https://github.com/mtkennerly/ludusavi-manifest), and you can add the folder of any game it misses.

**Gamepad support**
Browse and play with Xbox, PlayStation and Nintendo controllers.

**System tray**
Close to the tray while you play, and stop or start games from there.

**Launch options**
Arguments and environment variables for each game, with MangoHud, GameMode, gamescope or the Steam runtime.

**Backup**
Keep your library, collections, settings and game saves in one file, by hand or every day, week or month, and restore them.

## Not planned

Dux Games is a launcher for the games you already have, not a store client. It won't sign in to stores, list or download the games you own on them, or set up store launchers like Battle.net, the EA app or Ubisoft Connect.

## Screenshots

| Covers | Banners |
| --- | --- |
| <img src="assets/screenshots/library.webp" alt="The covers view"> | <img src="assets/screenshots/banners.webp" alt="The banners view"> |

| Game page | Settings |
| --- | --- |
| <img src="assets/screenshots/game.webp" alt="The page of a game"> | <img src="assets/screenshots/settings.webp" alt="The runner settings"> |

## Installation

Download the package for your distro from the newest [release](https://github.com/allanabiud/dux-games/releases), then install it from the folder it is in:

| Distro | Command |
| --- | --- |
| Arch | `sudo pacman -U ./dux-games-*.pkg.tar.zst` |
| Fedora | `sudo dnf install ./dux-games-*.rpm` |
| Debian 13, Ubuntu 26.04 | `sudo apt install ./dux-games_*.deb` |

<details>
<summary><b>Build from source</b></summary>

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

Proton needs Python, for [umu-launcher](https://github.com/Open-Wine-Components/umu-launcher).

</details>

## Usage

```bash
dgames                          # Open the window
dgames restart
dgames kill
dgames ipc games.list           # Print the library as JSON
dgames ipc games.launch id=<id> # Start a game
dgames ipc games.stop id=<id>   # Stop it
```

<details>
<summary><b>Keyboard</b></summary>

| Key | Action |
| --- | --- |
| Arrow keys | Move through the games |
| `Tab`, `Shift+Tab` | Move between the search, the tabs, the games and the bar below them |
| `Enter`, double-click | Show the game in the bar, then play it; a double-click plays it at once |
| `F2`, `Delete` | Edit or remove the selected game |
| `F9` | Show or hide the bar with the selected game |
| `Menu` or `Shift+F10` | Options for the selected game |
| `Ctrl+F`, or just type | Search |
| `Ctrl+1` to `Ctrl+5` | Covers, banners, icons, list, carousel |
| `Ctrl` with `+` and `−` or the wheel, `Ctrl+0` | Artwork size, and back to the usual |
| `Esc`, the mouse's back button | Close the menu, clear the search, or go back |
| `F11` | Fullscreen |
| `Ctrl+Q` | Close the window |

</details>

<details>
<summary><b>Gamepad</b></summary>

| Xbox | PlayStation | Nintendo | Action |
| --- | --- | --- | --- |
| D-pad, left stick | D-pad, left stick | D-pad, left stick | Move |
| A | ✕ | A | Select |
| B | ○ | B | Back |
| X | □ | Y | Play |
| Y | △ | X | Game options |
| LB, RB | L1, R1 | L, R | Previous and next tab |
| LT, RT | L2, R2 | ZL, ZR | Previous and next view |
| Right stick click | R3 | Right stick click | Search |
| Start | Options | + | Settings |
| Back | Create | − | Menu: library, settings, fullscreen, close |

A on a text field opens an on-screen keyboard. Picking files needs a keyboard or mouse.

</details>

## More

<details>
<summary><b>Files</b></summary>

| Path | Content |
| --- | --- |
| `~/.local/share/dgames` | `library.json`, the artwork, the backups of saves, and the prefixes and Proton builds for Windows games |
| `~/.config/dgames` | Settings and the SteamGridDB key |
| `~/.local/state/dgames/logs` | Game logs, when turned on in the settings |
| `~/Backups/Dux Games` | Backups, unless another folder is chosen |
| `~/.cache/dgames` | Thumbnails, unfinished downloads and the list of save locations |

</details>

<details>
<summary><b>Repository structure</b></summary>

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

</details>

<details>
<summary><b>Development</b></summary>

```bash
make run    # Build and run against the repo's QML, with hot reload
make test   # Go tests
```

See [CONTRIBUTING.md](CONTRIBUTING.md) for setup and [CHANGELOG.md](CHANGELOG.md) for what changed.

</details>

## Credits

- [dux-app-starter](https://github.com/duxlabs-dev/dux-app-starter) and [dux-files](https://github.com/duxlabs-dev/dux-files) by [duxlabs-dev](https://github.com/duxlabs-dev) (MIT), which this is built from
- [Dux Music](https://github.com/Conava/dux-music) by [Conava](https://github.com/Conava) (MIT), which the tray icon is based on
- The [Ludusavi manifest](https://github.com/mtkennerly/ludusavi-manifest) by [mtkennerly](https://github.com/mtkennerly) (MIT), from [PCGamingWiki](https://www.pcgamingwiki.com), for where games keep their saves
- [Input Prompts](https://kenney.nl/assets/input-prompts) by [Kenney](https://kenney.nl) (CC0), the gamepad buttons
- Game Hub in [dankapps](https://github.com/JDKamalakar/dankapps) by [JDKamalakar](https://github.com/JDKamalakar), for the idea

## License

MIT License - See [LICENSE](LICENSE) for details.
