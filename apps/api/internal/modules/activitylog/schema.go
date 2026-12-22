// Package activitylog is the activity log module: the list, the manual clean, and the daily retention
// job (BR1, BR14, ADR 0012, ADR 0034). The wire shapes come from the OpenAPI contract (ADR 0032); this
// file holds the parsed query and the response shapes that the handlers build.
package activitylog

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

var trimSpace = strings.TrimSpace

const (
	defaultTake = 20
	// RetentionDays: every row older than this many days is deleted (BR1, BR2). A manual clean may not go below it (BR5).
	RetentionDays = 365
	// maxCleanDays is the ceiling of a manual clean: a larger window overflows the cutoff time.
	maxCleanDays = 36_500
)

// listQuery is the validated query of GET /api/app/activity-logs. An empty string or a nil time
// turns that filter off.
type listQuery struct {
	Search   string
	Email    string
	Activity string
	DateFrom *time.Time
	DateTo   *time.Time
	Page     int
	Take     int
}

// logItem is one row of the list.
type logItem struct {
	ID          int32
	Email       string
	Activity    string
	Description string
	CreatedAt   time.Time
	// CompanyCode is the code of the company of the row; nil for an untagged row (BR-L9).
	CompanyCode *string
}

// listResult is the `data` of the list response, without the query echo.
type listResult struct {
	Items       []logItem
	Total       int
	TotalCapped bool
	Page        int
	Take        int
}

// issue is one entry of `details` of a validation error (the zod issue shape, as in the middleware validator).
type issue struct {
	Code    string `json:"code"`
	Path    []any  `json:"path"`
	Message string `json:"message"`
}

var (
	dateOnlyPattern  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	timestampPattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T(?:[01]\d|2[0-3]):[0-5]\d:[0-5]\d(?:\.\d{1,3})?(?:Z|[+-](?:[01]\d|2[0-3]):[0-5]\d)$`)
)

// parseWireDate reads a `YYYY-MM-DD` date (UTC midnight) or an ISO timestamp, the zDate rule of @hris/shared.
func parseWireDate(value string) (time.Time, bool) {
	switch {
	case dateOnlyPattern.MatchString(value):
		t, err := time.Parse(time.DateOnly, value)
		return t, err == nil
	case timestampPattern.MatchString(value):
		t, err := time.Parse(time.RFC3339Nano, value)
		return t.UTC(), err == nil
	}
	return time.Time{}, false
}

// parseListQuery turns the raw query into a listQuery. The request validator already checked the
// types, the lengths, the enum, and the page and take ranges; this adds the date format and the list
// window, with the zod messages of the TypeScript schema. get returns a parameter and whether it is set.
func parseListQuery(get func(string) (string, bool)) (listQuery, []issue) {
	q := listQuery{Page: 1, Take: defaultTake}
	var issues []issue
	if v, ok := get("search"); ok {
		q.Search = trimSpace(v)
	}
	if v, ok := get("email"); ok {
		q.Email = trimSpace(v)
	}
	if v, ok := get("activity"); ok {
		q.Activity = v
	}
	for _, f := range []struct {
		name string
		into **time.Time
	}{{"date_from", &q.DateFrom}, {"date_to", &q.DateTo}} {
		v, ok := get(f.name)
		if !ok {
			continue
		}
		t, valid := parseWireDate(trimSpace(v))
		if !valid {
			issues = append(issues, issue{Code: "custom", Path: []any{f.name}, Message: "Tanggal tidak valid"})
			continue
		}
		*f.into = &t
	}
	if v, ok := get("page"); ok {
		q.Page = atoiOr(v, 1)
	}
	if v, ok := get("take"); ok {
		q.Take = atoiOr(v, defaultTake)
	}
	// CheckListWindow fails only on the window; this module lists its issues itself, so it keeps the issue.
	if len(issues) == 0 && httpx.CheckListWindow(q.Page, q.Take) != nil {
		issues = append(issues, issue{Code: "custom", Path: []any{"page"}, Message: httpx.ListWindowMessage})
	}
	return q, issues
}

func atoiOr(v string, fallback int) int {
	n, err := strconv.Atoi(trimSpace(v))
	if err != nil {
		return fallback
	}
	return n
}

// echo is the validated query as the response repeats it: the defaults applied, a missing filter left out.
func (q listQuery) echo(present func(string) bool) map[string]any {
	out := map[string]any{"page": q.Page, "take": q.Take}
	if present("search") {
		out["search"] = q.Search
	}
	if present("email") {
		out["email"] = q.Email
	}
	if q.Activity != "" {
		out["activity"] = q.Activity
	}
	if q.DateFrom != nil {
		out["date_from"] = formatTime(*q.DateFrom)
	}
	if q.DateTo != nil {
		out["date_to"] = formatTime(*q.DateTo)
	}
	return out
}

// formatTime is the JavaScript `toISOString()` form that the TypeScript API sent.
func formatTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

// toWire is the JSON form of a row: created_at as an ISO string.
func (it logItem) toWire() map[string]any {
	return map[string]any{
		"id": it.ID, "email": it.Email, "activity": it.Activity,
		"description": it.Description, "company_code": it.CompanyCode, "created_at": formatTime(it.CreatedAt),
	}
}

// validationError is the 422 of a query that the validator passed but this module refuses.
func validationError(issues []issue) *httpx.AppError {
	return httpx.Validation("Validasi gagal", issues)
}
