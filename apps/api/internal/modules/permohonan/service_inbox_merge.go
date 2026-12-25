package permohonan

// The merge of the approval queue (plan T48; docs/modules/permohonan/flow.md → queue merge, README AC36). The queue
// merges the rows of this module with the rows of every registered approvalinbox source under one total order:
// submitted_at descending, then the source name, then the id. This file is pure: it takes sources and a query and
// reads no database, so the merge rules run in tests without one.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

const (
	// inboxWindow is the largest page × take. A source never gets a limit above it (S22, api.md → /inbox).
	inboxWindow      = 1000
	defaultInboxTake = 25
	maxInboxTake     = 100
	maxInboxDays     = 366

	// sourcePermohonan is the name of this module in the total order. "OVERTIME_ORDER" sorts before it (AC36).
	sourcePermohonan = "PERMOHONAN"
)

// queueRow is one row of the merged queue.
type queueRow struct {
	// Source is the name of the source in the total order: sourcePermohonan, or the kind of an external source.
	Source string
	// Item holds the common fields. For a row of this module Item.Kind is the kind of the request.
	Item         approvalinbox.Item
	EmployeeName string
	TypeName     *string
	StartDate    *time.Time
	EndDate      *time.Time
	Status       *string
	Level        *string
}

func (r queueRow) position() approvalinbox.Position {
	return approvalinbox.Position{SubmittedAt: r.Item.SubmittedAt, Source: r.Source, ID: r.Item.ID}
}

// queueSource is one list of the queue, in the order of the queue.
type queueSource interface {
	// Name is the source name of the total order and of failed_sources.
	Name() string
	// Own is true for the rows of this module. A failure of an own source fails the request.
	Own() bool
	// List returns the first limit rows strictly after `after` (nil for the first page).
	List(ctx context.Context, after *approvalinbox.Position, limit int) ([]queueRow, error)
	// Count returns the number of rows that wait for the caller.
	Count(ctx context.Context) (int, error)
}

// queueRequest is a checked query. Page is 0 when Cursor is set.
type queueRequest struct {
	Page   int
	Take   int
	Cursor *approvalinbox.Position
}

// queuePage is the merged page.
type queuePage struct {
	Rows []queueRow
	// Total is nil when the page is partial.
	Total   *int
	Partial bool
	Failed  []string
	// Next is nil on a partial page and on the last page.
	Next *approvalinbox.Position
	// Page is nil on a read by cursor.
	Page *int
}

// mergeQueue reads every source and returns one page. For page p and take n each source returns its first p × n rows;
// the merge returns the positions (p−1)×n to p×n. With a cursor each source returns its first take+1 rows after the
// cursor. A source that is not own and fails makes the page partial: no total, no next cursor (to5-s0-F3, to7-s0-F1).
func mergeQueue(ctx context.Context, sources []queueSource, req queueRequest) (queuePage, error) {
	limit := req.Take + 1
	if req.Cursor == nil {
		limit = req.Page * req.Take
	}
	var (
		merged []queueRow
		total  int
		out    queuePage
	)
	for _, src := range sources {
		rows, err := src.List(ctx, req.Cursor, limit)
		var n int
		if err == nil {
			n, err = src.Count(ctx)
		}
		if err != nil {
			if src.Own() {
				return queuePage{}, fmt.Errorf("permohonan: queue source %s: %w", src.Name(), err)
			}
			out.Partial = true
			out.Failed = append(out.Failed, src.Name())
			continue
		}
		merged = append(merged, rows...)
		total += n
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].position().Precedes(merged[j].position()) })

	var more bool
	if req.Cursor == nil {
		start := (req.Page - 1) * req.Take
		if start > len(merged) {
			start = len(merged)
		}
		end := min(start+req.Take, len(merged))
		out.Rows = merged[start:end]
		more = total > req.Page*req.Take
		page := req.Page
		out.Page = &page
	} else {
		end := min(req.Take, len(merged))
		out.Rows = merged[:end]
		more = len(merged) > req.Take
	}
	if out.Partial {
		return out, nil
	}
	out.Total = &total
	if more && len(out.Rows) > 0 {
		last := out.Rows[len(out.Rows)-1].position()
		out.Next = &last
	}
	return out, nil
}

