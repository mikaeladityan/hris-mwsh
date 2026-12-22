package accountadmin_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin/store"
)

var usernameShape = regexp.MustCompile(`^[a-z][a-z0-9]{2,29}$`)

// AC124 and AC132 (BR58 items 2 and 3): the generator.
func TestAC124_AC132_UsernameBase(t *testing.T) {
	for name, want := range map[string]string{
		"Mikael Aditya N":    "mikaelan",
		"Siti":               "siti",
		"Dewi Sri-Lestari":   "dewis",
		"Éric O'Neil":        "erico",
		"Li":                 "li0",
		"Éric Çelik":         "ericc",
		"Ana_Maria 100%":     "anamaria",
		"Bo\\ Li.":           "bol",
		"D'Arc_x%y":          "darcxy",
		"_%":                 "user",
		"":                   "user",
		"   ":                "user",
		"100 200":            "user",
		"A":                  "a00",
		"  Budi   Santoso  ": "budis",
	} {
		got, err := accountadmin.UsernameBase(name)
		if err != nil || got != want {
			t.Fatalf("UsernameBase(%q) = %q, %v; want %q", name, got, err, want)
		}
	}

	// A name of 40 letters in one word: 30 letters.
	long, err := accountadmin.UsernameBase(strings.Repeat("a", 40))
	if err != nil || long != strings.Repeat("a", 30) {
		t.Fatalf("40 letters = %q, %v; want 30 letters", long, err)
	}
	// The initials at the end go first when the base is over 30.
	cut, err := accountadmin.UsernameBase(strings.Repeat("b", 29) + " Cc Dd")
	if err != nil || cut != strings.Repeat("b", 29)+"c" {
		t.Fatalf("cut = %q, %v; want 29 letters and one initial", cut, err)
	}
}

// AC132: names with wildcard characters, quotes, emoji, and Arabic or Chinese text give a value of the database shape.
func TestAC132_UsernameBaseAlwaysHasTheDatabaseShape(t *testing.T) {
	for _, name := range []string{
		"Ana_Maria 100%", "Bo\\ Li.", "D'Arc_x%y", "_%", "O'Reilly; DROP TABLE accounts;--", "😀 😀", "محمد علي", "李小龍",
		"\x00\x01", "Zoë Müller-Åström", strings.Repeat("ab ", 40), "ǅ ǈ", "%", "_", "\\", "'",
	} {
		got, err := accountadmin.UsernameBase(name)
		if err != nil || !usernameShape.MatchString(got) {
			t.Fatalf("UsernameBase(%q) = %q, %v; want a value of the shape ^[a-z][a-z0-9]{2,29}$", name, got, err)
		}
	}
}

// fakeStore is the allocator store in memory. It filters by the prefix and the regex as the SQL does.
type fakeStore struct {
	names []string
	// lose is the number of inserts that fail as a lost race; each lost race adds the candidate to the taken names,
	// as a concurrent writer that won it would.
	lose     int
	attempts int
}

