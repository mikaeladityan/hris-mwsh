package rbac

import (
	"slices"
	"strings"
)

// slugIndex holds the stored slugs of a chunk in sorted order. The slugs that share a prefix are one run in that order,
// so a lookup costs a binary search and not a scan of every stored slug, and an insert keeps the order (D09).
type slugIndex struct{ sorted []string }

func newSlugIndex(slugs []string) *slugIndex {
	sorted := slices.Clone(slugs)
	slices.Sort(sorted)
	return &slugIndex{sorted: sorted}
}

// taken returns the slugs that start with prefix: the input of nextAvailableSlug. The caller must not change it.
func (ix *slugIndex) taken(prefix string) []string {
	start, _ := slices.BinarySearch(ix.sorted, prefix)
	end := start
	for end < len(ix.sorted) && strings.HasPrefix(ix.sorted[end], prefix) {
		end++
	}
	return ix.sorted[start:end]
}

// add records a slug that the chunk has just used.
func (ix *slugIndex) add(slug string) {
	at, _ := slices.BinarySearch(ix.sorted, slug)
	ix.sorted = slices.Insert(ix.sorted, at, slug)
}
