package main

import (
	"os"

	"github.com/standards-lab/go-core/process"

	"github.com/JaimeStill/spike-access-model/internal/standing"
)

func main() {
	os.Exit(run())
}

func run() int {
	ctx, stop := process.SignalContext()
	defer stop()
	return standing.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}
