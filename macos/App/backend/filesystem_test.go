package backend

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/dsxack/gitfs/internal/fskitview"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/hanwen/go-fuse/v3/fs"
	"github.com/hanwen/go-fuse/v3/fuse"
)

func TestMountedTreeAdapterReadsCommit(t *testing.T) {
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.txt"), []byte("past contents\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.Add("fixture.txt"); err != nil {
		t.Fatal(err)
	}
	commit, err := tree.Commit("fixture", &git.CommitOptions{Author: &object.Signature{Name: "Test", Email: "test@example.invalid", When: time.Now()}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fixture.txt"), []byte("not committed"), 0600); err != nil {
		t.Fatal(err)
	}
	view, err := fskitview.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	root := newRoot(view)
	fs.NewNodeFS(root, &fs.Options{})
	lookup := func(parent *node, name string) (*node, fuse.Attr) {
		t.Helper()
		var out fuse.EntryOut
		child, status := parent.Lookup(context.Background(), name, &out)
		if status != 0 {
			t.Fatalf("lookup %q: %v", name, status)
		}
		return child.Operations().(*node), out.Attr
	}
	commits, _ := lookup(root, "commits")
	stream, status := commits.Readdir(context.Background())
	if status != 0 {
		t.Fatal(status)
	}
	defer stream.Close()
	first, status := stream.Next()
	if status != 0 || first.Name != commit.String() || first.Mode != syscall.S_IFDIR {
		t.Fatalf("commit entry: %#v, %v", first, status)
	}
	past, _ := lookup(commits, commit.String())
	file, attrs := lookup(past, "fixture.txt")
	if attrs.Mode != syscall.S_IFREG|0444 || attrs.Size != 14 {
		t.Fatalf("file attributes: %#v", attrs)
	}
	dest := make([]byte, 16)
	handle, _, status := file.Open(context.Background(), syscall.O_RDONLY)
	if status != 0 {
		t.Fatal(status)
	}
	defer handle.(fs.FileReleaser).Release(context.Background())
	result, status := file.Read(context.Background(), handle, dest, 5)
	if status != 0 {
		t.Fatal(status)
	}
	defer result.Done()
	data, status := result.Bytes(dest)
	if status != 0 || string(data) != "contents\n" {
		t.Fatalf("read returned %q, %v", data, status)
	}
	if _, _, status := file.Open(context.Background(), syscall.O_RDWR); status != syscall.EROFS {
		t.Fatalf("write open returned %v", status)
	}
}
