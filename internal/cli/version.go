package cli

import (
	"fmt"
	"github.com/spf13/cobra"
	"runtime/debug"
)

func newVersionCommand(version string) *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			cmd.Println(getVersionString(version))
		},
	}
}

func getVersionString(version string) string {
	if version != "" {
		return fmt.Sprintf("gitfs: v%s", version)
	}

	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "gitfs: unknown version"
	}

	return fmt.Sprintf("gitfs: %s", info.Main.Version)
}
