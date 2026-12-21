package main

import (
	"os"

	"github.com/allanabiud/dux-games/core/internal/qtruntimeembed"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/duxlabs-dev/dux-go/log"
	"github.com/duxlabs-dev/dux-go/qtruntime"
)

var (
	Version   = "dev"
	BuildTime = "unknown"
	Commit    = "unknown"
)

func main() {
	runner.MaybeFollowAndExit()
	log.SetEnvPrefix(envPrefix)
	qtruntime.MaybeRunAndExit(qtruntimeembed.Extract)
	if err := rootCmd.Execute(); err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}
}
