# Contributing

To contribute, fork this repository, make your changes, and open a pull request.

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

## Changelog

Add a line under Unreleased in [CHANGELOG.md](CHANGELOG.md) for anything a user would notice.
