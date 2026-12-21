// Package rbac holds the permission keys, the permission check, and the act-as rules that the
// middleware needs (ADR 0031 §6, ADR 0007, ADR 0008). It is module-free.
package rbac

import (
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// HasPerm reports whether the user may use the key. A system account passes every key: access must
// not depend on the seed keeping permissions in sync with the catalog after new keys ship.
func HasPerm(u auth.User, key string) bool {
	return u.IsSystem || slices.Contains(u.Perms, key)
}

// HasAnyPerm reports whether the user holds at least one of the keys. A system account passes.
func HasAnyPerm(u auth.User, keys ...string) bool {
	if u.IsSystem {
		return true
	}
	for _, key := range keys {
		if slices.Contains(u.Perms, key) {
			return true
		}
	}
	return false
}
