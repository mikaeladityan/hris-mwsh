package user_test

import (
	"net/http"
	"testing"
)

// Plan N6: the TypeScript API wrote Date.toISOString(), so a whole second ends in ".000Z".
// A Go time.Time field would write "…05Z" and change the wire format.
func TestUserTimestampsKeepThreeFractionDigits(t *testing.T) {
	e := newEnv(t)
	e.seedWorld()
	acc := e.account(1, "ACTIVE", roleRegular, "Test")
	e.exec(`UPDATE accounts SET created_at = '2026-01-02 03:04:05', updated_at = '2026-01-02 03:04:06' WHERE id = $1`, acc)

	d := data(t, e.do(http.MethodGet, base+"/"+acc, e.superToken(), nil), 200)

	if d["created_at"] != "2026-01-02T03:04:05.000Z" || d["updated_at"] != "2026-01-02T03:04:06.000Z" {
		t.Fatalf("created_at = %v, updated_at = %v, want the .000Z form", d["created_at"], d["updated_at"])
	}
}
