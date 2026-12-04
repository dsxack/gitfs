package main

import (
	"os"

	"github.com/dsxack/gitfs/internal/cli"
	"github.com/dsxack/gitfs/internal/fskitview"
	"github.com/dsxack/gitfs/macos/app/backend"
	"github.com/spf13/cobra"
)

func mountFromCLI(cmd *cobra.Command, source, target string, verbose int) (cli.Mount, error) {
	if _, err := os.Stat(source); source != "" && os.IsNotExist(err) {
		repo, err := cli.CloneRepository(cmd, source)
		if err != nil {
			return nil, err
		}
		return backend.MountView(source, target, fskitview.New(repo), verbose > 2)
	}
	return backend.Open(source, target, verbose > 2)
}
