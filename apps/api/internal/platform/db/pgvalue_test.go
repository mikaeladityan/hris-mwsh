package db_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
)

func TestTextFromPtr(t *testing.T) {
	empty := ""
	value := "abc"
	cases := []struct {
		name string
		in   *string
		want pgtype.Text
	}{
		{"nil is invalid", nil, pgtype.Text{}},
		{"empty string is valid", &empty, pgtype.Text{String: "", Valid: true}},
		{"value is valid", &value, pgtype.Text{String: "abc", Valid: true}},
	}
	for _, c := range cases {
		if got := db.TextFromPtr(c.in); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestPtrFromText(t *testing.T) {
	if got := db.PtrFromText(pgtype.Text{String: "ignored"}); got != nil {
		t.Errorf("invalid text: got %q, want nil", *got)
	}
	got := db.PtrFromText(pgtype.Text{String: "abc", Valid: true})
	if got == nil || *got != "abc" {
		t.Fatalf("valid text: got %v, want pointer to abc", got)
	}
	got = db.PtrFromText(pgtype.Text{String: "", Valid: true})
	if got == nil || *got != "" {
		t.Fatalf("valid empty text: got %v, want pointer to empty string", got)
	}
}

func TestTextOrNull(t *testing.T) {
	if got := db.TextOrNull(""); got != (pgtype.Text{}) {
		t.Errorf("empty string: got %+v, want invalid", got)
	}
	if got, want := db.TextOrNull("abc"), (pgtype.Text{String: "abc", Valid: true}); got != want {
		t.Errorf("value: got %+v, want %+v", got, want)
	}
}

func TestSubstringPattern(t *testing.T) {
	cases := map[string]string{
		"":        "",
		"plain":   "plain",
		`50%`:     `50\%`,
		"a_b":     `a\_b`,
		`back\sl`: `back\\sl`,
		`%_\`:     `\%\_\\`,
	}
	for in, want := range cases {
		if got := db.SubstringPattern(in); got != want {
			t.Errorf("SubstringPattern(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSubstringSearchText(t *testing.T) {
	if got := db.SubstringSearchText(""); got != (pgtype.Text{}) {
		t.Errorf("empty search: got %+v, want invalid", got)
	}
	if got, want := db.SubstringSearchText("a_b%"), (pgtype.Text{String: `a\_b\%`, Valid: true}); got != want {
		t.Errorf("escaped search: got %+v, want %+v", got, want)
	}
}

func TestErrorCode(t *testing.T) {
	pgErr := &pgconn.PgError{Code: "23505"}
	if got := db.ErrorCode(pgErr); got != "23505" {
		t.Errorf("direct: got %q, want 23505", got)
	}
	if got := db.ErrorCode(fmt.Errorf("wrap: %w", pgErr)); got != "23505" {
		t.Errorf("wrapped: got %q, want 23505", got)
	}
	if got := db.ErrorCode(errors.New("plain")); got != "" {
		t.Errorf("plain error: got %q, want empty", got)
	}
	if got := db.ErrorCode(nil); got != "" {
		t.Errorf("nil: got %q, want empty", got)
	}
}
