package nodes

import (
	"bufio"
	"bytes"
	"os"
	"path"
	"strings"

	"github.com/dsxack/gitfs/internal/iter"
	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/storer"
	"github.com/go-git/go-git/v5/storage/filesystem"
)

// findNamedReference tries the exact ref before listing an ambiguous namespace.
func findNamedReference(repo *git.Repository, list func() (storer.ReferenceIter, error), revision string) (exact *plumbing.Reference, prefix bool, err error) {
	name := plumbing.ReferenceName(revision)
	if name.Validate() == nil {
		if disk, ok := repo.Storer.(*filesystem.Storage); ok {
			if ref, prefix, handled := findDiskReference(disk, name); handled {
				return ref, prefix, nil
			}
		} else if ref, err := repo.Reference(name, false); err == nil {
			return ref, true, nil
		}
	}
	refs, err := list()
	if err != nil {
		return nil, false, err
	}
	exact, prefix = iter.FindReference(refs, revision)
	return exact, prefix, nil
}

func findDiskReference(disk *filesystem.Storage, name plumbing.ReferenceName) (exact *plumbing.Reference, prefix, handled bool) {
	fs := disk.Filesystem()
	revision := name.String()
	info, err := fs.Stat(revision)
	switch {
	case err == nil && info.Mode().IsRegular():
		ref, err := disk.Reference(name)
		return ref, err == nil, err == nil
	case os.IsNotExist(err):
		// No loose file; a packed exact ref may still exist.
	default:
		// Keep go-git's handling of loose namespaces, unusual paths,
		// or storage failures.
		return nil, false, false
	}

	packed, err := fs.Open("packed-refs")
	if err == nil {
		ref, hasPrefix, standard := scanPackedReference(bufio.NewScanner(packed), name)
		closeErr := packed.Close()
		if !standard || closeErr != nil {
			return nil, false, false
		}
		if ref != nil || hasPrefix {
			return ref, hasPrefix, true
		}
	} else if !os.IsNotExist(err) {
		return nil, false, false
	}

	// Any loose ref with this prefix must start in a matching entry
	// alongside the requested name. If one exists, use the normal iterator:
	// entry names alone are not sufficient to interpret loose refs.
	parent, base := path.Split(revision)
	entries, err := fs.ReadDir(strings.TrimSuffix(parent, "/"))
	if err != nil {
		return nil, false, os.IsNotExist(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), base) {
			return nil, false, false
		}
	}
	return nil, false, true
}

// scanPackedReference checks standard SHA-1 records without allocating or
// storing unrelated refs. An unrecognized record leaves interpretation to
// go-git. Peeled lines carry the tag target, not a second ref.
func scanPackedReference(scanner *bufio.Scanner, name plumbing.ReferenceName) (exact *plumbing.Reference, prefix, standard bool) {
	const sha1Width = 40
	wanted := []byte(name.String())
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 || line[0] == '#' || line[0] == '^' {
			continue
		}
		hash, ref, ok := bytes.Cut(line, []byte{' '})
		if !ok || len(hash) != sha1Width || len(ref) == 0 || bytes.IndexByte(ref, ' ') >= 0 {
			return nil, false, false
		}
		if !bytes.HasPrefix(ref, wanted) {
			continue
		}
		prefix = true
		if exact == nil && len(ref) == len(wanted) {
			if !plumbing.IsHash(string(hash)) {
				return nil, false, false
			}
			exact = plumbing.NewHashReference(name, plumbing.NewHash(string(hash)))
		}
	}
	return exact, prefix, scanner.Err() == nil
}
