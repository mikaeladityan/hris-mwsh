package accountadmin_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

// usernameShape is the rule of BR58: exactly 3 lowercase letters.
var usernameShape = regexp.MustCompile(`^[a-z]{3}$`)

// The generator (BR58 item 2): the initials of the first three words; with fewer than 3 words the smallest unused
// positions of the name letters fill the gap, so the result keeps the left-to-right order of the letters.
func TestUsernameCandidatesFirstIsTheBase(t *testing.T) {
	for name, want := range map[string]string{
		"Mikael Aditya N":   "man",
		"Ragel Listyino":    "ral",
		"Kujang":            "kuj",
		"Éric Çelik":        "erc", // accents fold; e and c are the initials, r is the next letter of the first word
		"  Budi   Santoso ": "bus",
		"Ana_Maria 100%":    "ana", // one word: the word "100%" has no letter and is skipped
		"A Bob":             "abo", // the first word has no more letters: the next word gives o
		"Mikael Aditya N B": "man", // only the first three words give initials
		"Dewi Sri-Lestari":  "des", // the hyphen is not a split: two words, initials d and s, then e
	} {
		got := accountadmin.UsernameCandidates(name)
		if len(got) == 0 {
			t.Fatalf("UsernameCandidates(%q) is empty, want a base", name)
		}
		if got[0] != want {
			t.Fatalf("UsernameCandidates(%q)[0] = %q, want %q", name, got[0], want)
		}
	}
}

// A name with fewer than 3 letters has no candidate: the account gets no username (BR58 item 6).
func TestUsernameCandidatesOfAShortNameAreEmpty(t *testing.T) {
	for _, name := range []string{"", "   ", "Al", "A B", "100 200", "_%", "😀 😀", "李小龍", "A1 B2"} {
		if got := accountadmin.UsernameCandidates(name); len(got) != 0 {
			t.Fatalf("UsernameCandidates(%q) = %v, want none", name, got)
		}
	}
}

// The order after the base: three-letter subsequences of the name letters with the first letter fixed. Candidates
// whose second letter is a word initial come first, then those whose third letter is a word initial and whose
// second is not, then the rest. Inside a group the positions of the second and the third letter ascend. The same
// string is listed once.
func TestUsernameCandidatesOrder(t *testing.T) {
	got := accountadmin.UsernameCandidates("Mikael Aditya N")
	// Letters: m i k a e l | a d i t y a | n. Initials: m, a (word 2), n.
	want := []string{"man", "mad", "mai", "mat", "may", "maa", "mia", "min", "mka", "mkn"}
	if len(got) < len(want) || !slices.Equal(got[:len(want)], want) {
		t.Fatalf("first candidates = %v, want %v", got[:min(len(got), len(want))], want)
	}
	// The group with no initial in the second and third place comes last: its first member is letters 2 and 3.
	if i := slices.Index(got, "mik"); i < 0 || i < slices.Index(got, "mln") {
		t.Fatalf("mik is at %d, want after every candidate with an initial in the second or third place", i)
	}
	seen := map[string]bool{}
	for _, c := range got {
		if !usernameShape.MatchString(c) {
			t.Fatalf("candidate %q is outside the shape", c)
		}
		if c[0] != 'm' {
			t.Fatalf("candidate %q does not start with the first letter of the name", c)
		}
		if seen[c] {
			t.Fatalf("candidate %q is listed twice", c)
		}
		seen[c] = true
	}
	// The same call gives the same list.
	if again := accountadmin.UsernameCandidates("Mikael Aditya N"); !slices.Equal(got, again) {
		t.Fatal("the candidate list is not deterministic")
	}
}

// "Abc" has one candidate only.
func TestUsernameCandidatesOfThreeLettersIsOne(t *testing.T) {
	if got := accountadmin.UsernameCandidates("Abc"); !slices.Equal(got, []string{"abc"}) {
		t.Fatalf("got %v, want [abc]", got)
	}
}

