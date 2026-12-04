package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"syscall"
	"time"

	"github.com/dsxack/gitfs/internal/profiling"
	"github.com/dsxack/gitfs/nodes"
	"github.com/go-git/go-billy/v5/osfs"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/go-git/go-git/v5/storage/memory"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
	"github.com/spf13/cobra"
)

type Mount interface {
	Wait()
	Unmount(context.Context) error
}

type MountFunc func(cmd *cobra.Command, source, target string, verbose int) (Mount, error)

func newMountCommand(open MountFunc) *cobra.Command {
	var daemonMode, enablePprof bool
	var verbose int
	cmd := &cobra.Command{
		Use:   "mount <repository> <mountpoint>",
		Short: "Mount git repository into directory",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runMount(cmd, args[0], args[1], open, daemonMode, enablePprof, verbose)
		},
	}
	cmd.Flags().CountVarP(&verbose, "verbose", "v", "enable verbose output")
	cmd.Flags().BoolVarP(&daemonMode, "daemon", "d", false, "run in daemon mode")
	cmd.Flags().BoolVar(&enablePprof, "pprof", false, "enable profiling on a private localhost URL")
	return cmd
}

func runMount(cmd *cobra.Command, source, target string, open MountFunc, daemonMode, enablePprof bool, verbose int) error {
	setupLogger(verbose)
	if daemonMode {
		daemonContext, err := daemonContextByMountPoint(target)
		if err != nil {
			return err
		}
		if enablePprof {
			// The daemon prints a capability URL; use a separate user-only log,
			// rather than appending the URL to the normal group-readable log.
			daemonContext.LogFileName += ".pprof"
			daemonContext.LogFilePerm = 0600
		}
		daemonProcess, err := daemonContext.Reborn()
		if err != nil {
			return fmt.Errorf("unable to run daemon process: %w", err)
		}
		if daemonProcess != nil {
			cmd.Printf("Running in daemon mode, logs could be discovered in %s\n", daemonContext.LogFileName)
			return nil
		}
		defer func() {
			if err := daemonContext.Release(); err != nil {
				cmd.Printf("unable to release daemon process context: %v", err)
			}
		}()
	}

	var profiler *profiling.Server
	if enablePprof {
		var err error
		profiler, err = profiling.Start()
		if err != nil {
			return fmt.Errorf("start pprof: %w", err)
		}
		defer profiler.Close()
	}

	sigC := make(chan os.Signal, 1)
	signal.Notify(sigC, syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer signal.Stop(sigC)
	cmd.Println("Mounting filesystem...")
	mount, err := open(cmd, source, target, verbose)
	if err != nil {
		return err
	}
	cmd.Printf("Filesystem successfully mounted into directory: %s\n", target)
	if profiler != nil {
		cmd.Println("pprof:", profiler.URL())
	}

	done := make(chan struct{})
	go func() {
		mount.Wait()
		close(done)
	}()
	for {
		select {
		case <-done:
			return nil
		case sig := <-sigC:
			switch sig {
			case syscall.SIGTERM, syscall.SIGINT:
				cmd.Println("Received " + sig.String() + ", unmounting...")
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				err := mount.Unmount(ctx)
				cancel()
				if err != nil {
					cmd.Printf("Failed to unmount filesystem: %s\n", err)
					continue
				}
				<-done
				return nil
			case syscall.SIGQUIT:
				cmd.Printf("Go version: %s %s/%s\n", runtime.Version(), runtime.GOOS, runtime.GOARCH)
				_ = pprof.Lookup("goroutine").WriteTo(os.Stdout, 1)
			}
		}
	}
}

type legacyMount struct {
	*fuse.Server
	cleanup func()
}

func (m *legacyMount) Wait() {
	m.Server.Wait()
	m.cleanup()
}

func (m *legacyMount) Unmount(context.Context) error { return m.Server.Unmount() }

func mountLegacy(cmd *cobra.Command, source, target string, verbose int) (Mount, error) {
	repository, err, cleanup := legacyRepository(cmd, source)
	if err != nil {
		return nil, err
	}
	server, err := fs.Mount(target, nodes.NewRootNode(repository), &fs.Options{
		MountOptions: fuse.MountOptions{
			Options: mountOptions(source, target),
			FsName:  fmt.Sprintf("gitfs: %s", filepath.Join(source, git.GitDirName)),
			Name:    "gitfs",
			Debug:   verbose > 2,
		},
	})
	if err != nil {
		cleanup()
		return nil, fmt.Errorf("failed to mount filesystem: %w", err)
	}
	return &legacyMount{Server: server, cleanup: cleanup}, nil
}

func CloneRepository(cmd *cobra.Command, source string) (*git.Repository, error) {
	cmd.Printf("Cloning repository %s into memory\n", source)
	storage := memory.NewStorage()
	repo, err := git.Clone(storage, nil, &git.CloneOptions{
		NoCheckout: true,
		URL:        source,
		Progress:   cmd.OutOrStderr(),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to clone repository: %w", err)
	}
	return repo, nil
}

func legacyRepository(cmd *cobra.Command, repositoryURL string) (*git.Repository, error, func()) {
	dummyCleanup := func() {}

	_, err := os.Stat(repositoryURL)
	if os.IsNotExist(err) {
		repo, err := CloneRepository(cmd, repositoryURL)
		return repo, err, dummyCleanup
	}
	workDirFS := osfs.New(repositoryURL)
	if _, err := workDirFS.Stat(git.GitDirName); err == nil {
		workDirFS, err = workDirFS.Chroot(git.GitDirName)
		if err != nil {
			return nil, fmt.Errorf("failed to chroot to git directory: %w", err), dummyCleanup
		}
	}
	storage := filesystem.NewStorageWithOptions(
		workDirFS,
		cache.NewObjectLRUDefault(),
		filesystem.Options{KeepDescriptors: true},
	)
	cleanup := func() {
		err := storage.Close()
		if err != nil {
			cmd.Println("failed to close storage:", err)
		}
	}
	repository, err := git.Open(storage, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to open repository: %w", err), cleanup
	}
	return repository, nil, cleanup
}

func mountOptions(repositoryPath, mountPoint string) []string {
	var options []string

	//goland:noinspection GoBoolExpressions
	if runtime.GOOS == "darwin" {
		volumeName := fmt.Sprintf(
			"%s (%s)",
			filepath.Base(mountPoint),
			filepath.Base(repositoryPath),
		)
		options = append(options, "volname="+volumeName)
	}

	return options
}

func setupLogger(verboseLevel int) {
	logLevel := slog.LevelError
	if verboseLevel > 0 {
		logLevel = slog.LevelInfo
	}
	if verboseLevel > 1 {
		logLevel = slog.LevelDebug
	}
	logger := slog.New(slog.NewTextHandler(
		os.Stderr,
		&slog.HandlerOptions{
			Level: logLevel,
		},
	))
	slog.SetDefault(logger)
}
