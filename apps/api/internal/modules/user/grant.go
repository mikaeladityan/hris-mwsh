package user

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// The act-as grant of a user (BR1, BR2, BR14; ADR 0007). The routes hold the system-only guard; the service
// reads the caller in the database again (F3, S05, S14).

// grantActor is the system account that saves the grant. Its id is read in the database, not taken from the token (F3).
type grantActor struct{ id, email string }

// grantChange is the result of a save or a revoke.
type grantChange struct {
	grant contract.ResponseActAsGrant
	// targetEmail is the email of the grantee, for the activity log.
	targetEmail string
	// before holds the names of the Divisions in the set before the change, for the activity log (S14).
	before []string
}

type grantRow = store.ListGrantRowsRow

func divisionNames(rows []grantRow) []string {
	names := make([]string, len(rows))
	for i, row := range rows {
		names[i] = row.DivisionName
	}
	return names
}

func toGrantDTO(accountID string, rows []grantRow) contract.ResponseActAsGrant {
	sorted := slices.Clone(rows)
	slices.SortFunc(sorted, func(a, b grantRow) int {
		if c := cmp.Compare(strings.ToLower(a.DivisionName), strings.ToLower(b.DivisionName)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.DivisionName, b.DivisionName); c != 0 {
			return c
		}
		return cmp.Compare(a.DivisionID, b.DivisionID)
	})
	out := contract.ResponseActAsGrant{AccountId: accountID, DivisionIds: make([]contract.Guid, 0, len(sorted))}
	var latest time.Time
	for _, row := range sorted {
		out.DivisionIds = append(out.DivisionIds, row.DivisionID)
		out.Divisions = append(out.Divisions, struct {
			Id   contract.Guid `json:"id"`
			Name string        `json:"name"`
		}{Id: row.DivisionID, Name: row.DivisionName})
		if row.CreatedAt.Time.After(latest) {
			latest = row.CreatedAt.Time
		}
	}
	if len(sorted) > 0 {
		out.GrantedBy = sorted[0].GrantedBy
	}
	if out.Divisions == nil {
		out.Divisions = []struct {
			Id   contract.Guid `json:"id"`
			Name string        `json:"name"`
		}{}
	}
	out.CreatedAt = jsontime.Time(latest)
	return out
}

// assertSystemCaller is S05, S14: the caller is an active account on a system Position, read in the same
// transaction as the write.
func assertSystemCaller(ctx context.Context, queries *store.Queries, callerID string) error {
	caller, err := queries.ReadActorAccess(ctx, callerID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (caller.Status != store.STATUSACTIVE || !caller.PositionIsSystem)) {
		return httpx.Forbidden("Akses terbatas untuk Developer atau System position", "")
	}
	if err != nil {
		return fmt.Errorf("user: read caller: %w", err)
	}
	return nil
}

// lockGrantee is D13: lock the grantee account row, then read its current Role under the lock.
func lockGrantee(ctx context.Context, queries *store.Queries, accountID string) (store.LockGranteeRow, error) {
	grantee, err := queries.LockGrantee(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return grantee, errUserNotFound()
	}
	if err != nil {
		return grantee, fmt.Errorf("user: lock grantee: %w", err)
	}
	return grantee, nil
}

