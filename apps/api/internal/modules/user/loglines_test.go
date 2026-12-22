package user

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

// S02, S14 (CODE be r1 b4-F1): the 255-character limit of the log must never cut a name list.
// Port of the grantLogLines tests of act-as-grant.service.test.ts.
func TestGrantLogLines(t *testing.T) {
	const heading = "Act-as grant diatur:"
	longEmail := strings.Repeat("e", 89) + "@test.local"

	t.Run("sizes each line by its full rendered length: every line at most 255, every name once", func(t *testing.T) {
		if utf8.RuneCountInString(longEmail) != 100 {
			t.Fatalf("email length = %d", len(longEmail))
		}
		names := make([]string, 14)
		for i := range names {
			names[i] = fmt.Sprintf("Divisi-%02d-%s", i, strings.Repeat("n", 70+(i%3)*10))
		}
		lines := grantLogLines(heading, longEmail, "sesudah", names)
		if len(lines) < 2 {
			t.Fatalf("lines = %d, want more than one", len(lines))
		}
		for i, line := range lines {
			if n := utf8.RuneCountInString(line); n > 255 {
				t.Fatalf("line %d has %d characters", i, n)
			}
			if !strings.Contains(line, fmt.Sprintf("(%d/%d)", i+1, len(lines))) {
				t.Fatalf("line %d has no part marker: %q", i, line)
			}
		}
		joined := strings.Join(lines, "\n")
		for _, name := range names {
			if strings.Count(joined, name) != 1 {
				t.Fatalf("name %q is present %d times", name, strings.Count(joined, name))
			}
		}
	})
	t.Run("a name longer than a line is split over lines and stays whole in the join", func(t *testing.T) {
		name := strings.Repeat("x", 400)
		lines := grantLogLines(heading, longEmail, "sebelum", []string{name})
		var joined strings.Builder
		for _, line := range lines {
			if utf8.RuneCountInString(line) > 255 {
				t.Fatalf("line has %d characters", utf8.RuneCountInString(line))
			}
			_, rest, _ := strings.Cut(line, "): ")
			joined.WriteString(rest)
		}
		if joined.String() != name {
			t.Fatalf("the split name differs: %d characters", joined.Len())
		}
	})
	t.Run("a short set is one line without a part marker; an empty set is a dash", func(t *testing.T) {
		got := grantLogLines(heading, "a@test.local", "sesudah", []string{"Ops", "Keuangan"})
		if len(got) != 1 || got[0] != heading+" a@test.local sesudah: Ops, Keuangan" {
			t.Fatalf("lines = %q", got)
		}
		got = grantLogLines(heading, "a@test.local", "sebelum", nil)
		if len(got) != 1 || got[0] != heading+" a@test.local sebelum: -" {
			t.Fatalf("lines = %q", got)
		}
	})
	t.Run("control characters in a name become spaces", func(t *testing.T) {
		got := grantLogLines(heading, "a@test.local", "sesudah", []string{"Ops\nX"})
		if len(got) != 1 || got[0] != heading+" a@test.local sesudah: Ops X" {
			t.Fatalf("lines = %q", got)
		}
	})
}
