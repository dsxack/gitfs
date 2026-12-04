package backend

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/dsxack/gitfs/internal/fskitview"
	"github.com/hanwen/go-fuse/v3/fs"
	"github.com/hanwen/go-fuse/v3/fskit"
	"github.com/hanwen/go-fuse/v3/fuse"
	"golang.org/x/sys/unix"
)

const Framework = "/Library/Filesystems/macfuse.fs/Contents/Frameworks/MFMount.framework/MFMount"

type Mount struct {
	repository string
	path       string
	fsid       unix.Fsid
	done       chan struct{}
}

func directory(name string) (string, error) {
	absolute, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%q is not a directory", resolved)
	}
	return resolved, nil
}

func Open(source, target string, debug bool) (*Mount, error) {
	if source == "" {
		return nil, fmt.Errorf("choose a repository and a mount folder")
	}
	repo, err := directory(source)
	if err != nil {
		return nil, fmt.Errorf("open local repository: %w", err)
	}
	view, err := fskitview.Open(repo)
	if err != nil {
		return nil, fmt.Errorf("open Git repository: %w", err)
	}
	return MountView(repo, target, view, debug)
}

// MountView owns the view and closes it either on failure or after unmount.
func MountView(source, target string, view *fskitview.View, debug bool) (_ *Mount, err error) {
	defer func() {
		if err != nil {
			err = errors.Join(err, view.Close())
		}
	}()
	if target == "" {
		return nil, fmt.Errorf("choose a mount folder")
	}
	target, err = directory(target)
	if err != nil {
		return nil, fmt.Errorf("open mount folder: %w", err)
	}
	if !fskit.Available() {
		return nil, fmt.Errorf("macFUSE with FSKit is required; install macFUSE 5.5 or later, then quit and reopen GitFS")
	}
	folder, err := os.Open(target)
	if err != nil {
		return nil, err
	}
	_, err = folder.Readdirnames(1)
	_ = folder.Close()
	if !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("mount folder %q is not empty", target)
	}

	server, err := fskit.Mount(target, newRoot(view), &fs.Options{MountOptions: fuse.MountOptions{
		Options:       []string{"ro", "nosuid", "nodev"},
		FsName:        "GitFS",
		Name:          "gitfs",
		MaxBackground: 8,
		Debug:         debug,
	}})
	if err != nil {
		return nil, fmt.Errorf("mount via macFUSE FSKit: %w", err)
	}
	var stat unix.Statfs_t
	if err := unix.Statfs(target, &stat); err != nil {
		return nil, errors.Join(err, server.Unmount())
	}
	if unix.ByteSliceToString(stat.Mntonname[:]) != target || stat.Flags&unix.MNT_RDONLY == 0 {
		return nil, errors.Join(fmt.Errorf("macFUSE did not create the expected read-only mount"), server.Unmount())
	}
	mount := &Mount{repository: source, path: target, fsid: stat.Fsid, done: make(chan struct{})}
	go func() {
		defer close(mount.done)
		server.Wait()
		if err := view.Close(); err != nil {
			log.Printf("close Git repository: %v", err)
		}
	}()
	return mount, nil
}

func (m *Mount) Repository() string { return m.repository }
func (m *Mount) Path() string       { return m.path }
func (m *Mount) Wait()              { <-m.done }

func (m *Mount) Unmount(ctx context.Context) error {
	var stat unix.Statfs_t
	if err := unix.Statfs(m.path, &stat); err != nil {
		return err
	}
	if unix.ByteSliceToString(stat.Mntonname[:]) != m.path || stat.Fsid != m.fsid {
		return fmt.Errorf("the original GitFS volume is no longer mounted at %q", m.path)
	}
	if output, err := exec.CommandContext(ctx, "/sbin/umount", m.path).CombinedOutput(); err != nil {
		return fmt.Errorf("unmount %q: %w: %s", m.path, err, output)
	}
	return nil
}
