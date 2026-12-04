package fskitview

import (
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

func BenchmarkRefLookup(b *testing.B) {
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	b.Cleanup(func() { slog.SetDefault(oldLogger) })
	for _, packed := range []bool{false, true} {
		dir := b.TempDir()
		repo, err := git.PlainInit(dir, false)
		if err != nil {
			b.Fatal(err)
		}
		tree, err := repo.Worktree()
		if err != nil {
			b.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "fixture.txt"), []byte("revision contents"), 0600); err != nil {
			b.Fatal(err)
		}
		if _, err := tree.Add("fixture.txt"); err != nil {
			b.Fatal(err)
		}
		commit, err := tree.Commit("fixture", &git.CommitOptions{Author: &object.Signature{Name: "Test", Email: "test@example.invalid", When: time.Unix(100, 0)}})
		if err != nil {
			b.Fatal(err)
		}
		for i := 0; i < 256; i++ {
			for _, prefix := range []string{"refs/heads/topic/", "refs/tags/release/"} {
				ref := plumbing.NewHashReference(plumbing.ReferenceName(fmt.Sprintf("%s%03d", prefix, i)), commit)
				if err := repo.Storer.SetReference(ref); err != nil {
					b.Fatal(err)
				}
			}
		}
		storage := "loose"
		if packed {
			if err := repo.Storer.PackRefs(); err != nil {
				b.Fatal(err)
			}
			storage = "packed"
		}
		view, err := Open(dir)
		if err != nil {
			b.Fatal(err)
		}
		for label, path := range map[string]string{
			"branch":    "branches/topic/255/fixture.txt",
			"tag":       "tags/release/255/fixture.txt",
			"sha":       "commits/" + commit.String() + "/fixture.txt",
			"namespace": "branches/topic",
			"missing":   "tags/no-such-tag",
		} {
			b.Run(storage+"/"+label, func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					statusWant := syscall.Errno(0)
					if label == "missing" {
						statusWant = syscall.ENOENT
					}
					if _, status := view.Stat(path); status != statusWant {
						b.Fatal(status)
					}
				}
			})
		}
	}
}

func BenchmarkDirectoryListing(b *testing.B) {
	oldLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	b.Cleanup(func() { slog.SetDefault(oldLogger) })
	dir := b.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		b.Fatal(err)
	}
	tree, err := repo.Worktree()
	if err != nil {
		b.Fatal(err)
	}
	for i := 0; i < 512; i++ {
		name := filepath.Join(dir, fmt.Sprintf("fixture-%04d.txt", i))
		if err := os.WriteFile(name, []byte("revision contents"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	if err := tree.AddWithOptions(&git.AddOptions{All: true}); err != nil {
		b.Fatal(err)
	}
	commit, err := tree.Commit("fixture", &git.CommitOptions{Author: &object.Signature{Name: "Test", Email: "test@example.invalid", When: time.Unix(100, 0)}})
	if err != nil {
		b.Fatal(err)
	}
	view, err := Open(dir)
	if err != nil {
		b.Fatal(err)
	}
	path := "commits/" + commit.String()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		entries, status := view.List(path)
		if status != 0 || len(entries) != 512 {
			b.Fatalf("list: %d entries, %v", len(entries), status)
		}
	}
}
