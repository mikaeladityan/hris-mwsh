package rbacadmin

import (
	"regexp"
	"strconv"
	"strings"
)

// The slug rules of the RBAC objects (spec §3 rules 4 and 5). The rbac module and the employee import use these
// functions, so a slug never depends on the caller.
const (
	// PositionSlugMax and RoleSlugMax are the column limits of the slugs.
	PositionSlugMax = 100
	RoleSlugMax     = 200
	// slugSuffixRoom is the room that a slug lookup keeps for a "-N" suffix.
	slugSuffixRoom = 8
)

var (
	slugStrip  = regexp.MustCompile(`[^a-z0-9\s\v\p{Zs}\x{FEFF}\x{2028}\x{2029}-]`)
	slugSpaces = regexp.MustCompile(`[\s\v\p{Zs}\x{FEFF}\x{2028}\x{2029}]+`)
	slugDashes = regexp.MustCompile(`-+`)
)

// NormalizeSlug is the slug of a name: lower case, ASCII letters and digits, one dash between words.
func NormalizeSlug(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = slugStrip.ReplaceAllString(s, "")
	s = slugSpaces.ReplaceAllString(s, "-")
	return slugDashes.ReplaceAllString(s, "-")
}

// A name such as "Staff +" normalizes to "staff-"; both slug helpers must use "staff".
func trimTrailingDashes(s string) string { return strings.TrimRight(s, "-") }

// NextAvailableSlug returns base, or base-2, base-3, … the first value not in taken. It cuts base so
// that the result fits maxLength.
func NextAvailableSlug(base string, taken []string, maxLength int) string {
	used := make(map[string]struct{}, len(taken))
	for _, slug := range taken {
		used[slug] = struct{}{}
	}
	clean := trimTrailingDashes(base)
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = "-" + strconv.Itoa(n)
		}
		cut := clean
		if room := maxLength - len(suffix); len(cut) > room {
			cut = cut[:room]
		}
		candidate := trimTrailingDashes(cut) + suffix
		if _, found := used[candidate]; !found {
			return candidate
		}
	}
}

// SlugLookupPrefix is the prefix of the query that loads the taken slugs for NextAvailableSlug.
func SlugLookupPrefix(base string, maxLength int) string {
	clean := trimTrailingDashes(base)
	if keep := max(1, maxLength-slugSuffixRoom); len(clean) > keep {
		return clean[:keep]
	}
	return clean
}
