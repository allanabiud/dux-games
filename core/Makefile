BINARY_NAME=dgames
SOURCE_DIR=cmd/$(BINARY_NAME)
BUILD_DIR=bin
SHELL_SRC=../quickshell
EMBED_DIR=internal/shellembed/dist

GO=go

BASE_VERSION=$(or $(shell git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//'),0.0.0)
COMMIT_COUNT=$(shell git rev-list --count HEAD 2>/dev/null || echo "0")
COMMIT_HASH=$(shell git rev-parse --short=8 HEAD 2>/dev/null || echo "unknown")
VERSION?=$(BASE_VERSION)+git$(COMMIT_COUNT).$(COMMIT_HASH)
BUILD_TIME?=$(shell date -u '+%Y-%m-%d_%H:%M:%S')
COMMIT?=$(COMMIT_HASH)

BUILD_LDFLAGS=-ldflags='-s -w -X main.Version=$(VERSION) -X main.BuildTime=$(BUILD_TIME) -X main.Commit=$(COMMIT)'

.PHONY: all build dev qtruntime clean-qtruntime sync-shell clean test fmt vet lint deps help

all: build

# QTRUNTIME=1 builds the runtime from the dux-qt-runtime submodule and embeds it in the binary.
# With the default QTRUNTIME=0 the binary loads an installed libdux-qt-runtime.so.0 at runtime.
QTRUNTIME ?= $(or $(QTBASE),0)
QTRUNTIME_SRC ?= ../dux-qt-runtime
QTRUNTIME_BUILD ?= build/dux-qt-runtime
QTRUNTIME_LIB = $(QTRUNTIME_BUILD)/src/libdux-qt-runtime.so.0
QTRUNTIME_EMBED_DIR = internal/qtruntimeembed/lib
ifeq ($(QTRUNTIME),0)
QTRUNTIME_DEP =
QTRUNTIME_TAG =
else
QTRUNTIME_DEP = qtruntime
QTRUNTIME_TAG = withqtruntime
endif

qtruntime:
	@test -f $(QTRUNTIME_SRC)/CMakeLists.txt || { echo "dux-qt-runtime missing: run git submodule update --init"; exit 1; }
	@test -f $(QTRUNTIME_BUILD)/build.ninja || cmake -S $(QTRUNTIME_SRC) -B $(QTRUNTIME_BUILD) -GNinja -DCMAKE_BUILD_TYPE=Release -DDUX_QT_BASE_COMPAT=OFF \
		-DDISTRIBUTOR=$(BINARY_NAME)-source -DGIT_REVISION=$$(git -C $(QTRUNTIME_SRC) rev-parse --short=8 HEAD 2>/dev/null || echo unknown) $(QTRUNTIME_FLAGS)
	cmake --build $(QTRUNTIME_BUILD)
	@mkdir -p $(QTRUNTIME_EMBED_DIR)
	@strip --strip-unneeded -o $(QTRUNTIME_EMBED_DIR)/libdux-qt-runtime.so.0 $(QTRUNTIME_LIB)
	@sha256sum $(QTRUNTIME_EMBED_DIR)/libdux-qt-runtime.so.0 | cut -c1-16 > $(QTRUNTIME_EMBED_DIR)/.dankrev

clean-qtruntime:
	@rm -rf $(QTRUNTIME_BUILD)

# tar -h follows the DCommon symlink into the submodule, go:embed rejects symlinks.
sync-shell:
	@test -f $(SHELL_SRC)/DCommon/Widgets/DIcon.qml || { echo "DCommon missing: run git submodule update --init"; exit 1; }
	@rm -rf $(EMBED_DIR)
	@mkdir -p $(EMBED_DIR)
	@tar -C $(SHELL_SRC) --exclude=.qmlls.ini -chf - . | tar -C $(EMBED_DIR) -xf -
	@cd $(EMBED_DIR) && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 sha256sum | sha256sum | cut -c1-16 > .dankrev

build: sync-shell $(QTRUNTIME_DEP)
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -tags 'withshell $(QTRUNTIME_TAG)' $(BUILD_LDFLAGS) -o $(BUILD_DIR)/$(BINARY_NAME) ./$(SOURCE_DIR)
	@echo "Build complete: $(BUILD_DIR)/$(BINARY_NAME)"

dev: $(QTRUNTIME_DEP)
	@mkdir -p $(BUILD_DIR)
	CGO_ENABLED=0 $(GO) build -tags '$(QTRUNTIME_TAG)' -o $(BUILD_DIR)/$(BINARY_NAME) ./$(SOURCE_DIR)

clean:
	@rm -rf $(BUILD_DIR) $(EMBED_DIR) $(QTRUNTIME_EMBED_DIR)

test:
	CGO_ENABLED=0 $(GO) test ./...

fmt:
	$(GO) fmt ./...

vet:
	CGO_ENABLED=0 $(GO) vet ./...

lint:
	$(GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.14.0 run

deps:
	$(GO) mod tidy
	$(GO) mod download

help:
	@echo "Targets: build dev qtruntime clean-qtruntime sync-shell clean test fmt vet lint deps"
	@echo "QTRUNTIME=1 embeds dux-qt-runtime from the submodule; by default $(BINARY_NAME) needs an installed dux-qt-runtime"
