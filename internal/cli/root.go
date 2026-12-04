package cli

import "github.com/spf13/cobra"

// Run executes the same CLI for the packaged macOS app and the legacy binary.
// A nil mount selects the original FUSE backend.
func Run(args []string, version string, mount MountFunc) error {
	root := &cobra.Command{Use: "gitfs"}
	root.SetArgs(args)
	if mount == nil {
		mount = mountLegacy
	}
	root.AddCommand(newMountCommand(mount), umountCmd, newVersionCommand(version))
	return root.Execute()
}
