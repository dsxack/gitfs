package nodes

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dsxack/gitfs/internal/iter"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

const oldReferenceHash = "0000000000000000000000000000000000000001"
const newReferenceHash = "0000000000000000000000000000000000000002"

func testPackedReferences(t testing.TB, count int) (string, *git.Repository) {
	t.Helper()
	root := t.TempDir()
	repo, err := git.PlainInit(root, true)
	if err != nil {
		t.Fatal(err)
	}
	var refs strings.Builder
	fmt.Fprintf(&refs, "# pack-refs with: peeled fully-peeled sorted\n%s refs/heads/main\n", oldReferenceHash)
	for i := 0; i < count; i++ {
		fmt.Fprintf(&refs, "%s refs/heads/topic/branch-%04d\n", oldReferenceHash, i)
	}
	fmt.Fprintf(&refs, "%s refs/tags/release/v1\n^%s\n", oldReferenceHash, newReferenceHash)
	if err := os.WriteFile(filepath.Join(root, "packed-refs"), []byte(refs.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"refs/heads/loose", "refs/heads/local/sublabel"} {
		if err := repo.Storer.SetReference(plumbing.NewHashReference(plumbing.ReferenceName(name), plumbing.NewHash(oldReferenceHash))); err != nil {
			t.Fatal(err)
		}
	}
	return root, repo
}

func TestFindReferencePreservesLoosePackedAndPrefixes(t *testing.T) {
	root, repo := testPackedReferences(t, 16)
	check := func(name string, list func() (storer.ReferenceIter, error), wantHash string, wantPrefix bool) {
		t.Helper()
		ref, prefix, err := findNamedReference(repo, list, name)
		hash := ""
		if ref != nil {
			hash = ref.Hash().String()
		}
		if err != nil || hash != wantHash || prefix != wantPrefix {
			t.Fatalf("%s: got hash=%q prefix=%t err=%v; want hash=%q prefix=%t", name, hash, prefix, err, wantHash, wantPrefix)
		}
	}
	check("refs/heads/main", repo.Branches, oldReferenceHash, true)
	check("refs/heads/topic", repo.Branches, "", true)
	check("refs/heads/top", repo.Branches, "", true)
	check("refs/heads/missing", repo.Branches, "", false)
	check("refs/heads/local", repo.Branches, "", true)
	check("refs/tags/release/v1", repo.Tags, oldReferenceHash, true)
	check("refs/tags/release", repo.Tags, "", true)
	check("refs/heads/loose", repo.Branches, oldReferenceHash, true)

	main := plumbing.NewBranchReferenceName("main")
	if err := repo.Storer.SetReference(plumbing.NewHashReference(main, plumbing.NewHash(newReferenceHash))); err != nil {
		t.Fatal(err)
	}
	check(main.String(), repo.Branches, newReferenceHash, true)
	if err := os.Remove(filepath.Join(root, main.String())); err != nil {
		t.Fatal(err)
	}
	check(main.String(), repo.Branches, oldReferenceHash, true)
}

func TestFindReferenceFallsBackForNonstandardPackedRecords(t *testing.T) {
	root, repo := testPackedReferences(t, 1)
	packed := filepath.Join(root, "packed-refs")
	before, err := os.ReadFile(packed)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(packed, append(before, []byte("malformed\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	ref, prefix, err := findNamedReference(repo, func() (storer.ReferenceIter, error) {
		calls++
		return repo.Branches()
	}, "refs/heads/main")
	if ref != nil || prefix || err == nil || calls != 1 {
		t.Fatalf("ref=%v prefix=%t err=%v namespace scans=%d", ref, prefix, err, calls)
	}
}

func TestFindReferenceReadsReplacementPackedRefs(t *testing.T) {
	root, repo := testPackedReferences(t, 1)
	const name = "refs/heads/main"
	ref, _, err := findNamedReference(repo, repo.Branches, name)
	if err != nil || ref == nil || ref.Hash().String() != oldReferenceHash {
		t.Fatalf("before: %v, %v", ref, err)
	}
	next := filepath.Join(root, "packed-refs.next")
	if err := os.WriteFile(next, []byte(newReferenceHash+" "+name+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, filepath.Join(root, "packed-refs")); err != nil {
		t.Fatal(err)
	}
	ref, prefix, err := findNamedReference(repo, repo.Branches, name)
	if err != nil || ref == nil || ref.Hash().String() != newReferenceHash || !prefix {
		t.Fatalf("after: %v, %t, %v", ref, prefix, err)
	}
}

func benchmarkPreviousLookup(repo *git.Repository, list func() (storer.ReferenceIter, error), revision string) (*plumbing.Reference, bool, error) {
	name := plumbing.ReferenceName(revision)
	if name.Validate() == nil {
		disk, ok := repo.Storer.(*filesystem.Storage)
		useExact := !ok
		if ok {
			info, err := disk.Filesystem().Stat(revision)
			useExact = err == nil && info.Mode().IsRegular()
		}
		if useExact {
			if ref, err := repo.Reference(name, false); err == nil {
				return ref, true, nil
			}
		}
	}
	refs, err := list()
	if err != nil {
		return nil, false, err
	}
	exact, prefix := iter.FindReference(refs, revision)
	return exact, prefix, nil
}

func BenchmarkFindNamedReference(b *testing.B) {
	for _, count := range []int{8, 512} {
		_, repo := testPackedReferences(b, count)
		for _, strategy := range []struct {
			name string
			find func(*git.Repository, func() (storer.ReferenceIter, error), string) (*plumbing.Reference, bool, error)
		}{{"previous", benchmarkPreviousLookup}, {"fast", findNamedReference}} {
			for _, target := range []struct {
				label, ref            string
				wantExact, wantPrefix bool
			}{
				{"packed-first", "refs/heads/main", true, true},
				{"packed-last", fmt.Sprintf("refs/heads/topic/branch-%04d", count-1), true, true},
				{"loose", "refs/heads/loose", true, true},
				{"namespace", "refs/heads/topic", false, true},
				{"loose-namespace", "refs/heads/local", false, true},
				{"loose-partial-prefix", "refs/heads/loc", false, true},
				{"miss", "refs/heads/missing", false, false},
			} {
				b.Run(fmt.Sprintf("%d/%s/%s", count, strategy.name, target.label), func(b *testing.B) {
					b.ReportAllocs()
					for i := 0; i < b.N; i++ {
						ref, prefix, err := strategy.find(repo, repo.Branches, target.ref)
						if err != nil || (ref != nil) != target.wantExact || prefix != target.wantPrefix {
							b.Fatalf("ref=%v prefix=%t err=%v", ref, prefix, err)
						}
					}
				})
			}
		}
	}
}
