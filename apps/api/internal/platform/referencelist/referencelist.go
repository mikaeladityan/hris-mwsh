// Package referencelist is the shared writer of reference list items (plan T20, settings delta-time-off §3).
// The settings module writes the generic Data Master lists with it, and the leave module writes the kind
// `leave_type` with it inside the transaction that also writes `leave_types`. A module cannot import another
// module (A04), so the SQL lives here (A08: this package never imports `modules/`).
//
// The caller passes the DBTX and owns the transaction: this package never opens one. It never writes the
// activity log; the caller does, with its own message. Every statement names the pair (kind, id), so an id
// of another kind never matches. That is the composite key of the foreign keys that point at the table.
package referencelist

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist/store"
)

// DBTX is a pool or a transaction.
type DBTX = store.DBTX

// The limits of the table (migration 00003): code format, name length, sort order range.
const (
	maxNameLength = 200
	minSortOrder  = 0
	maxSortOrder  = 9999
)

var codePattern = regexp.MustCompile(`^[A-Z0-9_-]{1,20}$`)

// Errors that a caller maps to its own client error.
var (
	ErrDuplicateCode    = errors.New("referencelist: the code is already used in this kind")
	ErrNotFound         = errors.New("referencelist: no item with this kind and id")
	ErrUnknownKind      = errors.New("referencelist: the kind is not registered")
	ErrInvalidCode      = errors.New("referencelist: the code must match ^[A-Z0-9_-]{1,20}$")
	ErrInvalidName      = errors.New("referencelist: the name must have 1 to 200 characters")
	ErrInvalidSortOrder = errors.New("referencelist: the sort order must be 0 to 9999")
)

const (
	pgForeignKeyViolation = "23503"
	kindForeignKey        = "reference_list_items_kind_fkey"
)

// Item is one row of a reference list.
type Item struct {
	ID        string
	Kind      string
	Code      string
	Name      string
	SortOrder int
	Active    bool
}

// NewItem is the input of Create. The code is final: no function of this package changes it.
type NewItem struct {
	Kind      string
	Code      string
	Name      string
	SortOrder int
}

// Change is the input of Update. A nil field keeps the stored value.
type Change struct {
	Name      *string
	SortOrder *int
}

// Create inserts an item. A taken code returns ErrDuplicateCode without aborting the caller's transaction
// (one INSERT ... ON CONFLICT DO NOTHING, D03). An unregistered kind returns ErrUnknownKind.
// actor is the label written to updated_by (the actor's email, S10); an empty actor stores NULL.
func Create(ctx context.Context, d DBTX, in NewItem, actor string) (Item, error) {
	if strings.TrimSpace(in.Kind) == "" {
		return Item{}, ErrUnknownKind
	}
	if !codePattern.MatchString(in.Code) {
		return Item{}, ErrInvalidCode
	}
	name, err := cleanName(in.Name)
	if err != nil {
		return Item{}, err
	}
	order, err := checkSortOrder(in.SortOrder)
	if err != nil {
		return Item{}, err
	}
	row, err := store.New(d).InsertItem(ctx, store.InsertItemParams{
		Kind: in.Kind, Code: in.Code, Name: name, SortOrder: order, UpdatedBy: actorText(actor),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrDuplicateCode
	}
	if isKindViolation(err) {
		return Item{}, ErrUnknownKind
	}
	if err != nil {
		return Item{}, fmt.Errorf("insert reference list item: %w", err)
	}
	return toItem(row), nil
}

// Update changes the name or the sort order of the item (kind, id). It does not touch the code or the active flag.
// A missing pair returns ErrNotFound.
func Update(ctx context.Context, d DBTX, kind, id string, in Change, actor string) (Item, error) {
	if kind == "" || id == "" {
		return Item{}, ErrNotFound
	}
	params := store.UpdateItemParams{Kind: kind, ID: id, UpdatedBy: actorText(actor)}
	if in.Name != nil {
		name, err := cleanName(*in.Name)
		if err != nil {
			return Item{}, err
		}
		params.Name = pgtype.Text{String: name, Valid: true}
	}
	if in.SortOrder != nil {
		order, err := checkSortOrder(*in.SortOrder)
		if err != nil {
			return Item{}, err
		}
		params.SortOrder = pgtype.Int4{Int32: order, Valid: true}
	}
	row, err := store.New(d).UpdateItem(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("update reference list item: %w", err)
	}
	return toItem(row), nil
}

// Activate sets the active flag of the item (kind, id). The call is idempotent.
func Activate(ctx context.Context, d DBTX, kind, id, actor string) (Item, error) {
	return setActive(ctx, d, kind, id, true, actor)
}

// Deactivate clears the active flag of the item (kind, id). The call is idempotent.
func Deactivate(ctx context.Context, d DBTX, kind, id, actor string) (Item, error) {
	return setActive(ctx, d, kind, id, false, actor)
}

func setActive(ctx context.Context, d DBTX, kind, id string, active bool, actor string) (Item, error) {
	if kind == "" || id == "" {
		return Item{}, ErrNotFound
	}
	row, err := store.New(d).SetItemActive(ctx, store.SetItemActiveParams{
		Kind: kind, ID: id, Active: active, UpdatedBy: actorText(actor),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Item{}, ErrNotFound
	}
	if err != nil {
		return Item{}, fmt.Errorf("set reference list item active: %w", err)
	}
	return toItem(row), nil
}

// isKindViolation reports a foreign key failure on the kind column: the kind is not in reference_list_kinds.
func isKindViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == pgForeignKeyViolation && pgErr.ConstraintName == kindForeignKey
}

func cleanName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameLength {
		return "", ErrInvalidName
	}
	return name, nil
}

func checkSortOrder(order int) (int32, error) {
	if order < minSortOrder || order > maxSortOrder {
		return 0, ErrInvalidSortOrder
	}
	return int32(order), nil
}

func actorText(actor string) pgtype.Text {
	return pgtype.Text{String: actor, Valid: actor != ""}
}

func toItem(r store.ReferenceListItem) Item {
	return Item{ID: r.ID, Kind: r.Kind, Code: r.Code, Name: r.Name, SortOrder: int(r.SortOrder), Active: r.Active}
}
