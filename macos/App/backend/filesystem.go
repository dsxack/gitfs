package backend

import (
	"context"
	"path"
	"strings"
	"sync"
	"syscall"

	"github.com/dsxack/gitfs/internal/fskitview"
	"github.com/hanwen/go-fuse/v3/fs"
	"github.com/hanwen/go-fuse/v3/fuse"
)

type tree struct {
	view *fskitview.View
	mu   sync.Mutex
	ids  map[string]uint64
}

func (t *tree) inode(name string) uint64 {
	t.mu.Lock()
	defer t.mu.Unlock()
	id, exists := t.ids[name]
	if !exists {
		id = uint64(len(t.ids)) + 2
		t.ids[name] = id
	}
	return id
}

type node struct {
	fs.Inode
	tree *tree
	name string
}

var (
	_ fs.NodeLookuper  = (*node)(nil)
	_ fs.NodeGetattrer = (*node)(nil)
	_ fs.NodeReaddirer = (*node)(nil)
	_ fs.NodeReader    = (*node)(nil)
	_ fs.NodeOpener    = (*node)(nil)
	_ fs.FileReleaser  = (*openFile)(nil)
)

func newRoot(view *fskitview.View) *node {
	return &node{tree: &tree{view: view, ids: make(map[string]uint64)}}
}

func attr(out *fuse.Attr, info fskitview.Info) {
	out.Mode = info.Mode
	out.Size = info.Size
	out.Blocks = (info.Size + 511) / 512
	out.Mtime = uint64(max(info.Modified, 0))
	out.Nlink = 1
	if out.Mode&syscall.S_IFMT == syscall.S_IFDIR {
		out.Nlink = 2
	}
}

func (n *node) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
		return nil, syscall.ENOENT
	}
	child := path.Join(n.name, name)
	info, status := n.tree.view.Stat(child)
	if status != 0 {
		return nil, status
	}
	attr(&out.Attr, info)
	return n.NewInode(ctx, &node{tree: n.tree, name: child}, fs.StableAttr{Ino: n.tree.inode(child), Mode: info.Mode & syscall.S_IFMT}), 0
}

func (n *node) Getattr(_ context.Context, _ fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	info, status := n.tree.view.Stat(n.name)
	if status == 0 {
		attr(&out.Attr, info)
	}
	return status
}

func (n *node) Readdir(_ context.Context) (fs.DirStream, syscall.Errno) {
	entries, status := n.tree.view.List(n.name)
	if status != 0 {
		return nil, status
	}
	out := make([]fuse.DirEntry, 0, len(entries))
	for _, entry := range entries {
		name := entry.Name
		mode := uint32(syscall.S_IFREG)
		if entry.Directory {
			mode = syscall.S_IFDIR
		}
		out = append(out, fuse.DirEntry{Name: name, Mode: mode, Ino: n.tree.inode(path.Join(n.name, name))})
	}
	return fs.NewListDirStream(out), 0
}

type openFile struct{ file *fskitview.File }

func (f *openFile) Release(_ context.Context) syscall.Errno { return f.file.Close() }

func (n *node) Open(_ context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	if flags&syscall.O_ACCMODE != syscall.O_RDONLY {
		return nil, 0, syscall.EROFS
	}
	file, status := n.tree.view.OpenFile(n.name)
	if status != 0 {
		return nil, 0, status
	}
	return &openFile{file: file}, 0, 0
}

func (n *node) Read(_ context.Context, handle fs.FileHandle, dest []byte, offset int64) (fuse.ReadResult, syscall.Errno) {
	var size int
	var status syscall.Errno
	if file, ok := handle.(*openFile); ok {
		size, status = file.file.ReadAt(dest, offset)
	} else {
		size, status = n.tree.view.Read(n.name, dest, offset)
	}
	if status != 0 {
		return nil, status
	}
	return fuse.ReadResultData(dest[:size]), 0
}