// inboxInput is the query of the handler after the request validator. Zero values mean "not sent".
type inboxInput struct {
	Tab        string
	Status     string
	Kind       string
	EmployeeID string
	From, To   *time.Time
	Page, Take int
	Cursor     string
}

// Tabs of the queue.
const (
	tabWaiting = "waiting"
	tabTeam    = "team"
)

// newInboxQuery checks the query before any source is called (api.md → List query).
func newInboxQuery(in inboxInput) (queueRequest, error) {
	take := in.Take
	if take == 0 {
		take = defaultInboxTake
	}
	if take < 1 || take > maxInboxTake {
		return queueRequest{}, errValidation("TAKE", "Jumlah per halaman harus 1 sampai 100", "take")
	}
	if in.Page < 0 {
		return queueRequest{}, errValidation("PAGE", "Halaman harus 1 atau lebih", "page")
	}
	if err := checkDateRange(in.From, in.To); err != nil {
		return queueRequest{}, err
	}
	if in.Cursor != "" {
		if in.Page != 0 {
			return queueRequest{}, errValidation("CURSOR_AND_PAGE", "Kursor dan halaman tidak boleh dipakai bersamaan", "cursor")
		}
		pos, err := decodeCursor(in.Cursor)
		if err != nil {
			return queueRequest{}, errValidation("CURSOR", "Kursor tidak valid", "cursor")
		}
		return queueRequest{Take: take, Cursor: &pos}, nil
	}
	page := max(in.Page, 1)
	// Compare by division: page × take can overflow int (S22).
	if page > inboxWindow/take {
		return queueRequest{}, domainError(CodePageTooDeep, "Halaman terlalu dalam: gunakan kursor untuk melanjutkan")
	}
	return queueRequest{Page: page, Take: take}, nil
}

// checkDateRange refuses a range whose start is after its end, or that is longer than 366 days. The queue and the HR
// list share it. A missing end leaves the range open.
func checkDateRange(from, to *time.Time) error {
	if from == nil || to == nil {
		return nil
	}
	if from.After(*to) {
		return errValidation("RANGE", "Tanggal awal harus sebelum tanggal akhir", "from")
	}
	if to.Sub(*from) > maxInboxDays*24*time.Hour {
		return errValidation("RANGE", "Rentang tanggal paling lama 366 hari", "to")
	}
	return nil
}

var errBadCursor = errors.New("permohonan: bad queue cursor")

type cursorBody struct {
	T string `json:"t"`
	S string `json:"s"`
	I string `json:"i"`
}

// encodeCursor makes the opaque cursor of a position.
func encodeCursor(p approvalinbox.Position) string {
	raw, err := json.Marshal(cursorBody{T: p.SubmittedAt.UTC().Format(time.RFC3339Nano), S: p.Source, I: p.ID})
	if err != nil {
		panic("permohonan: cursor: " + err.Error())
	}
	return base64.RawURLEncoding.EncodeToString(raw)
}

// decodeCursor reads a cursor of encodeCursor. Any other text is errBadCursor.
func decodeCursor(s string) (approvalinbox.Position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return approvalinbox.Position{}, errBadCursor
	}
	var body cursorBody
	if err := json.Unmarshal(raw, &body); err != nil || body.S == "" || body.I == "" {
		return approvalinbox.Position{}, errBadCursor
	}
	at, err := time.Parse(time.RFC3339Nano, body.T)
	if err != nil {
		return approvalinbox.Position{}, errBadCursor
	}
	return approvalinbox.Position{SubmittedAt: at, Source: body.S, ID: body.I}, nil
}
