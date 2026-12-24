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

	var stored []string
	for _, query := range []string{
		`SELECT name FROM positions`,
		`SELECT first_name FROM users`,
		`SELECT name FROM divisions`,
	} {
		rows, err := pool.Query(ctx(t), query)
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
	}

	// The seed lists these seven names (seed.go): the two system positions, the four level positions, the System
	// division, and the Super Admin first name. A missing name means that the seed changed and this test must follow.
	for _, want := range []string{"Super Admin", "Developer", "C-Level", "Manager", "Kepala Unit", "Staff", "System"} {
		if !slices.Contains(stored, want) {
			t.Errorf("the seed stored no name %q; stored: %v", want, stored)
		}
	}
	for _, name := range stored {
		if got := nametidy.Tidy(name, rules); got != name {
			t.Errorf("seeded name %q would change to %q under the first rules", name, got)
		}
	}
}
