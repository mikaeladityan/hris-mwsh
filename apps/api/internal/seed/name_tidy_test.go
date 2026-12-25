package seed_test

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed"
)

// firstNameTidyRules builds the rules of the first value in the catalog, the value that a new deployment gets.
func firstNameTidyRules(t *testing.T) nametidy.Rules {
	t.Helper()
	reg := settings.NewRegistry()
	if err := hrsettings.RegisterCatalog(reg); err != nil {
		t.Fatal(err)
	}
	for _, p := range reg.Parameters() {
		if p.Key != hrsettings.KeyNameTidyRules {
			continue
		}
		var first struct {
			FixedWords              []string `json:"fixed_words"`
			ShortCapitalsMaxLetters int      `json:"short_capitals_max_letters"`
		}
		if err := json.Unmarshal(p.FirstValue, &first); err != nil {
			t.Fatal(err)
		}
		return nametidy.NewRules(first.FixedWords, first.ShortCapitalsMaxLetters)
	}
	t.Fatal("the catalog has no name_tidy.rules")
	return nametidy.Rules{}
}

// BR78: the seed does not run the tidy function, so each seeded name must already equal its tidy form under the
// first rules. A seed value that the tidy would change fails this test.
func TestSeededNamesEqualTheirTidyFormUnderTheFirstRules(t *testing.T) { // BR78
	fresh(t)
	pool := dbtest.Pool(t)
	var out bytes.Buffer
	if err := seed.Run(ctx(t), pool, &out, options(false, "First-Pass-1")); err != nil {
		t.Fatal(err)
	}
	rules := firstNameTidyRules(t)

	// The seed lists these names (seed.go), each in its own table: the two system positions and the four level
	// positions, the System division, and the Super Admin first name. A missing name in its own table means that the
	// seed changed and this test must follow (ntbe-r1-s12-F1: a name in another table must not stand in for it).
	for _, tc := range []struct {
		query string
		want  []string
	}{
		{`SELECT name FROM positions`, []string{"Super Admin", "Developer", "C-Level", "Manager", "Kepala Unit", "Staff"}},
		{`SELECT name FROM divisions`, []string{"System"}},
		{`SELECT first_name FROM users`, []string{"Super Admin"}},
	} {
		var stored []string
		rows, err := pool.Query(ctx(t), tc.query)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			stored = append(stored, name)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}

		for _, want := range tc.want {
			if !slices.Contains(stored, want) {
				t.Errorf("%s: the seed stored no name %q; stored: %v", tc.query, want, stored)
			}
		}
		for _, name := range stored {
			if got := nametidy.Tidy(name, rules); got != name {
				t.Errorf("%s: seeded name %q would change to %q under the first rules", tc.query, name, got)
			}
		}
	}
}