// getGrant returns the Division ids and names of the grant of one account.
// Errors: 403 when the caller is not an active account on a system Position (read in the database);
// 404 when the account does not exist or holds no grant.
func getGrant(ctx context.Context, pool *pgxpool.Pool, accountID string, actor grantActor) (contract.ResponseActAsGrant, error) {
	queries := store.New(pool)
	if err := assertSystemCaller(ctx, queries, actor.id); err != nil {
		return contract.ResponseActAsGrant{}, err
	}
	if _, err := queries.GetAccountAccess(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseActAsGrant{}, errUserNotFound()
	} else if err != nil {
		return contract.ResponseActAsGrant{}, fmt.Errorf("user: read account: %w", err)
	}
	rows, err := queries.ListGrantRows(ctx, accountID)
	if err != nil {
		return contract.ResponseActAsGrant{}, fmt.Errorf("user: read grant: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseActAsGrant{}, httpx.NotFound("Act-as grant tidak ditemukan", "")
	}
	return toGrantDTO(accountID, rows), nil
}

// setGrant replaces the Division set of the grantee in one transaction after a row lock on the account (D13).
// BR1 (system caller) is the guard of the route; the service refuses a system grantee (409).
func setGrant(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, accountID string, divisionIDs []string, actor grantActor) (grantChange, error) {
	var out grantChange
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := assertSystemCaller(ctx, queries, actor.id); err != nil {
			return err
		}
		grantee, err := lockGrantee(ctx, queries, accountID)
		if err != nil {
			return err
		}
		if grantee.PositionIsSystem {
			return httpx.Conflict("Akun System tidak dapat diberi act-as grant", "ACT_AS_GRANTEE_SYSTEM", nil)
		}

		// Share-lock the Divisions in id order, so a Division delete waits for this save (and the other way).
		wanted := slices.Clone(divisionIDs)
		slices.Sort(wanted)
		wanted = slices.Compact(wanted)
		divisions, err := queries.LockDivisionsShared(ctx, wanted)
		if err != nil {
			return fmt.Errorf("user: lock divisions: %w", err)
		}
		if len(divisions) != len(wanted) {
			return httpx.Validation("Divisi tidak ditemukan", []issue{{Code: "custom", Path: []any{"division_ids"}, Message: "Divisi tidak ditemukan"}})
		}

		before, err := queries.ListGrantRows(ctx, accountID)
		if err != nil {
			return fmt.Errorf("user: read grant: %w", err)
		}
		// A4: a new grant never adds a hidden Division; a Division already in the set stays.
		held := map[string]bool{}
		for _, row := range before {
			held[row.DivisionID] = true
		}
		for _, division := range divisions {
			if division.DeletedAt.Valid && !held[division.ID] {
				return httpx.Conflict("Divisi disembunyikan dan tidak dapat ditambahkan", "DIVISION_HIDDEN", nil)
			}
		}

		if err := queries.DeleteGrantRows(ctx, accountID); err != nil {
			return fmt.Errorf("user: delete grant: %w", err)
		}
		if err := queries.InsertGrantRows(ctx, store.InsertGrantRowsParams{AccountID: accountID, GrantedBy: actor.email, DivisionIds: wanted}); err != nil {
			return fmt.Errorf("user: insert grant: %w", err)
		}
		after, err := queries.ListGrantRows(ctx, accountID)
		if err != nil {
			return fmt.Errorf("user: read grant: %w", err)
		}
		out = grantChange{grant: toGrantDTO(accountID, after), targetEmail: grantee.Email, before: divisionNames(before)}
		// S14: the Division set before and after, in the activity log, in this transaction (BR-L1). A failed row
		// rolls the grant back.
		const heading = "Act-as grant diatur:"
		// The names keep the order of the response (sorted by name), as the log did before.
		afterNames := make([]string, len(out.grant.Divisions))
		for i, division := range out.grant.Divisions {
			afterNames[i] = division.Name
		}
		lines := append(grantLogLines(heading, grantee.Email, "sebelum", out.before), grantLogLines(heading, grantee.Email, "sesudah", afterNames)...)
		return logAccountLinesTx(ctx, tx, w, accountID, lines)
	})
	return out, err
}

// revokeGrant deletes every grant row of the account. 404 when it holds none, also on a repeat.
func revokeGrant(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, accountID string, actor grantActor) (grantChange, error) {
	var out grantChange
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := assertSystemCaller(ctx, queries, actor.id); err != nil {
			return err
		}
		grantee, err := lockGrantee(ctx, queries, accountID)
		if err != nil {
			return err
		}
		before, err := queries.ListGrantRows(ctx, accountID)
		if err != nil {
			return fmt.Errorf("user: read grant: %w", err)
		}
		if len(before) == 0 {
			return httpx.NotFound("Act-as grant tidak ditemukan", "")
		}
		if err := queries.DeleteGrantRows(ctx, accountID); err != nil {
			return fmt.Errorf("user: delete grant: %w", err)
		}
		out = grantChange{targetEmail: grantee.Email, before: divisionNames(before)}
		return logAccountLinesTx(ctx, tx, w, accountID, grantLogLines("Act-as grant dicabut:", grantee.Email, "sebelum", out.before))
	})
	return out, err
}
