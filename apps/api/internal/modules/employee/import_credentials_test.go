package employee_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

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
	if len(records) < 2 || strings.Join(records[0], ",") != "employee_number,full_name,username,initial_password,active_from" {
		e.t.Fatalf("header = %v", records[0])
	}
	return records[1:]
}

// AC110 and AC108 worker part: 3 accounts, 3 different hashes, none equals the default, each verifies its own value.
func TestAC110_ThreeAccountsGetThreeDifferentHashesAndEachVerifiesItsOwnValue(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	list := e.credentialsOf(b.id)
	if len(list) != 3 {
		t.Fatalf("%d credential entries, want 3", len(list))
	}
	if n := queryInt(t, e.pool, `SELECT account_count FROM employee_import_credentials WHERE batch_id = $1`, b.id); n != 3 {
		t.Fatalf("account_count = %d, want 3", n)
	}
	hashes := map[string]bool{}
	for _, rec := range list {
		number, name, username, plain, from := rec[0], rec[1], rec[2], rec[3], rec[4]
		hash := queryString(t, e.pool, `SELECT a.password FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.employee_number = $1`, number)
		hashes[hash] = true
		if ok, err := auth.VerifyPassword(hash, plain); err != nil || !ok {
			t.Fatalf("the hash of %s does not verify its own value (err %v)", number, err)
		}
		if ok, _ := auth.VerifyPassword(hash, defaultPassword); ok {
			t.Fatalf("the default password opens %s (AC108)", number)
		}
		if v := auth.PasswordPolicyViolations(plain); len(v) > 0 {
			t.Fatalf("policy violations of the value of %s: %v", number, v)
		}
		if name != "Budi Santoso" || from != "2026-12-22" {
			t.Fatalf("entry = %v, want the full name and the join date", rec)
		}
		if got := queryString(t, e.pool, `SELECT l.identifier FROM login_identifiers l JOIN employees x ON x.account_id = l.account_id
			WHERE x.employee_number = $1 AND l.kind = 'USERNAME'`, number); got != username {
			t.Fatalf("username column = %q, want %q", username, got)
		}
	}
	if len(hashes) != 3 {
		t.Fatalf("%d distinct hashes, want 3", len(hashes))
	}
	other := list[1][3]
	if ok, _ := auth.VerifyPassword(queryString(t, e.pool, `SELECT a.password FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.employee_number = $1`, list[0][0]), other); ok {
		t.Fatal("a hash verifies the value of another account")
	}
}

// AC110: the hash phase runs before the transaction begins. A fake hasher looks at the pool when it is called: no
// connection may be checked out then, because an open transaction holds one.
func TestAC110_TheHashPhaseRunsBeforeTheTransactionBegins(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{})
	calls, held := 0, -1
	e.svc.SetPasswordHasherForTest(func(ctx context.Context, plain []string) ([]string, error) {
		calls++
		held = int(e.pool.Stat().AcquiredConns())
		return employee.HashImportPasswordsReal(ctx, plain)
	})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}

	if calls != 1 {
		t.Fatalf("the hasher ran %d times, want 1", calls)
	}
	if held != 0 {
		t.Fatalf("%d connections were checked out during the hash phase, want 0 (no open transaction)", held)
	}
}

// A resign row gets no list entry and an unusable hash; a batch of resign rows alone has no credential file (BR53).
func TestAC110_AResignRowHasNoEntryAndABatchOfResignRowsHasNoFile(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{join: "2020-01-01", resign: "2024-06-30", number: "RES-9"})

	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	list := e.credentialsOf(b.id)
	if len(list) != 1 || list[0][0] != "MDL202612220001" {
		t.Fatalf("entries = %v, want only the active account", list)
	}
	hash := queryString(t, e.pool, `SELECT a.password FROM accounts a JOIN employees x ON x.account_id = a.id WHERE x.employee_number = 'RES-9'`)
	if ok, _ := auth.VerifyPassword(hash, defaultPassword); ok || hash == "" {
		t.Fatal("the resign account hash is empty or opens with the default password")
	}

	only := e.approvedBatch(fixtureRow{join: "2020-01-01", resign: "2024-06-30", number: "RES-10"})
	if err := e.runPublish(e.publishWorker(), only.id, 1); err != nil {
		t.Fatalf("publish of resign rows: %v", err)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials WHERE batch_id = $1`, only.id); n != 0 {
		t.Fatalf("%d credential rows for a batch of resign rows, want 0", n)
	}
	if got := e.batchState(only.id); got.status != "PUBLISHED" {
		t.Fatalf("batch = %+v, want PUBLISHED", got)
	}
}

// AC111 worker part: a rollback leaves no account and no credential file; the retry publishes.
func TestAC111_ARollbackLeavesNoAccountAndNoFileAndTheRetryMakesThem(t *testing.T) {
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
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM employee_import_credentials`); n != 0 {
		t.Fatalf("%d credential rows after a rollback, want 0", n)
	}

	if err := holder.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := e.runPublish(w, b.id, 2); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if got := e.credentialsOf(b.id); len(got) != 2 {
		t.Fatalf("%d entries after the retry, want 2", len(got))
	}
}

// AC117: no log line, activity line, or table value holds a password; the stored bytes hold no password.
func TestAC117_NoPasswordReachesALogAnActivityLineOrTheStoredBytes(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	b := e.approvedBatch(fixtureRow{}, fixtureRow{}, fixtureRow{})
	if err := e.runPublish(e.publishWorker(), b.id, 1); err != nil {
		t.Fatalf("publish: %v", err)
	}
	list := e.credentialsOf(b.id)
	var sealed []byte
	if err := e.pool.QueryRow(context.Background(), `SELECT ciphertext FROM employee_import_credentials WHERE batch_id = $1`, b.id).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	activity := strings.Join(queryStrings(t, e, `SELECT description FROM logging_activities`), "\n")
	logs := e.logs.String()
	for _, rec := range list {
		plain := rec[3]
		switch {
		case bytes.Contains(sealed, []byte(plain)):
			t.Fatalf("the stored bytes hold a password")
		case strings.Contains(activity, plain):
			t.Fatalf("an activity line holds a password")
		case strings.Contains(logs, plain):
			t.Fatalf("a log line holds a password")
		}
	}
	if strings.Contains(logs, string(testCredentialKey)) || strings.Contains(activity, string(testCredentialKey)) {
		t.Fatal("the key reached a log or an activity line")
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

// AES-GCM binds the file to its batch: another batch id or a changed byte refuses to open it (AC118 basis).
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

// BR55: with no key, a batch that creates accounts is not published: a plain error (River retries), nothing is created.
func TestAC117_WithNoKeyABatchThatCreatesAccountsIsNotPublished(t *testing.T) {
	e := newEnv(t)
	e.seedUploader(rbac.EmployeeImport)
	e.svc.SetImportCredentialKey(nil)
	b := e.approvedBatch(fixtureRow{})
	before := e.rows()

	err := e.runPublish(e.publishWorker(), b.id, 1)

	var cancel *river.JobCancelError
	if err == nil || errors.As(err, &cancel) {
		t.Fatalf("err = %v, want a plain error so that River retries", err)
	}
	if got := e.batchState(b.id); got.status != "APPROVED" {
		t.Fatalf("status = %s, want APPROVED", got.status)
	}
	if after := e.rows(); after != before {
		t.Fatalf("rows changed: before %+v, after %+v", before, after)
	}
}