func (f *fakeStore) TakenIdentifiers(_ context.Context, prefix, shape string) ([]string, error) {
	re := regexp.MustCompile(shape)
	var out []string
	for _, n := range f.names {
		if strings.HasPrefix(n, prefix) && re.MatchString(n) {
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
	base, err := accountadmin.UsernameBase(name)
	if err != nil {
		t.Fatal(err)
	}
	got, err := accountadmin.AllocateUsername(context.Background(), f, "acc", base)
	if err != nil {
		t.Fatalf("AllocateUsername(%q): %v", name, err)
	}
	return got
}

// AC124: ten accounts with one name get the base and 2 to 10; the eleventh gets 11 (no cap of 10 candidates).
func TestAC124_TheAllocatorNumbersSameNamesFromTwoWithoutACap(t *testing.T) {
	f := &fakeStore{}
	want := []string{"mikaelan", "mikaelan2", "mikaelan3", "mikaelan4", "mikaelan5", "mikaelan6", "mikaelan7", "mikaelan8", "mikaelan9", "mikaelan10", "mikaelan11"}
	for i, w := range want {
		if got := allocate(t, f, "Mikael Aditya N"); got != w {
			t.Fatalf("account %d got %q, want %q", i+1, got, w)
		}
	}
}

// AC124: a gap is filled; a longer name is not a number suffix.
func TestAC124_TheAllocatorFillsAGapAndIgnoresALongerName(t *testing.T) {
	f := &fakeStore{names: []string{"mikaelan", "mikaelan2", "mikaelan4", "mikaelanx"}}
	if got := allocate(t, f, "Mikael Aditya N"); got != "mikaelan3" {
		t.Fatalf("got %q, want mikaelan3", got)
	}
	g := &fakeStore{names: []string{"mikaelanx"}}
	if got := allocate(t, g, "Mikael Aditya N"); got != "mikaelan" {
		t.Fatalf("got %q, want mikaelan: mikaelanx is not a suffix", got)
	}
}

// AC124: the base is cut so that base and number stay at 30 characters.
func TestAC124_ThePrefixOfALongBaseIsCutByTheNumber(t *testing.T) {
	base := strings.Repeat("a", 30)
	f := &fakeStore{}
	if got := allocate(t, f, base); got != base {
		t.Fatalf("first = %q", got)
	}
	if got := allocate(t, f, base); got != strings.Repeat("a", 29)+"2" {
		t.Fatalf("second = %q, want 29 letters and 2", got)
	}
	f.names = append(f.names, strings.Repeat("a", 29)+"3")
	if got := allocate(t, f, base); got != strings.Repeat("a", 29)+"4" {
		t.Fatalf("fourth = %q, want 29 letters and 4", got)
	}
}

// AC132: the names anamaria, anamaria2, and anamariab are taken: the account gets anamaria3.
func TestAC132_TheAllocatorReadsOnlyTheSuffixesOfTheBase(t *testing.T) {
	f := &fakeStore{names: []string{"anamaria", "anamaria2", "anamariab"}}
	if got := allocate(t, f, "Ana_Maria 100%"); got != "anamaria3" {
		t.Fatalf("got %q, want anamaria3", got)
	}
}

// AC134 (d11b-F2): the number ABC2 is an identifier of another kind. The allocator reads every kind.
func TestAC134_TheAllocatorSkipsTheIdentifiersOfEveryKind(t *testing.T) {
	f := &fakeStore{names: []string{"abc", "abc2", "abc3"}} // abc2 is the employee number ABC2
	if got := allocate(t, f, "Abc"); got != "abc4" {
		t.Fatalf("got %q, want abc4", got)
	}
	if f.attempts != 1 {
		t.Fatalf("%d insert attempts, want 1: no lost race", f.attempts)
	}
	g := &fakeStore{names: []string{"abc", "abc2"}}
	if got := allocate(t, g, "Abc"); got != "abc3" {
		t.Fatalf("got %q, want abc3", got)
	}
}

// AC125 (BR58 item 7): a forced loss of the first candidate makes the allocator read again and take the next number.
func TestAC125_ALostRaceMakesTheAllocatorReadAgain(t *testing.T) {
	f := &fakeStore{lose: 1}
	if got := allocate(t, f, "Mikael Aditya N"); got != "mikaelan2" {
		t.Fatalf("got %q, want mikaelan2 after the loss of mikaelan", got)
	}
}

// AC125: 10 lost races give ErrUsernameAllocationFailed and the same request later succeeds.
func TestAC125_TenLostRacesFailTheAllocationAndALaterRetrySucceeds(t *testing.T) {
	f := &fakeStore{lose: 10}
	base, _ := accountadmin.UsernameBase("Mikael Aditya N")
	if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", base); !errors.Is(err, accountadmin.ErrUsernameAllocationFailed) {
		t.Fatalf("err = %v, want ErrUsernameAllocationFailed", err)
	}
	if f.attempts != 10 {
		t.Fatalf("%d insert attempts, want 10", f.attempts)
	}
	// 9 losses still succeed (positive control of the boundary).
	g := &fakeStore{lose: 9}
	if got := allocate(t, g, "Mikael Aditya N"); got != "mikaelan10" {
		t.Fatalf("after 9 losses got %q, want mikaelan10", got)
	}
	// The retry on the same store: the losers hold the names, the next call takes the next free one.
	if got := allocate(t, f, "Mikael Aditya N"); got != "mikaelan11" {
		t.Fatalf("retry got %q, want mikaelan11", got)
	}
}

// BR58 item 4: no number from 2 to 9999 is free.
func TestAC133_AFullNumberSpaceFailsTheAllocation(t *testing.T) {
	f := &fakeStore{names: []string{"zed"}}
	for n := 2; n <= 9999; n++ {
		f.names = append(f.names, fmt.Sprintf("zed%d", n))
	}
	base, _ := accountadmin.UsernameBase("Zed")
	if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", base); !errors.Is(err, accountadmin.ErrUsernameAllocationFailed) {
		t.Fatalf("err = %v, want ErrUsernameAllocationFailed", err)
	}
	if f.attempts != 0 {
		t.Fatalf("%d inserts, want none", f.attempts)
	}
}

