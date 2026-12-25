package referencelist_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

// The input checks run before any query, so a nil DBTX proves that no statement is sent for a bad input.
func TestReferenceListWriterRejectsBadInputBeforeAnyQuery(t *testing.T) {
	long := strings.Repeat("x", 201)
	neg := -1
	big := 10000
	ok := "Cuti Tahunan"
	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{"create blank kind", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Code: "ANNUAL", Name: ok}, "hr@example.test")
			return err
		}, referencelist.ErrUnknownKind},
		{"create lowercase code", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Kind: "leave_type", Code: "annual", Name: ok}, "")
			return err
		}, referencelist.ErrInvalidCode},
		{"create code of 21 characters", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Kind: "leave_type", Code: strings.Repeat("A", 21), Name: ok}, "")
			return err
		}, referencelist.ErrInvalidCode},
		{"create blank name", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Kind: "leave_type", Code: "ANNUAL", Name: "   "}, "")
			return err
		}, referencelist.ErrInvalidName},
		{"create name of 201 characters", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Kind: "leave_type", Code: "ANNUAL", Name: long}, "")
			return err
		}, referencelist.ErrInvalidName},
		{"create sort order above 9999", func() error {
			_, err := referencelist.Create(context.Background(), nil, referencelist.NewItem{Kind: "leave_type", Code: "ANNUAL", Name: ok, SortOrder: 10000}, "")
			return err
		}, referencelist.ErrInvalidSortOrder},
		{"update blank name", func() error {
			blank := " "
			_, err := referencelist.Update(context.Background(), nil, "leave_type", "id-1", referencelist.Change{Name: &blank}, "")
			return err
		}, referencelist.ErrInvalidName},
		{"update negative sort order", func() error {
			_, err := referencelist.Update(context.Background(), nil, "leave_type", "id-1", referencelist.Change{SortOrder: &neg}, "")
			return err
		}, referencelist.ErrInvalidSortOrder},
		{"update sort order above 9999", func() error {
			_, err := referencelist.Update(context.Background(), nil, "leave_type", "id-1", referencelist.Change{SortOrder: &big}, "")
			return err
		}, referencelist.ErrInvalidSortOrder},
		{"update blank id", func() error {
			_, err := referencelist.Update(context.Background(), nil, "leave_type", "", referencelist.Change{}, "")
			return err
		}, referencelist.ErrNotFound},
		{"activate blank kind", func() error {
			_, err := referencelist.Activate(context.Background(), nil, "", "id-1", "")
			return err
		}, referencelist.ErrNotFound},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}
