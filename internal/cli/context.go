package cli

import (
	"crypto/md5"
	"fmt"
	"github.com/mitchellh/go-homedir"
	"github.com/sevlyar/go-daemon"
	"os"
	"path/filepath"
)

func daemonContextByMountPoint(mountPoint string) (daemon.Context, error) {
	userHomeDir, err := homedir.Dir()
	if err != nil {
		return daemon.Context{}, fmt.Errorf("failed to get user home path: %w", err)
	}
	homeDir := filepath.Join(userHomeDir, ".gitfs")
	logsDir, pidsDir := filepath.Join(homeDir, "logs"), filepath.Join(homeDir, "pids")
	for _, dir := range []string{logsDir, pidsDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return daemon.Context{}, fmt.Errorf("failed to create daemon directory: %w", err)
		}
	}
	mountPoint, err = filepath.Abs(mountPoint)
	if err != nil {
		return daemon.Context{}, fmt.Errorf("unable to get absolute path for '%s': %w", mountPoint, err)
	}

	return daemon.Context{
		PidFileName: pidFileName(pidsDir, mountPoint),
		PidFilePerm: 0644,
		LogFileName: logFileName(logsDir, mountPoint),
		LogFilePerm: 0640,
		WorkDir:     "./",
		Args:        os.Args,
	}, nil
}

func mountPointHash(mountPoint string) string {
	hash := md5.Sum([]byte(mountPoint))
	return fmt.Sprintf("%x", hash)
}

func pidFileName(pidsDir, mountPoint string) string {
	return fmt.Sprintf("%s/%s-%s.pid", pidsDir, filepath.Base(mountPoint), mountPointHash(mountPoint))
}

func logFileName(logsDir, mountPoint string) string {
	return fmt.Sprintf("%s/%s-%s.log", logsDir, filepath.Base(mountPoint), mountPointHash(mountPoint))
}
