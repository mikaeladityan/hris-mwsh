package accountadmin_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
)

// AC123 (BR57): one canonical form for the three kinds, whatever the case or the edge spaces.
func TestAC123_LoginIdentifierTrimsAndLowerCases(t *testing.T) {
	for _, kind := range []accountadmin.IdentifierKind{accountadmin.KindEmail, accountadmin.KindEmployeeNumber, accountadmin.KindUsername} {
		for _, typed := range []string{"mdl202612220001", "MDL202612220001", " MdL202612220001 ", "\tMDL202612220001\n"} {
			if got := accountadmin.LoginIdentifier(kind, typed); got != "mdl202612220001" {
				t.Fatalf("LoginIdentifier(%s, %q) = %q, want mdl202612220001", kind, typed, got)
			}
		}
	}
}

// BR43: the placeholder has the reserved domain; a real email does not.
func TestIsPlaceholderEmail(t *testing.T) {
	for email, want := range map[string]bool{
		"mdl202612220001@no-email.invalid":   true,
		" MDL202612220001@No-Email.Invalid ": true,
		"budi@example.test":                  false,
		"budi@no-email.invalid.example.test": false,
		"":                                   false,
	} {
		if got := accountadmin.IsPlaceholderEmail(email); got != want {
			t.Fatalf("IsPlaceholderEmail(%q) = %v, want %v", email, got, want)
		}
	}
}

type identifierRow struct{ Identifier, Kind string }

func identifiersOf(t *testing.T, pool *pgxpool.Pool, accountID string) []identifierRow {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT identifier, kind::text FROM login_identifiers WHERE account_id = $1 ORDER BY kind::text`, accountID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []identifierRow
	for rows.Next() {
		var r identifierRow
		if err := rows.Scan(&r.Identifier, &r.Kind); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func createAccount(t *testing.T, pool *pgxpool.Pool, in accountadmin.CreateInput) (string, error) {
	t.Helper()
	var id string
	err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		id, err = accountadmin.Create(context.Background(), tx, in)
		return err
	})
	return id, err
}

// AC123 parity: after a create, every account with a real email has one EMAIL row equal to accounts.email, an
// account with an employee has one EMPLOYEE_NUMBER row equal to lower(number), and each account has one USERNAME row.
func TestAC123_CreateWritesTheIdentifierRowsInTheCanonicalForm(t *testing.T) {
	pool := seed(t)

	id, err := createAccount(t, pool, accountadmin.CreateInput{
		Email: " Budi@Example.Test ", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
		FullName: "Budi Santoso", EmployeeNumber: "MDL202612220001",
	})
	if err != nil {
		t.Fatal(err)
	}
	var email string
	if err := pool.QueryRow(context.Background(), `SELECT email FROM accounts WHERE id = $1`, id).Scan(&email); err != nil {
		t.Fatal(err)
	}
	if email != "budi@example.test" {
		t.Fatalf("accounts.email = %q, want the canonical form", email)
	}
	got := identifiersOf(t, pool, id)
	want := []identifierRow{
		{"budi@example.test", "EMAIL"}, {"mdl202612220001", "EMPLOYEE_NUMBER"}, {"budis", "USERNAME"},
	}
	if len(got) != len(want) {
		t.Fatalf("rows = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("rows = %v, want %v", got, want)
		}
	}
}

// AC123: a User menu account has an email and a username and no number; a placeholder has no EMAIL row.
func TestAC123_ThePlaceholderHasNoEmailRowAndAnAccountWithoutNumberHasNoNumberRow(t *testing.T) {
	pool := seed(t)

	user, err := createAccount(t, pool, accountadmin.CreateInput{
		Email: "menu@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Sari Menu",
	})
	if err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, r := range identifiersOf(t, pool, user) {
		kinds[r.Kind]++
	}
	if kinds["EMAIL"] != 1 || kinds["USERNAME"] != 1 || kinds["EMPLOYEE_NUMBER"] != 0 {
		t.Fatalf("kinds of the User menu account = %v", kinds)
	}

	placeholder, err := createAccount(t, pool, accountadmin.CreateInput{
		Email: "mdl202612220002@no-email.invalid", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
		FullName: "Tanpa Email", EmployeeNumber: "MDL202612220002",
	})
	if err != nil {
		t.Fatal(err)
	}
	kinds = map[string]int{}
	for _, r := range identifiersOf(t, pool, placeholder) {
		kinds[r.Kind]++
	}
	if kinds["EMAIL"] != 0 || kinds["EMPLOYEE_NUMBER"] != 1 || kinds["USERNAME"] != 1 {
		t.Fatalf("kinds of the placeholder account = %v", kinds)
	}
}

// BR43, BR58 item 5: the primary key is shared. A number that equals an existing username answers 409 NUMBER_TAKEN,
// and the rolled back create leaves no account behind.
func TestANumberThatEqualsAUsernameAnswers409AndWritesNothing(t *testing.T) {
	pool := seed(t)
	if _, err := createAccount(t, pool, accountadmin.CreateInput{
		Email: "abc@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Abc",
	}); err != nil {
		t.Fatal(err)
	}

	_, err := createAccount(t, pool, accountadmin.CreateInput{
		Email: "other@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
		FullName: "Other Person", EmployeeNumber: "ABC",
	})
	wantApp(t, err, 409, "NUMBER_TAKEN")
	var n int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM accounts WHERE email = 'other@example.test'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("%d accounts of the failed create remain, want 0", n)
	}
}
