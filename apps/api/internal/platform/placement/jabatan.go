package placement

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement/store"
)

// ResolveJabatan returns the id of the Jabatan (role) of the pair (division, position). A pair with no Jabatan
// answers 422 NO_JABATAN_FOR_PAIR: HR does not create Jabatan here (BR12, ASSUMPTION A7). The employee create
// function calls it to pick the role of a new account.
func ResolveJabatan(ctx context.Context, d DBTX, divisionID, positionID string) (string, error) {
	id, err := store.New(d).GetJabatanOfPair(ctx, store.GetJabatanOfPairParams{DivisionID: divisionID, PositionID: positionID})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", unprocessable(CodeNoJabatanForPair, "Tidak ada jabatan untuk pasangan divisi dan posisi ini")
	}
	if err != nil {
		return "", fmt.Errorf("placement: resolve jabatan: %w", err)
	}
	return id, nil
}

// ApplyJabatan gives the account of the employee the Jabatan of the row that Add just wrote (BR12, BR13). It acts
// only on an effective primary row; a temporary or business travel row, and a primary row that starts later,
// return false with no change (a daily job applies the later row). It returns true when the Jabatan changed.
//
// Call it in the transaction of Add: the caller holds the employee row lock (step 3). ApplyJabatan then takes the
// account session lock (step 4) and RBAC_GRANT (step 5), in the order of D14. It runs the rules of the User menu
// through accountadmin.AssertRoleAssignable: no change to the actor own account (403), no system Jabatan (403), and
// the subset rule S2-F2 (403). A change revokes the sessions of the account. Any error means that the caller rolls back.
func ApplyJabatan(ctx context.Context, d DBTX, actorAccountID string, in AddInput, added Added) (bool, error) {
	if added.TypeCode != PrimaryTypeCode || !added.Effective {
		return false, nil
	}
	q := store.New(d)

	account, err := q.GetEmployeeAccountID(ctx, in.EmployeeID)
	if err != nil {
		return false, fmt.Errorf("placement: read employee account: %w", err)
	}
	if !account.Valid {
		return false, fmt.Errorf("placement: employee %s has no account", in.EmployeeID)
	}

	if err := accountadmin.LockSessions(ctx, d, account.String); err != nil {
		return false, err
	}
	if err := accountadmin.LockRbacGrant(ctx, d); err != nil {
		return false, err
	}

	roleID, err := ResolveJabatan(ctx, d, in.DivisionID, in.PositionID)
	if err != nil {
		return false, err
	}
	if err := accountadmin.AssertRoleAssignable(ctx, d, actorAccountID, account.String, roleID); err != nil {
		return false, err
	}

	current, err := q.GetAccountRoleID(ctx, account.String)
	if err != nil {
		return false, fmt.Errorf("placement: read account role: %w", err)
	}
	if current == roleID {
		return false, nil
	}
	n, err := q.SetAccountRole(ctx, store.SetAccountRoleParams{RoleID: roleID, ID: account.String})
	if err != nil {
		return false, fmt.Errorf("placement: set account role: %w", err)
	}
	if n != 1 {
		return false, httpx.NotFound("Akun tidak ditemukan", "")
	}
	// A Role change keeps the sessions (SP-BR12): only the access tokens end.
	if err := accountadmin.StampSessions(ctx, d, account.String); err != nil {
		return false, err
	}
	return true, nil
}
