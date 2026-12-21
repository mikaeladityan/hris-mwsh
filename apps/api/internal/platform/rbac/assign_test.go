package rbac_test

import (
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// #108: the developer Role and every Role on a system Position stay under system-account control.
func TestIsProtectedRole(t *testing.T) {
	for _, tc := range []struct {
		name     string
		slug     string
		isSystem bool
		want     bool
	}{
		{"developer", "developer", false, true},
		{"role on a system position", "anything", true, true},
		{"developer on a system position", "developer", true, true},
		{"ordinary role", "staff", false, false},
		{"similar slug", "developers", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rbac.IsProtectedRole(tc.slug, tc.isSystem); got != tc.want {
				t.Fatalf("IsProtectedRole(%q, %v) = %v, want %v", tc.slug, tc.isSystem, got, tc.want)
			}
		})
	}
}

// Delegation: a non-system actor gives only the keys it holds. Every key needs an exact match.
func TestMissingPermissions(t *testing.T) {
	for _, tc := range []struct {
		name           string
		held, required []string
		want           []string
	}{
		{"all held", []string{"a:read", "b:read"}, []string{"a:read"}, nil},
		{"one missing", []string{"a:read"}, []string{"a:read", "b:read"}, []string{"b:read"}},
		{"each key once", nil, []string{"b:read", "b:read", "c:read"}, []string{"b:read", "c:read"}},
		{"no prefix match", []string{"a"}, []string{"a:read"}, []string{"a:read"}},
		{"nothing required", []string{"a:read"}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := rbac.MissingPermissions(tc.held, tc.required); !slices.Equal(got, tc.want) {
				t.Fatalf("MissingPermissions = %v, want %v", got, tc.want)
			}
		})
	}
}
