package user

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// S2-F2: the key rule runs again inside the transaction, under the RBAC_GRANT lock. A Role change that
// commits between the first check and the write must not slip a richer account past the actor. The route
// tests cannot reach this branch, because the first check refuses the same account earlier.
func TestRecheckManageableLockedRefusesAnAccountWithKeysTheActorLacks(t *testing.T) {
	pool := dbtest.Pool(t)
	dbtest.ResetAccessData(t, pool)
	rank := 10
	dbtest.SeedDivision(t, pool, "d1", "")
	dbtest.SeedPosition(t, pool, "p1", &rank, false)
	dbtest.SeedPosition(t, pool, "p2", &rank, false)
	dbtest.SeedPosition(t, pool, "psys", nil, true)
	dbtest.SeedRole(t, pool, "poor", "d1", "p1", []string{rbac.ActivityLogRead})
	dbtest.SeedRole(t, pool, "rich", "d1", "p2", []string{rbac.ActivityLogRead, rbac.MasterUserRead})
	dbtest.SeedRole(t, pool, "sysrole", "d1", "psys", nil)
	dbtest.SeedAccount(t, pool, "actor", "ACTIVE", "poor")
	dbtest.SeedAccount(t, pool, "sysactor", "ACTIVE", "sysrole")
	dbtest.SeedAccount(t, pool, "richacc", "ACTIVE", "rich")
	dbtest.SeedAccount(t, pool, "pooracc", "ACTIVE", "poor")

	recheck := func(id, actorID string) error {
		return db.InTx(context.Background(), pool, func(tx pgx.Tx) error {
			return recheckManageableLocked(context.Background(), store.New(tx), id, actorID)
		})
	}

	var forbidden *httpx.AppError
	if err := recheck("richacc", "actor"); !errors.As(err, &forbidden) || forbidden.Status != 403 {
		t.Fatalf("a richer account: err = %v, want 403", err)
	}
	for name, c := range map[string][2]string{
		"keys the actor holds":   {"pooracc", "actor"},
		"a system actor":         {"richacc", "sysactor"},
		"no actor (hard delete)": {"richacc", ""},
	} {
		if err := recheck(c[0], c[1]); err != nil {
			t.Fatalf("%s: err = %v, want nil", name, err)
		}
	}
}
