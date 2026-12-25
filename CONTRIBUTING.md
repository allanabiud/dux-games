# Contributing

Thanks for helping. For a bug or an idea, open an [issue](https://github.com/allanabiud/dux-games/issues/new/choose); for a question, start a [discussion](https://github.com/allanabiud/dux-games/discussions). For anything larger than a fix, open an issue first, so the work fits where the project is going.

To contribute code, fork this repository, make your changes on a branch, and open a pull request against `main`. CI builds, lints and tests it, and it is merged once it passes and has been reviewed.

Everyone taking part follows the [code of conduct](CODE_OF_CONDUCT.md). Report a vulnerability privately, as [SECURITY.md](SECURITY.md) says.

## Setup

Clone with submodules. The shared widget library ([dux-qml-common](https://github.com/duxlabs-dev/dux-qml-common)) is at `dux-qml-common/` and symlinked into `quickshell/DCommon`, and the runtime ([dux-qt-runtime](https://github.com/duxlabs-dev/dux-qt-runtime)) is at `dux-qt-runtime/`:

```bash
git clone --recurse-submodules https://github.com/allanabiud/dux-games.git
# or, in an existing clone:
git submodule update --init
```

Install [prek](https://prek.j178.dev/), then turn on the pre-commit hooks:

```bash
prek install
```

They run `gofmt -s`, `go vet`, `go mod tidy` and the Go tests for changes under `core/`, plus whitespace and YAML checks.

## Running

```bash
make run    # Loads quickshell/ from the repo, with hot reload
make test
make lint
```

`make run` uses your real library. To try things on a separate one, set `XDG_DATA_HOME`, `XDG_CONFIG_HOME`, `XDG_STATE_HOME` and `XDG_CACHE_HOME` to other folders. Close a running `dgames` first (`dgames kill`), otherwise `make run` only shows its window.

## Shared code

`quickshell/DCommon/` belongs to dux-qml-common and is used by all the Dux Labs apps. Send changes to it there, then bump the submodule here with `make update-common`. `make update-qtruntime` does the same for the runtime.

## Translations

Each language is a file in `quickshell/translations`, named by its code: `de.json`, or `pt_BR.json` for a region. Copy `template.json` and fill in the texts you know; an empty one stays in English. After changing text in the UI, run `scripts/translations.py` to update the template and add new texts to every language. `DGAMES_LANGUAGE=de dgames` tries a language without changing the system's.

## Changelog

Add a line under Unreleased in [CHANGELOG.md](CHANGELOG.md) for anything a user would notice.

## Guidelines

The full list is in [AGENTS.md](AGENTS.md). The ones most often missed:

- **It runs beside games.** Nothing may poll or run on a timer while the app is idle. Check a change for idle CPU, extra processes and memory it keeps.
- **A game's own files are never changed**, moved or deleted, except setting the executable bit, deleting a prefix made for one game, and putting back a game's saves, each after the user agreed.
- **Mouse, keyboard and gamepad.** Everything has to work with all three. A control the gamepad should reach needs `activeFocusOnTab` or a focusable D* widget, and acts on Return.
- **QML** uses Theme tokens instead of fixed colors, spacing or sizes, and the D* widgets instead of raw ListView, Flickable or ScrollView. User-facing text goes through `I18n.tr()`, short and plain.
- **Go** builds and tests with `CGO_ENABLED=0`. Tests use testify and `t.TempDir()`, and reach no network or system services.
- **`core` and `quickshell` share the socket protocol**, so changing one means checking the other.

## Commit messages

Start with the part the change touches, then a short lowercase explanation:

```
gamepad: close menus with the button that opened them
scan: read game names from gog installs
```

Add a description only when it is needed, in simple language. Keep one change to a commit, so a pull request reads as a list of steps.
