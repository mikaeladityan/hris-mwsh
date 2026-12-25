package rbac

import (
	"strings"
	"testing"
	"time"
)

// BR74 (ntbe-r1-s8-F1): the rules version is the one in force on the business date, not on the date of the process zone.
func TestBusinessDateUsesTheBusinessZone(t *testing.T) {
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	// 00:30 on 1 February in Jakarta is 17:30 on 31 January in UTC.
	now := time.Date(2027, time.January, 31, 17, 30, 0, 0, time.UTC)

	got := businessDate(now, jakarta)

	if want := time.Date(2027, time.February, 1, 0, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Fatalf("businessDate = %v, want %v", got, want)
	}
}

// Unit tests of the pure helpers. They port the slug, tree, and role-name rules of
// apps/api/src/lib/rbac/ (slug.ts, division-tree.ts, role-name.ts) and lib/activity-logger.ts.

func TestNormalizeSlug(t *testing.T) {
	cases := map[string]string{
		"  Finance  ":       "finance",
		"Kepala  Unit":      "kepala-unit",
		"Admin +":           "admin-",
		"a -- b":            "a-b",
		"Keuangan (Utama)!": "keuangan-utama",
		"C-Level":           "c-level",
	}
	for in, want := range cases {
		if got := normalizeSlug(in); got != want {
			t.Errorf("normalizeSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNextAvailableSlug(t *testing.T) {
	cases := []struct {
		name  string
		base  string
		taken []string
		max   int
		want  string
	}{
		{"free", "finance", nil, 100, "finance"},
		{"taken once", "finance", []string{"finance"}, 100, "finance-2"},
		{"taken twice", "finance", []string{"finance", "finance-2"}, 100, "finance-3"},
		{"a dash at the end is cut", "admin-", []string{"admin"}, 100, "admin-2"},
		{"the base is cut to fit the suffix", "abcdefghij", []string{"abcdefghij"}, 10, "abcdefgh-2"},
		{"a cut that ends in a dash is cut again", "ab-cdefghi", []string{"ab-cdefghi"}, 10, "ab-cdefg-2"},
	}
	for _, tc := range cases {
		if got := nextAvailableSlug(tc.base, tc.taken, tc.max); got != tc.want {
			t.Errorf("%s: nextAvailableSlug = %q, want %q", tc.name, got, tc.want)
		}
	}
	if got := slugLookupPrefix("admin-", 100); got != "admin" {
		t.Errorf("slugLookupPrefix = %q", got)
	}
	if got := slugLookupPrefix(strings.Repeat("a", 120), 100); len(got) != 92 {
		t.Errorf("slugLookupPrefix keeps room for a suffix: len = %d, want 92", len(got))
	}
}

func TestWouldCreateCycle(t *testing.T) {
	rows := []parentRow{{"a", ""}, {"b", "a"}, {"c", "b"}, {"d", ""}}
	cases := []struct {
		id, parent string
		want       bool
	}{
		{"a", "a", true},
		{"a", "c", true},
		{"a", "b", true},
		{"c", "a", false},
		{"a", "d", false},
		{"a", "", false},
	}
	for _, tc := range cases {
		if got := wouldCreateCycle(rows, tc.id, tc.parent); got != tc.want {
			t.Errorf("wouldCreateCycle(%s -> %s) = %v, want %v", tc.id, tc.parent, got, tc.want)
		}
	}
	// Safe on data that is already cyclic.
	cyclic := []parentRow{{"x", "y"}, {"y", "x"}}
	if wouldCreateCycle(cyclic, "z", "x") {
		t.Error("an unrelated Division is not a cycle")
	}
}

func TestBuildTreeKeepsOrderAndTurnsOrphansIntoRoots(t *testing.T) {
	rows := []treeRow{{ID: "a"}, {ID: "b", ParentID: "a"}, {ID: "c", ParentID: "missing"}, {ID: "d", ParentID: "a"}}
	roots := buildTree(rows)
	if len(roots) != 2 || roots[0].ID != "a" || roots[1].ID != "c" {
		t.Fatalf("roots = %+v", roots)
	}
	if kids := roots[0].Children; len(kids) != 2 || kids[0].ID != "b" || kids[1].ID != "d" {
		t.Fatalf("children = %+v", kids)
	}
}