// AC132: the guard. A base outside the shape is refused before any read or write.
func TestAC132_AllocateRefusesABaseOutsideTheShape(t *testing.T) {
	f := &fakeStore{}
	for _, base := range []string{"", "ab", "1abc", "Abc", "a_c", "a%c", "ab c", strings.Repeat("a", 31)} {
		if _, err := accountadmin.AllocateUsername(context.Background(), f, "acc", base); !errors.Is(err, accountadmin.ErrUsernameShape) {
			t.Fatalf("base %q: err = %v, want ErrUsernameShape", base, err)
		}
	}
	if f.attempts != 0 {
		t.Fatalf("%d inserts, want none", f.attempts)
	}
}

// AC126 allocator part: 3 creates with one name in one transaction get the base, 2, and 3 in order.
func TestAC126_ThreeSameNamesGetTheBaseTwoAndThree(t *testing.T) {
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
			var name string
			if err := tx.QueryRow(context.Background(), `SELECT identifier FROM login_identifiers WHERE account_id = $1 AND kind = 'USERNAME'`, id).Scan(&name); err != nil {
				return err
			}
			got = append(got, name)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "mikaelan,mikaelan2,mikaelan3" {
		t.Fatalf("usernames = %v", got)
	}
}

// AC125: parallel creates of one name all succeed with different usernames and no 500. Each transaction waits for
// the commit of the name it lost, reads again, and takes the next number.
func TestAC125_ParallelCreatesOfOneNameGetDifferentUsernames(t *testing.T) {
	pool := seed(t)
	const workers = 6
	var wg sync.WaitGroup
	errs := make([]error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = createAccount(t, pool, accountadmin.CreateInput{
				Email: fmt.Sprintf("par%d@example.test", i), PasswordHash: "h", RoleID: "narrow", Status: accountadmin.StatusActive,
				FullName: "Parallel Person",
			})
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("create %d: %v", i, err)
		}
	}
	var distinct, total int
	if err := pool.QueryRow(context.Background(), `SELECT count(DISTINCT identifier), count(*) FROM login_identifiers WHERE kind = 'USERNAME' AND identifier ~ '^parallelp[0-9]*$'`).Scan(&distinct, &total); err != nil {
		t.Fatal(err)
	}
	if distinct != workers || total != workers {
		t.Fatalf("%d distinct of %d username rows, want %d", distinct, total, workers)
	}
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

// AC134 and AC124 (d11b-F2): with 100,000 identifier rows the read of the allocator does not scan the table.
func TestAC134_TheAllocatorReadUsesTheIndexOn100000Rows(t *testing.T) {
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
	if _, err := accountadmin.NewUsernameStore(c).TakenIdentifiers(ctx, "mikaelan", "^mikaelan[0-9]*$"); err != nil {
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
