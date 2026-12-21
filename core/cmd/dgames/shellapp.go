package main

import (
	"context"

	"github.com/allanabiud/dux-games/core/internal/backend"
	"github.com/allanabiud/dux-games/core/internal/qtruntimeembed"
	"github.com/allanabiud/dux-games/core/internal/shellembed"
	"github.com/duxlabs-dev/dux-go/shellapp"
)

const (
	appID     = "dgames"
	envPrefix = "DGAMES"
	desktopID = "io.github.allanabiud.DuxGames"
)

var shellApp = shellapp.New(shellapp.Config{
	ID:         appID,
	EnvPrefix:  envPrefix,
	QSAppID:    desktopID,
	Version:    Version,
	Embedded:   embeddedShell{},
	QtRuntime:  qtruntimeembed.Extract,
	Boot:       bootBackend,
	ShowMethod: "ui.show",
})

func bootBackend(ctx context.Context) (shellapp.Backend, error) {
	return backend.Start(ctx, appID, Version)
}

type embeddedShell struct{}

func (embeddedShell) Available() bool { return shellembed.Available() }

func (embeddedShell) Extract(baseDir string) (string, error) { return shellembed.Extract(baseDir) }

func (embeddedShell) Prune(baseDir, keep string) { shellembed.Prune(baseDir, keep) }
