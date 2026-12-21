package user

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
)

const (
	grantLogLineMax = activity.MaxDescription // the writer cuts the text here.
	listSeparator   = ", "
	partMarkerMax   = len(" (999/999)")
)

// packNames packs names into groups whose joined text fits room characters. A name longer than room is split.
func packNames(names []string, room int) []string {
	room = max(room, 1)
	var groups []string
	current := ""
	for _, name := range names {
		runes := []rune(name)
		for start := 0; start < max(len(runes), 1); start += room {
			piece := string(runes[start:min(start+room, len(runes))])
			joined := piece
			if current != "" {
				joined = current + listSeparator + piece
			}
			if current != "" && (utf8.RuneCountInString(joined) > room || start > 0) {
				groups = append(groups, current)
				current = piece
			} else {
				current = joined
			}
		}
	}
	if current != "" {
		groups = append(groups, current)
	}
	return groups
}

// controlCharacters become a space, so a Division name cannot forge a log line.
func cleanName(name string) string {
	return strings.Map(func(r rune) rune {
		if r <= 0x1f || r == 0x7f {
			return ' '
		}
		return r
	}, name)
}

// grantLogLines returns the activity log lines for a Division set (S14, Q23). Each line is sized by its full
// rendered text (heading, email, phase, part marker, names) and holds at most 255 characters, so the logger never
// cuts a name list. A longer set continues in numbered lines.
func grantLogLines(heading, email, phase string, names []string) []string {
	clean := make([]string, len(names))
	for i, name := range names {
		clean[i] = cleanName(name)
	}
	prefix := func(part string) string { return heading + " " + email + " " + phase + part + ": " }
	if len(clean) == 0 {
		return []string{prefix("") + "-"}
	}

	single := packNames(clean, grantLogLineMax-utf8.RuneCountInString(prefix("")))
	if len(single) == 1 {
		return []string{prefix("") + single[0]}
	}

	groups := packNames(clean, grantLogLineMax-utf8.RuneCountInString(prefix(strings.Repeat(" ", partMarkerMax))))
	lines := make([]string, len(groups))
	for i, group := range groups {
		lines[i] = prefix(fmt.Sprintf(" (%d/%d)", i+1, len(groups))) + group
	}
	return lines
}
