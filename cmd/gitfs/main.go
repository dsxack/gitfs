package main

import (
	"os"

	"github.com/dsxack/gitfs/internal/cli"
)

// Set by release builds with -ldflags -X main.version.
var version string

func main() {
	if err := cli.Run(os.Args[1:], version, nil); err != nil {
		os.Exit(1)
	}
}
