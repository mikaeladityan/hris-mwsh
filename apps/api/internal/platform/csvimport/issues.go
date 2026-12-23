package csvimport

import "sort"

// Severity is the severity of a row issue.
type Severity string

const (
	SeverityError   Severity = "ERROR"
	SeverityWarning Severity = "WARNING"
)

// DefaultKeepIssues is the number of issues the API keeps and sends (BR8).
const DefaultKeepIssues = 200

// Issue is one problem in one row. Code is a stable machine code; the web maps it to text.
// Params holds limits, counts, or column names for {name} placeholders, never cell text (BR26).
type Issue struct {
	Row      int
	Column   string
	Code     string
	Severity Severity
	Params   map[string]string
}

// Issues collects row issues. It keeps the first `keep` issues in the order of row number
// (equal rows keep their arrival order) and counts every issue exactly, so
// len(Items()) == min(Total(), keep) always holds (BR8, AC31).
type Issues struct {
	keep     int
	items    []Issue
	total    int
	errRows  map[int]struct{}
	warnRows map[int]struct{}
}

// NewIssues returns a list that keeps `keep` issues. A keep of 0 or less takes DefaultKeepIssues.
func NewIssues(keep int) *Issues {
	if keep <= 0 {
		keep = DefaultKeepIssues
	}
	return &Issues{keep: keep, errRows: map[int]struct{}{}, warnRows: map[int]struct{}{}}
}

// Add counts the issue and keeps it when it is among the first `keep` rows.
func (is *Issues) Add(it Issue) {
	is.total++
	switch it.Severity {
	case SeverityWarning:
		is.warnRows[it.Row] = struct{}{}
	default:
		it.Severity = SeverityError
		is.errRows[it.Row] = struct{}{}
	}
	// Insert after the last item with the same or a lower row, so arrival order holds.
	pos := sort.Search(len(is.items), func(i int) bool { return is.items[i].Row > it.Row })
	if pos >= is.keep {
		return
	}
	is.items = append(is.items, Issue{})
	copy(is.items[pos+1:], is.items[pos:])
	is.items[pos] = it
	if len(is.items) > is.keep {
		is.items = is.items[:is.keep]
	}
}

// Items returns a copy of the kept issues.
func (is *Issues) Items() []Issue {
	out := make([]Issue, len(is.items))
	copy(out, is.items)
	return out
}

// Total is the exact count of every issue added.
func (is *Issues) Total() int { return is.total }

// ErrorRows is the count of distinct rows with an ERROR issue.
func (is *Issues) ErrorRows() int { return len(is.errRows) }

// WarningRows is the count of distinct rows with a WARNING issue.
func (is *Issues) WarningRows() int { return len(is.warnRows) }

// Truncated reports whether some issues are counted but not kept.
func (is *Issues) Truncated() bool { return is.total > len(is.items) }