// A name made of unusual input always gives values of the shape, never an error or a wrong value.
func TestUsernameCandidatesAlwaysHaveTheShape(t *testing.T) {
	for _, name := range []string{
		"Ana_Maria 100%", "Bo\\ Li.", "D'Arc_x%y", "O'Reilly; DROP TABLE accounts;--", "محمد علي", "\x00\x01",
		"Zoë Müller-Åström", strings.Repeat("ab ", 40), "ǅ ǈ", "%", "_", "\\", "'", strings.Repeat("a", 200),
	} {
		for _, c := range accountadmin.UsernameCandidates(name) {
			if !usernameShape.MatchString(c) {
				t.Fatalf("UsernameCandidates(%q) holds %q, want the shape ^[a-z]{3}$", name, c)
			}
		}
	}
}

// fakeStore is the allocator store in memory.
type fakeStore struct {
	names []string
	// lose is the number of inserts that fail as a lost race; each lost race adds the candidate to the taken names,
	// as a concurrent writer that won it would.
	lose     int
	attempts int
}

func (f *fakeStore) TakenIdentifiers(_ context.Context, candidates []string) ([]string, error) {
	var out []string
	for _, n := range f.names {
		if slices.Contains(candidates, n) {
			out = append(out, n)
		}
	}
	return out, nil
}

func (f *fakeStore) InsertUsername(_ context.Context, username, _ string) (bool, error) {
	f.attempts++
	if f.lose > 0 {
		f.lose--
		f.names = append(f.names, username)
		return false, nil
	}
	f.names = append(f.names, username)
	return true, nil
}

func allocate(t *testing.T, f *fakeStore, name string) string {
	t.Helper()
	got, err := accountadmin.AllocateUsername(context.Background(), f, "acc", accountadmin.UsernameCandidates(name))
	if err != nil {
		t.Fatalf("AllocateUsername(%q): %v", name, err)
	}
	return got
}

// BR58 item 2: the first account gets the base; a taken base moves to the next candidate (mad for Mikael Aditya N).
func TestAllocatorTakesTheBaseThenTheNextCandidate(t *testing.T) {
	f := &fakeStore{}
	for i, w := range []string{"man", "mad", "mai", "mat"} {
		if got := allocate(t, f, "Mikael Aditya N"); got != w {
			t.Fatalf("account %d got %q, want %q", i+1, got, w)
		}
	}
	g := &fakeStore{names: []string{"man"}}
	if got := allocate(t, g, "Mikael Aditya N"); got != "mad" {
		t.Fatalf("with man taken got %q, want mad", got)
	}
	// A name of another person that holds the string is not special: the identifier is taken, of any kind.
	h := &fakeStore{names: []string{"ral", "rag"}}
	if got := allocate(t, h, "Ragel Listyino"); got == "ral" || got == "rag" {
		t.Fatalf("got a taken name %q", got)
	}
}

// BR58 item 3: the taken names of every kind block a candidate, and a retired or other-kind name counts the same.
func TestAllocatorSkipsEveryTakenIdentifier(t *testing.T) {
	f := &fakeStore{names: []string{"abc"}} // abc may be an employee number of one deployment
	if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", accountadmin.UsernameCandidates("Abc")); !errors.Is(err, accountadmin.ErrUsernameExhausted) {
		t.Fatalf("err = %v, want ErrUsernameExhausted", err)
	}
	if f.attempts != 0 {
		t.Fatalf("%d inserts, want none", f.attempts)
	}
}

// BR58 item 7: a lost race makes the allocator read again and take the next candidate.
func TestAllocatorALostRaceTakesTheNextCandidate(t *testing.T) {
	f := &fakeStore{lose: 1}
	if got := allocate(t, f, "Mikael Aditya N"); got != "mad" {
		t.Fatalf("got %q, want mad after the loss of man", got)
	}
}

