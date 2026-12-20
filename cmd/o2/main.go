package main

import (
	"os"

	"github.com/openobserve/o2-cli/v2/internal/commands"
)

// Version information set by ldflags during build
var (
	version   = "dev"
	gitCommit = "unknown"
	buildDate = "unknown"
)

func main() {
	// Set version info
	commands.SetVersion(version, gitCommit, buildDate)

	if err := commands.Execute(); err != nil {
		os.Exit(commands.ExitCode(err))
	}
}
