package fskitview

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/go-git/go-git/v5/storage"
)

func testRepository(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	tree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("first\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := tree.Add("note.txt"); err != nil {
		t.Fatal(err)
	}
	author := &object.Signature{Name: "GitFS Test", Email: "test@example.invalid", When: time.Unix(100, 0)}
	first, err := tree.Commit("initial", &git.CommitOptions{Author: author})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateTag("release/v1", first, nil); err != nil {
		t.Fatal(err)
	}
	if err := repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("topic/one"), first)); err != nil {
		t.Fatal(err)
	}
	if err := repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("topic/two"), first)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("working copy only"), 0600); err != nil {
		t.Fatal(err)
	}
	return dir, first.String()
}

func TestViewReadsGitRevision(t *testing.T) {
	dir, commit := testRepository(t)
	view, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	root, status := view.List("")
	if status != 0 || len(root) != 3 {
		t.Fatalf("root listing: %#v, %v", root, status)
	}
	for i, wanted := range []string{"branches", "commits", "tags"} {
		if root[i].Name != wanted || !root[i].Directory {
			t.Fatalf("unexpected root entry: %#v", root[i])
		}
	}
	for _, path := range []string{"branches/topic/one/note.txt", "tags/release/v1/note.txt", "commits/" + commit + "/note.txt"} {
		info, status := view.Stat(path)
		if status != 0 || info.Size != 6 || info.Mode != syscall.S_IFREG|0444 {
			t.Fatalf("%s: stat %#v, %v", path, info, status)
		}
		buf := make([]byte, 16)
		n, status := view.Read(path, buf, 3)
		if status != 0 || string(buf[:n]) != "st\n" {
			t.Fatalf("%s: read %q, %v", path, buf[:n], status)
		}
		if n, status := view.Read(path, buf, 6); n != 0 || status != 0 {
			t.Fatalf("%s: EOF %d, %v", path, n, status)
		}
	}
	entries, status := view.List("branches")
	found := 0
	for _, entry := range entries {
		if entry.Name == "topic" {
			found++
		}
	}
	if status != 0 || found != 1 {
		t.Fatalf("branch prefix must appear once: entries=%#v, status=%v", entries, status)
	}
}

func TestViewReportsMissingAndInvalidEntries(t *testing.T) {
	dir, _ := testRepository(t)
	view, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, status := view.Stat("branches/missing"); status != syscall.ENOENT {
		t.Fatalf("missing: %v", status)
	}
	if _, status := view.Stat("../.git/config"); status != syscall.EINVAL {
		t.Fatalf("outside path: %v", status)
	}
	if _, status := view.List("branches/topic/one/note.txt"); status != syscall.ENOTDIR {
		t.Fatalf("file listing: %v", status)
	}
	if _, status := view.Read("branches", make([]byte, 1), 0); status != syscall.EISDIR {
		t.Fatalf("directory read: %v", status)
	}
}

func TestViewKeepsRevisionSelectorsAndLiveRefs(t *testing.T) {
	dir, first := testRepository(t)
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	signer := &object.Signature{Name: "GitFS Test", Email: "test@example.invalid", When: time.Unix(200, 0)}
	annotated, err := repo.CreateTag("release/annotated", plumbing.NewHash(first), &git.CreateTagOptions{Tagger: signer, Message: "annotated"})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Storer.PackRefs(); err != nil {
		t.Fatal(err)
	}
	if err := repo.Storer.SetReference(plumbing.NewSymbolicReference("refs/heads/alias", "refs/heads/topic/one")); err != nil {
		t.Fatal(err)
	}
	view, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	assertContents := func(path, want string) {
		t.Helper()
		buf := make([]byte, 64)
		n, status := view.Read(path, buf, 0)
		if status != 0 || string(buf[:n]) != want {
			t.Fatalf("%s: %q, %v; want %q", path, buf[:n], status, want)
		}
	}
	for _, path := range []string{
		"branches/topic/one/note.txt",
		"branches/alias/note.txt",
		"tags/release/annotated/note.txt",
		"commits/" + annotated.Hash().String() + "/note.txt",
		"commits/" + first[:10] + "/note.txt",
		"commits/HEAD/note.txt",
	} {
		assertContents(path, "first\n")
	}
	tree, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tree.Add("note.txt"); err != nil {
		t.Fatal(err)
	}
	second, err := tree.Commit("second", &git.CommitOptions{Author: signer})
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Storer.SetReference(plumbing.NewHashReference(plumbing.NewBranchReferenceName("topic/one"), second)); err != nil {
		t.Fatal(err)
	}
	assertContents("branches/topic/one/note.txt", "working copy only")
	assertContents("branches/alias/note.txt", "working copy only")
	assertContents("commits/HEAD~1/note.txt", "first\n")
	assertContents("commits/"+first+"/note.txt", "first\n")
	assertContents("tags/release/annotated/note.txt", "first\n")
}

type blobReadSpy struct {
	storage.Storer
	reads, sizes int
	failSize     bool
}

func (s *blobReadSpy) EncodedObject(kind plumbing.ObjectType, hash plumbing.Hash) (plumbing.EncodedObject, error) {
	if kind == plumbing.BlobObject {
		s.reads++
	}
	return s.Storer.EncodedObject(kind, hash)
}

func (s *blobReadSpy) EncodedObjectSize(hash plumbing.Hash) (int64, error) {
	s.sizes++
	if s.failSize {
		return 0, plumbing.ErrObjectNotFound
	}
	return s.Storer.EncodedObjectSize(hash)
}

func TestStatUsesBlobSizeWithoutLoadingPayload(t *testing.T) {
	dir, _ := testRepository(t)
	repo, err := git.PlainOpen(dir)
	if err != nil {
		t.Fatal(err)
	}
	storage := &blobReadSpy{Storer: repo.Storer}
	repo.Storer = storage
	view := New(repo)
	path := "branches/topic/one/note.txt"

	info, status := view.Stat(path)
	if status != 0 || info.Size != 6 || info.Mode != syscall.S_IFREG|0444 || info.Modified != 100 {
		t.Fatalf("stat %#v, %v", info, status)
	}
	if storage.sizes != 1 || storage.reads != 0 {
		t.Fatalf("size calls: %d, blob reads: %d", storage.sizes, storage.reads)
	}
	data := make([]byte, 6)
	if n, status := view.Read(path, data, 0); status != 0 || string(data[:n]) != "first\n" || storage.reads == 0 {
		t.Fatalf("read %q, %v (blob reads: %d)", data[:n], status, storage.reads)
	}
	before := storage.reads
	storage.failSize = true
	if fallback, status := view.Stat(path); status != 0 || fallback != info || storage.reads != before+1 {
		t.Fatalf("size fallback %#v, %v (blob reads: %d)", fallback, status, storage.reads)
	}
}
