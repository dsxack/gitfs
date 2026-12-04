package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

type completedMount struct{}

func (completedMount) Wait()                         {}
func (completedMount) Unmount(context.Context) error { return nil }

func TestMountCLIProfilingIsOptIn(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		calls := 0
		cmd := newMountCommand(func(_ *cobra.Command, source, target string, verbose int) (Mount, error) {
			calls++
			if source != "repo" || target != "mount" || verbose != 2 {
				t.Fatalf("unexpected mount arguments: %q, %q, %d", source, target, verbose)
			}
			return completedMount{}, nil
		})
		args := []string{"-vv", "repo", "mount"}
		if enabled {
			args = append(args, "--pprof")
		}
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if calls != 1 || strings.Contains(out.String(), "pprof: http://127.0.0.1:") != enabled {
			t.Fatalf("calls=%d, incorrect profiling state for enabled=%t", calls, enabled)
		}
	}
}