// Ten lost races give ErrUsernameAllocationFailed; nine still succeed.
func TestAllocatorTenLostRacesFail(t *testing.T) {
	f := &fakeStore{lose: 10}
	if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", accountadmin.UsernameCandidates("Mikael Aditya N")); !errors.Is(err, accountadmin.ErrUsernameAllocationFailed) {
		t.Fatalf("err = %v, want ErrUsernameAllocationFailed", err)
	}
	if f.attempts != 10 {
		t.Fatalf("%d insert attempts, want 10", f.attempts)
	}
	g := &fakeStore{lose: 9}
	if got := allocate(t, g, "Mikael Aditya N"); got != accountadmin.UsernameCandidates("Mikael Aditya N")[9] {
		t.Fatalf("after 9 losses got %q, want the tenth candidate", got)
	}
}

// An exhausted name: every candidate is taken. The allocator returns ErrUsernameExhausted and writes nothing.
func TestAllocatorAnExhaustedNameGetsNoUsername(t *testing.T) {
	candidates := accountadmin.UsernameCandidates("Kujang")
	f := &fakeStore{names: slices.Clone(candidates)}
	_, err := accountadmin.AllocateUsername(context.Background(), f, "acc", candidates)
	if !errors.Is(err, accountadmin.ErrUsernameExhausted) {
		t.Fatalf("err = %v, want ErrUsernameExhausted", err)
	}
	if f.attempts != 0 {
		t.Fatalf("%d inserts, want none", f.attempts)
	}
	// A name with no candidate is exhausted at once.
	if _, err := accountadmin.AllocateUsername(context.Background(), &fakeStore{}, "acc", nil); !errors.Is(err, accountadmin.ErrUsernameExhausted) {
		t.Fatalf("no candidate: err = %v, want ErrUsernameExhausted", err)
	}
}

// The guard: a candidate outside the shape is refused before any read or write.
func TestAllocatorRefusesACandidateOutsideTheShape(t *testing.T) {
	f := &fakeStore{}
	for _, c := range []string{"", "ab", "abcd", "1ab", "Abc", "a_c", "a%c", "ab "} {
		if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", []string{c}); !errors.Is(err, accountadmin.ErrUsernameShape) {
			t.Fatalf("candidate %q: err = %v, want ErrUsernameShape", c, err)
		}
	}
	if f.attempts != 0 {
		t.Fatalf("%d inserts, want none", f.attempts)
	}
}

