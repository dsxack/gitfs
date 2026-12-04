# gitfs

[![golangci-lint](https://github.com/dsxack/gitfs/actions/workflows/golangci-lint.yml/badge.svg)](https://github.com/dsxack/gitfs/actions/workflows/golangci-lint.yml)
[![Go package](https://github.com/dsxack/gitfs/actions/workflows/go-test.yml/badge.svg)](https://github.com/dsxack/gitfs/actions/workflows/go-test.yml)
[![codecov](https://codecov.io/gh/dsxack/gitfs/branch/master/graph/badge.svg?token=JG8wPYoqAq)](https://codecov.io/gh/dsxack/gitfs)

FUSE filesystem for browsing contents of git repositories revisions.

[![asciicast](banner.gif)](https://asciinema.org/a/574704)

### Requirements

- Linux or macOS
- Installed fuse library (libfuse-dev on Debian/Ubuntu) or [macFUSE](https://osxfuse.github.io/) on macOS

### Install

The legacy CLI published through Homebrew does not include the new macOS
FSKit backend. For the unified macOS build, see [macOS app and menu bar](#macos-app-and-menu-bar-fskit-via-macfuse) below.

with Homebrew
```sh
brew install dsxack/tap/gitfs
```

or with Go
```sh
go install github.com/dsxack/gitfs/cmd/gitfs@latest
```

### Usage

Mount
```sh
gitfs mount <repository url> <mountpoint>
```

Mounting local repository
```sh
gitfs mount /home/dsxack/work/project /mnt/project
```

Mounting remote repository (repository will be cloned into memory)
```sh
gitfs mount https://github.com/dsxack/go /mnt/go
```

Mount in daemon mode
```sh
gitfs mount -d <repository> <mountpoint>
```

Umount previously mounted in daemon mode filesystem
```sh
gitfs umount <mountpoint>
```

Mount with verbose logging for debugging reasons
```sh
# Info
gitfs mount https://github.com/dsxack/go /mnt/go -v

# Debug
gitfs mount https://github.com/dsxack/go /mnt/go -vv

# Trace
gitfs mount https://github.com/dsxack/go /mnt/go -vvv
```

### License

[MIT](LICENSE)

### macOS app and menu bar (FSKit via macFUSE)

On macOS 26 or newer, the GitFS app mounts a local Git repository read-only as a
normal directory. The Go/Wails menu-bar app uses macFUSE's **FSKit backend**.
It does not load the macFUSE kernel extension and does not bundle its own
filesystem extension. The Linux CLI and its Go 1.21 / go-fuse v2 dependencies
are unchanged.

Install [macFUSE 5.5 or newer](https://macfuse.github.io/) and approve **macFUSE**
under **System Settings → General → Login Items & Extensions → File System
Extensions** when macOS asks. Do not change Startup Security for this backend.
GitFS rebuilds do not replace the independently signed macFUSE extension.

Build the app on a Mac with Go 1.26+ and the Command Line Tools:

```sh
./macos/build.sh
open dist/macos/GitFS.app
```

Choose a local repository and an existing empty mount folder. The menu-bar
icon can reopen the window, reveal the mounted directory, or unmount it. Quit
GitFS and use `./macos/build.sh --update` to replace it at the same path. Keep
the app running while the mount is in use. The legacy root CLI is not used by
the macOS app. The FSKit integration uses go-fuse v3 (currently a prerelease)
only in the macOS app module.

The same macOS executable also provides the CLI through the `gitfs` link
created alongside the app. It uses the same macFUSE/FSKit backend as the window:

```sh
./dist/macos/gitfs mount /path/to/repository /path/to/empty-folder
./dist/macos/gitfs mount --pprof /path/to/repository /path/to/empty-folder
```

With `--pprof`, use the URL printed after mounting (in the log in daemon
mode), for example `go tool pprof "${URL}profile?seconds=15"`, where `URL` is
the complete printed URL including its trailing slash. The app window can also turn on **Enable local
pprof** and show the URL. Profiling is off by default, listens only on
`127.0.0.1`, and stops when disabled or when the process exits. Keep the
token in the URL private.
