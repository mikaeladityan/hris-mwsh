package employee_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// credentialHeader is the header of a credential file that an import made before account links (BR55). The
// download route still serves such a file once (EA-AC3, A9 step 1).
const credentialHeader = "employee_number,full_name,username,initial_password,active_from"

// credentialsOf decrypts the credential file of a batch with the test key and returns its CSV rows (header dropped).
func (e *env) credentialsOf(batchID string) [][]string {
	e.t.Helper()
	var sealed []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT ciphertext FROM employee_import_credentials WHERE batch_id = $1`, batchID).Scan(&sealed); err != nil {
		e.t.Fatalf("read the credential file: %v", err)
	}
	plain, err := employee.DecryptCredentials(testCredentialKey, batchID, sealed)
	if err != nil {
		e.t.Fatalf("decrypt: %v", err)
	}
	records, err := csv.NewReader(bytes.NewReader(plain)).ReadAll()
	if err != nil {
		e.t.Fatal(err)
	}
	if len(records) < 2 || strings.Join(records[0], ",") != credentialHeader {
		e.t.Fatalf("header = %v", records[0])
	}
	return records[1:]
}

// seedCredentialFile stores a credential file as an import made it before the release: the CSV of `count` accounts,
// sealed with the test key and bound to the batch. The publish of today makes no such file.
func (e *env) seedCredentialFile(batchID string, count int) {
	e.t.Helper()
	var csvText strings.Builder
	csvText.WriteString(credentialHeader + "\n")
	for i := range count {
		csvText.WriteString("MDL20261222000" + string(rune('1'+i)) + ",Budi Santoso,budi" + string(rune('a'+i)) + ",Old-Pass-2026!x,2026-12-22\n")
	}
	sealed, err := employee.EncryptCredentials(testCredentialKey, batchID, []byte(csvText.String()))
	if err != nil {
		e.t.Fatal(err)
	}
	mustExec(e.t, e.pool, `INSERT INTO employee_import_credentials (batch_id, ciphertext, account_count) VALUES ($1, $2, $3)`, batchID, sealed, count)
}

// EA-AC2, AA-AC23: 3 creatable rows and 1 resign row make 4 accounts with one shared unusable hash. The batch has no
// credential row, and the publish reads no key: the service has none.
func TestEA_AC2_APublishOfThreeRowsAndOneResignRowMakesFourAccountsWithOneSharedUnusableHash(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	e.svc.SetImportCredentialKey(nil)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{}, fixtureRow{join: "2020-01-01", resign: "2024-06-30", number: "RES-9"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts a JOIN employees x ON x.account_id = a.id`); n != 4 {
		t.Fatalf("%d accounts, want 4", n)
	}
	hash := queryString(t, e.pool, `SELECT min(a.password) FROM accounts a JOIN employees x ON x.account_id = a.id`)
	if n := queryInt(t, e.pool, `SELECT count(DISTINCT a.password)::int FROM accounts a JOIN employees x ON x.account_id = a.id`); n != 1 {
		t.Fatalf("%d distinct hashes, want 1 shared unusable hash", n)
	}
	if !strings.HasPrefix(hash, "$argon2id$") {
		t.Fatalf("hash = %q, want an argon2id hash", hash)
	}
	// aabe-r1-r1-s13-F1: a broken hash such as "$argon2id$" gives an error, so error and result are checked apart.
	// All four accounts share this one hash (the distinct count above is 1).
	for _, known := range []string{defaultPassword, "", "password"} {
		ok, err := auth.VerifyPassword(hash, known)
		if err != nil || ok {
			t.Fatalf("verify %q on the shared hash = %v, %v; want false with no error", known, ok, err)
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, b.id); n != 0 {
		t.Fatalf("%d credential rows, want 0", n)
	}
	// AA-BR1: every account holds the flag and no activation, except the suspended resign account.
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts a JOIN employees x ON x.account_id = a.id
		WHERE a.must_change_password AND a.activated_at IS NULL`); n != 4 {
		t.Fatalf("%d accounts with the flag and no activation, want 4", n)
	}
	if got := e.batchState(b.id); got.status != "PUBLISHED" || got.created != 4 {
		t.Fatalf("batch = %+v, want PUBLISHED with created 4", got)
	}
}

// A batch of resign rows alone needs no credential file and no key, as before.
func TestEA_AC2_ABatchOfResignRowsAloneIsPublished(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	e.svc.SetImportCredentialKey(nil) // aabe-r1-r1-s13-F2: no key, so a stored credential file would be a bug of the publish
	only := e.approvedBatch(fixtureRow{join: "2020-01-01", resign: "2024-06-30", number: "RES-10"})

	if err := e.runPublish(e.publishWorker(), only.id, 1); err != nil {
		t.Fatalf("publish of resign rows: %v", err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, only.id); n != 0 {
		t.Fatalf("%d credential rows for the resign batch, want 0", n)
	}

	if got := e.batchState(only.id); got.status != "PUBLISHED" {
		t.Fatalf("batch = %+v, want PUBLISHED", got)
	}
	hash := queryString(t, e.pool, `SELECT a.password FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.employee_number = 'RES-10'`)
	if ok, err := auth.VerifyPassword(hash, defaultPassword); ok || err != nil || hash == "" {
		t.Fatalf("the resign account hash is empty, broken (%v), or opens with the default password", err)
	}
}

// AC111 worker part: a rollback leaves no account; the retry publishes and makes a new hash.
func TestAC111_ARollbackLeavesNoAccountAndTheRetryMakesThem(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{})
	ctx := context.Background()
	holder, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = holder.Rollback(ctx) })
	if err := accountadmin.LockRbacGrant(ctx, holder); err != nil {
		t.Fatal(err)
	}
	w := e.publishWorker()
	w.SetLimits(300*time.Millisecond, 30*time.Second)
	before := e.rows()

	if err := e.runPublish(w, b.id, 1); err == nil {
		t.Fatal("attempt 1 err = nil, want a transient error")
	}
	if after := e.rows(); after != before {
		t.Fatalf("rows changed after the rollback: before %+v, after %+v", before, after)
	}

	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.runPublish(w, b.id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM accounts a JOIN employees x ON x.account_id = a.id`); n != 2 {
		t.Fatalf("%d accounts after the retry, want 2", n)
	}
}

func queryStrings(t *testing.T, e *env, sql string) []string {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), sql)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	return out
}

// AES-GCM binds an old file to its batch: another batch id or a changed byte refuses to open it (AC118 basis). The
// download of an old file still needs this.
func TestCredentialFileIsBoundToItsBatchAndRefusesAChangedByte(t *testing.T) {
	sealed, err := employee.EncryptCredentials(testCredentialKey, "batch-1", []byte("a,b\n1,2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if plain, err := employee.DecryptCredentials(testCredentialKey, "batch-1", sealed); err != nil || string(plain) != "a,b\n1,2\n" {
		t.Fatalf("round trip = %q, %v", plain, err)
	}
	if _, err := employee.DecryptCredentials(testCredentialKey, "batch-2", sealed); err == nil {
		t.Fatal("another batch id opened the file")
	}
	sealed[len(sealed)-1] ^= 0xff
	if _, err := employee.DecryptCredentials(testCredentialKey, "batch-1", sealed); err == nil {
		t.Fatal("a changed byte did not refuse")
	}
}