func usernameOf(t *testing.T, tx pgx.Tx, id string) string {
	t.Helper()
	var name string
	err := tx.QueryRow(context.Background(), `SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME'`, id).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// Three creates with one name in one transaction get man, mad, and mai in order.
func TestCreateThreeSameNamesGetTheBaseAndTheNextCandidates(t *testing.T) {
	pool := seed(t)
	var got []string
	err := inTx(t, pool, func(tx pgx.Tx) error {
		for i := 0; i < 3; i++ {
			id, err := accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
				Email: fmt.Sprintf("same%d@example.test", i), PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
				FullName: "Mikael Aditya N",
			})
			if err != nil {
				return err
			}
			got = append(got, usernameOf(t, tx, id))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "man,mad,mai" {
		t.Fatalf("usernames = %v", got)
	}
}

// BR58 item 6: an exhausted name (here a name of 2 letters) creates the account with no USERNAME row. The create
// does not fail.
func TestCreateAnExhaustedNameMakesTheAccountWithoutAUsername(t *testing.T) {
	pool := seed(t)
	err := inTx(t, pool, func(tx pgx.Tx) error {
		id, err := accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "short@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Al",
		})
		if err != nil {
			return err
		}
		if name := usernameOf(t, tx, id); name != "" {
			t.Fatalf("username = %q, want none", name)
		}
		var n int
		if err := tx.QueryRow(context.Background(), `SELECT count(*)::int FROM login_identifiers WHERE account_id = $1 AND kind = 'EMAIL'`, id).Scan(&n); err != nil || n != 1 {
			t.Fatalf("email identifier rows = %d, err = %v; want 1", n, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A race of two accounts on one candidate: one gets man, the other the next. All succeed with different names.
func TestCreateParallelCreatesOfOneNameGetDifferentUsernames(t *testing.T) {
	pool := seed(t)
	const workers = 2
	var wg sync.WaitGroup
	errs := make([]error, workers)
	ids := make([]string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ids[i], errs[i] = createAccount(t, pool, accountadmin.CreateInput{
				Email: fmt.Sprintf("par%d@example.test", i), PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
				FullName: "Mikael Aditya N",
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	rows, err := pool.Query(context.Background(), `SELECT identifier FROM login_identifiers WHERE kind = 'USERNAME' ORDER BY identifier`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	if strings.Join(got, ",") != "mad,man" {
		t.Fatalf("usernames = %v, want mad and man (one each)", got)
	}
}

// The manual change (BR59): exactly 3 letters a-z, lower-cased and trimmed; 2 or 4 letters and any digit answer 422.
func TestSetUsernameRefusesAValueOutsideThreeLetters(t *testing.T) {
	pool := seed(t)
	var id string
	if err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		id, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "set@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Set Person",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"ab", "abcd", "ab1", "a1c", "123", "ab_", "a-c", "", "   ", "ab c", "éab"} {
		err := inTx(t, pool, func(tx pgx.Tx) error {
			_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{AccountID: id, Username: bad})
			return err
		})
		var appErr *httpx.AppError
		if !errors.As(err, &appErr) || appErr.Status != http.StatusUnprocessableEntity {
			t.Fatalf("value %q: err = %v, want 422", bad, err)
		}
	}
	// Positive control: 3 letters, any case and edge space, is accepted and stored in lower case.
	var res accountadmin.SetUsernameResult
	if err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		res, err = accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{AccountID: id, Username: "  QwE "})
		return err
	}); err != nil || res.Username != "qwe" || !res.Changed {
		t.Fatalf("result = %+v, err = %v; want qwe, changed", res, err)
	}
}

// An account with no username (an exhausted name) gets its first one by hand; a taken value answers 409.
func TestSetUsernameGivesAnAccountWithoutOneItsFirstAndRefusesATakenValue(t *testing.T) {
	pool := seed(t)
	var a, b string
	if err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		if a, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "a@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Al",
		}); err != nil {
			return err
		}
		b, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "b@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Bo",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := inTx(t, pool, func(tx pgx.Tx) error {
		_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{AccountID: a, Username: "xyz"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	err := inTx(t, pool, func(tx pgx.Tx) error {
		_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{AccountID: b, Username: "XYZ"})
		return err
	})
	var appErr *httpx.AppError
	if !errors.As(err, &appErr) || appErr.Status != http.StatusConflict {
		t.Fatalf("err = %v, want 409 USERNAME_TAKEN", err)
	}
}

// R1: a self change that names no session family fails closed: an error, no change, and no session ends (the
// caller's session included). The HR path (Self false) still ends every session.
func TestSetUsernameSelfWithoutAFamilyFailsClosed(t *testing.T) {
	pool := seed(t)
	var id string
	if err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		id, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "fam@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Fam Person",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	seedDeviceSession(t, pool, id, "fam-mine")
	seedDeviceSession(t, pool, id, "fam-other")
	before := queryUsername(t, pool, id)

	err := inTx(t, pool, func(tx pgx.Tx) error {
		_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{
			AccountID: id, Username: "qwe", Self: true, Now: time.Now(),
		})
		return err
	})
	if !errors.Is(err, accountadmin.ErrSelfChangeNeedsSession) {
		t.Fatalf("err = %v, want ErrSelfChangeNeedsSession", err)
	}
	if got := queryUsername(t, pool, id); got != before {
		t.Fatalf("username moved from %q to %q", before, got)
	}
	var live int
	if err := pool.QueryRow(context.Background(), `SELECT count(*)::int FROM auth_sessions WHERE account_id = $1 AND ended_at IS NULL`, id).Scan(&live); err != nil || live != 2 {
		t.Fatalf("live sessions = %d, err = %v; want 2", live, err)
	}

	// HR path, as before: no family needed, every session ends.
	if err := inTx(t, pool, func(tx pgx.Tx) error {
		_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{AccountID: id, Username: "qwe"})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT count(*)::int FROM auth_sessions WHERE account_id = $1 AND ended_at IS NULL`, id).Scan(&live); err != nil || live != 0 {
		t.Fatalf("after the HR change live sessions = %d, err = %v; want 0", live, err)
	}
}

// R2: the other sessions end at the Now of the operation that the service passes in, not at a clock read inside.
func TestSetUsernameSelfEndsTheOtherSessionsAtTheGivenNow(t *testing.T) {
	pool := seed(t)
	var id string
	if err := inTx(t, pool, func(tx pgx.Tx) (err error) {
		id, err = accountadmin.Create(context.Background(), tx, accountadmin.CreateInput{
			Email: "now@example.test", PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive, FullName: "Now Person",
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	seedDeviceSession(t, pool, id, "now-mine")
	seedDeviceSession(t, pool, id, "now-other")
	at := time.Date(2031, 5, 6, 7, 8, 9, 0, time.UTC)

	if err := inTx(t, pool, func(tx pgx.Tx) error {
		_, err := accountadmin.SetUsername(context.Background(), tx, accountadmin.SetUsernameInput{
			AccountID: id, Username: "qwe", Self: true, KeepFamilyID: "now-mine", Now: at,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var endedAt time.Time
	if err := pool.QueryRow(context.Background(), `SELECT ended_at FROM auth_sessions WHERE family_id = 'now-other'`).Scan(&endedAt); err != nil || !endedAt.Equal(at) {
		t.Fatalf("ended_at = %v, err = %v; want %v", endedAt, err, at)
	}
	var mineLive bool
	if err := pool.QueryRow(context.Background(), `SELECT ended_at IS NULL FROM auth_sessions WHERE family_id = 'now-mine'`).Scan(&mineLive); err != nil || !mineLive {
		t.Fatalf("the caller session ended (live = %v, err = %v)", mineLive, err)
	}
}

func queryUsername(t *testing.T, pool *pgxpool.Pool, id string) string {
	t.Helper()
	var name string
	err := pool.QueryRow(context.Background(), `SELECT COALESCE((SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME' AND retired_at IS NULL), '')`, id).Scan(&name)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// capture records the SQL of the one query that the store sends, then runs it, so that a test can EXPLAIN it.
type capture struct {
	store.DBTX
	sql  string
	args []any
}

func (c *capture) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	c.sql, c.args = sql, args
	return c.DBTX.Query(ctx, sql, args...)
}

// With 100,000 identifier rows the read of the allocator does not scan the table: it is a lookup by the primary key.
func TestAllocatorReadUsesTheIndexOn100000Rows(t *testing.T) {
	ctx := context.Background()
	pool := seed(t)
	if _, err := pool.Exec(ctx, `INSERT INTO login_identifiers (identifier, kind, account_id)
		SELECT 'emp' || n::text, 'EMPLOYEE_NUMBER', 'target' FROM generate_series(1, 100000) AS n`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM login_identifiers WHERE account_id = 'target'`) })
	if _, err := pool.Exec(ctx, `ANALYZE login_identifiers`); err != nil {
		t.Fatal(err)
	}

	c := &capture{DBTX: pool}
	if _, err := accountadmin.NewUsernameStore(c).TakenIdentifiers(ctx, accountadmin.UsernameCandidates("Mikael Aditya N")); err != nil {
		t.Fatal(err)
	}
	rows, err := pool.Query(ctx, "EXPLAIN "+c.sql, c.args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		plan = append(plan, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if text := strings.Join(plan, "\n"); strings.Contains(text, "Seq Scan") {
		t.Fatalf("the plan scans the table:\n%s", text)
	}
}
