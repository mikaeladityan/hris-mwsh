package db

import (
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// TextFromPtr converts an optional string to a pgtype.Text. A nil pointer is NULL (invalid).
// A pointer to "" is a valid empty text.
func TextFromPtr(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// PtrFromText converts a pgtype.Text to an optional string. NULL (invalid) is a nil pointer.
func PtrFromText(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// TextOrNull converts a string to a pgtype.Text. The empty string is NULL (invalid).
func TextOrNull(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

// likeEscaper makes a search text a plain substring in an ILIKE pattern: the backslash, % and _ lose their meaning.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// SubstringPattern escapes s so that an ILIKE pattern treats it as a literal substring.
// The caller adds the surrounding wildcards, or the query does.
func SubstringPattern(s string) string {
	return likeEscaper.Replace(s)
}

// SubstringSearchText returns the escaped ILIKE substring of search as a pgtype.Text.
// An empty search is NULL (invalid), which means "no filter" in the list queries.
func SubstringSearchText(search string) pgtype.Text {
	return TextOrNull(SubstringPattern(search))
}

// ErrorCode returns the SQLSTATE of a Postgres error in the chain of err, or "" when there is none.
func ErrorCode(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code
	}
	return ""
}
