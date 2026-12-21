package main

import (
	"os"

	"github.com/allanabiud/dux-games/core/internal/compat"
	"github.com/allanabiud/dux-games/core/internal/qtruntimeembed"
	"github.com/allanabiud/dux-games/core/internal/runner"
	"github.com/allanabiud/dux-games/core/internal/uihost"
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
	compat.MaybeCheckVulkanAndExit()
	uihost.MaybeRunAndExit()
	log.SetEnvPrefix(envPrefix)
	qtruntime.MaybeRunAndExit(qtruntimeembed.Extract)
	if err := rootCmd.Execute(); err != nil {
		log.Errorf("%v", err)
		os.Exit(1)
	}
}
