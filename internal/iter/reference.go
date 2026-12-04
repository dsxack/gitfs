package iter

import (
	"github.com/go-git/go-git/v5/plumbing"
	"strings"
)

func FindReference(iter Iter[*plumbing.Reference], name string) (*plumbing.Reference, bool) {
	var exact *plumbing.Reference
	hasPrefix := false
	_ = iter.ForEach(func(reference *plumbing.Reference) error {
		refName := reference.Name().String()
		if refName == name {
			exact = reference
		}
		if strings.HasPrefix(refName, name) {
			hasPrefix = true
		}
		return nil
	})
	return exact, hasPrefix
}
