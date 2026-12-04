// Package fskitview exposes the existing gitfs tree without opening a FUSE device.
package fskitview

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"syscall"

	"github.com/dsxack/gitfs/nodes"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

type View struct {
	mu           sync.Mutex
	root         *fs.Inode
	closeStorage func() error
}

type Entry struct {
	Name      string
	Directory bool
}

type Info struct {
	Mode     uint32
	Size     uint64
	Modified int64
}

func Open(path string) (*View, error) {
	repo, err := git.PlainOpenWithOptions(path, &git.PlainOpenOptions{EnableDotGitCommonDir: true})
	if err != nil {
		return nil, err
	}
	// Retain the filesystem chosen by PlainOpen (including .git indirection
	// and commondir); only change how its immutable pack files are opened.
	if current, ok := repo.Storer.(*filesystem.Storage); ok {
		storage := filesystem.NewStorageWithOptions(current.Filesystem(), cache.NewObjectLRUDefault(),
			filesystem.Options{MaxOpenDescriptors: 8})
		repo.Storer = storage
		view := New(repo)
		view.closeStorage = storage.Close
		return view, nil
	}
	return New(repo), nil
}

func New(repo *git.Repository) *View {
	root := nodes.NewRootNode(repo)
	fs.NewNodeFS(root, &fs.Options{})
	return &View{root: &root.Inode}
}

// Close releases the mounted view's pack descriptors. Call after the FUSE
// server has drained requests; no repository operations should follow it.
func (v *View) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.closeStorage == nil {
		return nil
	}
	err := v.closeStorage()
	v.closeStorage = nil
	return err
}

func (v *View) lookup(path string) (*fs.Inode, syscall.Errno) {
	node := v.root
	if path == "" {
		return node, 0
	}
	for _, name := range strings.Split(path, "/") {
		child, status := lookupChild(node, name)
		if status != 0 {
			return nil, status
		}
		node = child
	}
	return node, 0
}

func validName(name string) bool {
	return name != "" && name != "." && name != ".." && strings.IndexByte(name, 0) < 0
}

func lookupChild(node *fs.Inode, name string) (*fs.Inode, syscall.Errno) {
	if !validName(name) {
		return nil, syscall.EINVAL
	}
	ops, ok := node.Operations().(fs.NodeLookuper)
	if !ok {
		return nil, syscall.ENOTDIR
	}
	return ops.Lookup(context.Background(), name, &fuse.EntryOut{})
}

func (v *View) Stat(path string) (Info, syscall.Errno) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if path == "" {
		return statNode(v.root)
	}
	split := strings.LastIndexByte(path, '/')
	name := path[split+1:]
	if split == 0 {
		return Info{}, syscall.EINVAL
	}
	parent := v.root
	if split > 0 {
		var status syscall.Errno
		parent, status = v.lookup(path[:split])
		if status != 0 {
			return Info{}, status
		}
	}
	if !validName(name) {
		return Info{}, syscall.EINVAL
	}
	if tree, ok := parent.Operations().(*nodes.ObjectTreeNode); ok {
		file, handled, status := tree.LookupFileMetadata(name)
		if status != 0 {
			return Info{}, status
		}
		if handled {
			return Info{
				Mode:     syscall.S_IFREG | 0444 | (file.Mode & 0111),
				Size:     file.Size,
				Modified: file.Modified,
			}, 0
		}
	}
	node, status := lookupChild(parent, name)
	if status != 0 {
		return Info{}, status
	}
	return statNode(node)
}

func statNode(node *fs.Inode) (Info, syscall.Errno) {
	info := Info{Mode: node.StableAttr().Mode | 0555}
	if ops, ok := node.Operations().(fs.NodeGetattrer); ok {
		var attr fuse.AttrOut
		if status := ops.Getattr(context.Background(), nil, &attr); status != 0 {
			return Info{}, status
		}
		info.Size, info.Modified = attr.Size, int64(attr.Mtime)
		if node.StableAttr().Mode == syscall.S_IFREG {
			info.Mode = syscall.S_IFREG | 0444 | (attr.Mode & 0111)
		}
	}
	return info, 0
}

func (v *View) List(path string) ([]Entry, syscall.Errno) {
	v.mu.Lock()
	defer v.mu.Unlock()
	node, status := v.lookup(path)
	if status != 0 {
		return nil, status
	}
	ops, ok := node.Operations().(fs.NodeReaddirer)
	if !ok {
		return nil, syscall.ENOTDIR
	}
	stream, status := ops.Readdir(context.Background())
	if status != 0 {
		return nil, status
	}
	defer stream.Close()
	entries := []Entry{}
	seen := map[string]bool{}
	for stream.HasNext() {
		entry, status := stream.Next()
		if status != 0 {
			return nil, status
		}
		if seen[entry.Name] || entry.Name == "." || entry.Name == ".." || filepath.Base(entry.Name) != entry.Name {
			continue
		}
		seen[entry.Name] = true
		entries = append(entries, Entry{Name: entry.Name, Directory: entry.Mode&syscall.S_IFMT == syscall.S_IFDIR})
	}
	return entries, 0
}

func (v *View) OpenFile(path string) (*File, syscall.Errno) {
	v.mu.Lock()
	defer v.mu.Unlock()
	node, status := v.lookup(path)
	if status != 0 {
		return nil, status
	}
	file, ok := node.Operations().(*nodes.FileNode)
	if !ok {
		return nil, syscall.EISDIR
	}
	reader, err := file.OpenContent()
	if err != nil {
		return nil, syscall.EIO
	}
	return &File{reader: reader, reopen: file.OpenContent}, 0
}

type File struct {
	mu     sync.Mutex
	reader io.ReadCloser
	reopen func() (io.ReadCloser, error)
	offset int64
}

func (f *File) ReadAt(dest []byte, offset int64) (int, syscall.Errno) {
	if offset < 0 {
		return 0, syscall.EINVAL
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reader == nil {
		return 0, syscall.EBADF
	}
	if len(dest) == 0 {
		return 0, 0
	}
	if reader, ok := f.reader.(io.ReaderAt); ok {
		n, err := reader.ReadAt(dest, offset)
		return readResult(n, err)
	}
	if offset < f.offset {
		replacement, err := f.reopen()
		if err != nil {
			return 0, syscall.EIO
		}
		_ = f.reader.Close()
		f.reader, f.offset = replacement, 0
	}
	if skip := offset - f.offset; skip != 0 {
		consumed, err := io.CopyN(io.Discard, f.reader, skip)
		f.offset += consumed
		if err != nil {
			return readResult(0, err)
		}
	}
	n, err := io.ReadFull(f.reader, dest)
	f.offset += int64(n)
	return readResult(n, err)
}

func (f *File) Close() syscall.Errno {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.reader == nil {
		return 0
	}
	err := f.reader.Close()
	f.reader = nil
	if err != nil {
		return syscall.EIO
	}
	return 0
}

func readResult(count int, err error) (int, syscall.Errno) {
	if err == nil || err == io.EOF || err == io.ErrUnexpectedEOF {
		return count, 0
	}
	return 0, syscall.EIO
}

func (v *View) Read(path string, dest []byte, offset int64) (int, syscall.Errno) {
	if offset < 0 {
		return 0, syscall.EINVAL
	}
	file, status := v.OpenFile(path)
	if status != 0 {
		return 0, status
	}
	defer file.Close()
	return file.ReadAt(dest, offset)
}
