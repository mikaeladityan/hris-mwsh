package rbac_test

import "testing"

// A RESTRICT foreign key fails with SQLSTATE 23001, not 23503 (L395). A second transaction holds an
// uncommitted reference row. The delete pre-check cannot see it, so the delete waits on the row lock and
// then reaches the foreign key fallback. It must answer 409 like the pre-check branch.
func TestDeleteMapsTheRestrictForeignKeyErrorTo409(t *testing.T) {
	cases := []struct {
		name string
		// setup returns the delete path and the statement that the second transaction holds.
		setup func(e *env) (path string, sql string, args []any)
	}{
		{"role with a new account", func(e *env) (string, string, []any) {
			f := e.fixture("fk-role", fixtureOptions{})
			return roleBase + "/" + f.RoleID,
				`INSERT INTO accounts (id, email, password, status, role_id, updated_at)
				 VALUES (gen_random_uuid()::text, 'fk-role@test.local', 'x', 'ACTIVE'::"STATUS", $1, now() AT TIME ZONE 'UTC')`,
				[]any{f.RoleID}
		}},
		{"position with a new role", func(e *env) (string, string, []any) {
			f := e.fixture("fk-pos", fixtureOptions{})
			rank := 30_000
			position := e.position("Dipakai", "fk-pos-free", &rank, false)
			return posBase + "/" + position,
				`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
				 VALUES (gen_random_uuid()::text, 'fk-pos-role', $1, $2, '{}'::text[], now() AT TIME ZONE 'UTC')`,
				[]any{f.DivisionID, position}
		}},
		{"division with a new role", func(e *env) (string, string, []any) {
			f := e.fixture("fk-div", fixtureOptions{})
			division := e.division("Kosong Role", "fk-div-empty", "", false)
			return divBase + "/" + division + "/hard",
				`INSERT INTO roles (id, slug, division_id, position_id, permissions, updated_at)
				 VALUES (gen_random_uuid()::text, 'fk-div-role', $1, $2, '{}'::text[], now() AT TIME ZONE 'UTC')`,
				[]any{division, f.PositionID}
		}},
		{"division with a new assignment", func(e *env) (string, string, []any) {
			f := e.fixture("fk-asg-div", fixtureOptions{})
			division := e.division("Kosong Penugasan", "fk-asg-div-empty", "", false)
			r := e.assignmentRefs("fkdiv")
			return divBase + "/" + division + "/hard", assignmentSQL,
				[]any{r.employee, division, f.PositionID, r.location, r.employeeType, r.assignmentType, r.workArrangement}
		}},
		{"position with a new assignment", func(e *env) (string, string, []any) {
			f := e.fixture("fk-asg-pos", fixtureOptions{})
			rank := 30_001
			position := e.position("Kosong Penugasan", "fk-asg-pos-free", &rank, false)
			r := e.assignmentRefs("fkpos")
			return posBase + "/" + position, assignmentSQL,
				[]any{r.employee, f.DivisionID, position, r.location, r.employeeType, r.assignmentType, r.workArrangement}
		}},
		{"division with a new sub-division", func(e *env) (string, string, []any) {
			division := e.division("Kosong Anak", "fk-div-parent", "", false)
			return divBase + "/" + division + "/hard",
				`INSERT INTO divisions (id, name, slug, parent_id, updated_at)
				 VALUES (gen_random_uuid()::text, 'Anak', 'fk-div-child', $1, now() AT TIME ZONE 'UTC')`,
				[]any{division}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			path, sql, args := tc.setup(e)

			release := e.holdTx(func(exec func(string, ...any)) { exec(sql, args...) })
			pending := e.sendAsync("DELETE", path, e.superToken, nil)
			wantPending(t, pending)
			release()

			wantError(t, await(t, pending), 409, "ConflictError", "CONFLICT")
		})
	}
}
