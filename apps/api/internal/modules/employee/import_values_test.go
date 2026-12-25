package employee_test

import (
	"encoding/json"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// AC94 (BR45): the value table. The match ignores case, edge spaces, and double spaces.
func TestAC94_TheValueTable(t *testing.T) {
	type tc struct {
		kind employee.ImportValueKind
		text string
		want string
		ok   bool
	}
	for _, c := range []tc{
		{employee.ValueReligion, "Muslim", "ISLAM", true},
		{employee.ValueReligion, "  ISLAM ", "ISLAM", true},
		{employee.ValueReligion, "Protestan", "CHRISTIAN", true},
		{employee.ValueReligion, "Kristen", "CHRISTIAN", true},
		{employee.ValueReligion, "Katolik", "CATHOLIC", true},
		{employee.ValueReligion, "Hindu", "HINDU", true},
		{employee.ValueReligion, "Budha", "BUDDHIST", true},
		{employee.ValueReligion, "Buddha", "BUDDHIST", true},
		{employee.ValueReligion, "Khonghucu", "CONFUCIAN", true},
		{employee.ValueReligion, "Lainnya", "OTHERS", true},
		{employee.ValueReligion, "Agnostik", "", false},
		{employee.ValueReligion, "", "", true},
		{employee.ValueGender, "Pria", "MALE", true},
		{employee.ValueGender, "Laki  laki", "MALE", true},
		{employee.ValueGender, "Laki-laki", "MALE", true},
		{employee.ValueGender, "male", "MALE", true},
		{employee.ValueGender, "Wanita", "FEMALE", true},
		{employee.ValueGender, "Perempuan", "FEMALE", true},
		{employee.ValueGender, "???", "", false},
		{employee.ValueMarital, "Single", "SINGLE", true},
		{employee.ValueMarital, "Belum Menikah", "SINGLE", true},
		{employee.ValueMarital, "Menikah", "MARRIED", true},
		{employee.ValueMarital, "Cerai hidup", "DIVORCED", true},
		{employee.ValueMarital, "Cerai Mati", "WIDOWED", true},
		{employee.ValueMarital, "Widower", "WIDOWED", true},
		{employee.ValueMarital, "Rumit", "", false},
		{employee.ValueBlood, "A+", "A", true},
		{employee.ValueBlood, "AB-", "AB", true},
		{employee.ValueBlood, "o", "O", true},
		{employee.ValueBlood, "B", "B", true},
		{employee.ValueBlood, "Z", "", false},
		{employee.ValueBlood, "A+B", "", false},
	} {
		got, ok := employee.MapImportValue(c.kind, c.text)
		if got != c.want || ok != c.ok {
			t.Errorf("MapImportValue(%v, %q) = %q, %v; want %q, %v", c.kind, c.text, got, ok, c.want, c.ok)
		}
	}
}

// firstNameTidyRules builds the rules from the first value of `name_tidy.rules` in the catalog, not from a word list
// of this package (BR71, BR77). A catalog change moves these tests with it.
func firstNameTidyRules(t *testing.T) nametidy.Rules {
	t.Helper()
	reg := settings.NewRegistry()
	if err := hrsettings.RegisterCatalog(reg); err != nil {
		t.Fatalf("register the catalog: %v", err)
	}
	for _, p := range reg.Parameters() {
		if p.Key != hrsettings.KeyNameTidyRules {
			continue
		}
		var v struct {
			FixedWords []string `json:"fixed_words"`
			MaxLetters int      `json:"short_capitals_max_letters"`
		}
		if err := json.Unmarshal(p.FirstValue, &v); err != nil {
			t.Fatalf("first value: %v", err)
		}
		return nametidy.NewRules(v.FixedWords, v.MaxLetters)
	}
	t.Fatal("the catalog has no name_tidy.rules")
	return nametidy.Rules{}
}

// AC165 (BR77): the rules argument decides the spelling. `von` in the fixed words keeps `von` in lower case; the
// same row with the first value rules writes `Von`.
func TestAC165_TheRowHelperUsesTheRulesItReceives(t *testing.T) {
	row := rowWith(change{contract.EmployeeImportColumnFullName: "Hans Von Braun"})

	withVon := employee.TidyImportRow(row, nametidy.NewRules([]string{"von"}, 3))
	first := employee.TidyImportRow(row, firstNameTidyRules(t))

	if withVon.FullName != "Hans von Braun" {
		t.Fatalf("full name with von = %q, want Hans von Braun", withVon.FullName)
	}
	if first.FullName != "Hans Von Braun" {
		t.Fatalf("full name with the first value = %q, want Hans Von Braun", first.FullName)
	}
}

// BR47, AC99: the row helper tidies the four text columns and maps the four lists; the raw row is not changed.
// The rules are the first value of the parameter in the catalog (AC99 results).
func TestAC99_TheRowHelperTidiesTheTextColumnsAndMapsTheLists(t *testing.T) {
	row := rowWith(change{
		contract.EmployeeImportColumnFullName:      "BUDI  SANTOSO",
		contract.EmployeeImportColumnPreferredName: "budi",
		contract.EmployeeImportColumnBirthPlace:    "jakarta barat",
		contract.EmployeeImportColumnPosition:      "admin gudang",
		contract.EmployeeImportColumnReligion:      "Hindu",
		contract.EmployeeImportColumnMaritalStatus: "Menikah",
		contract.EmployeeImportColumnBloodType:     "AB-",
		contract.EmployeeImportColumnGender:        "Pria",
	})

	got := employee.TidyImportRow(row, firstNameTidyRules(t))

	if got.FullName != "Budi Santoso" || got.PreferredName != "Budi" || got.BirthPlace != "Jakarta Barat" || got.Position != "Admin Gudang" {
		t.Fatalf("tidy = %+v", got)
	}
	if got.Religion != "HINDU" || got.MaritalStatus != "MARRIED" || got.BloodType != "AB" || got.Gender != "MALE" {
		t.Fatalf("mapped = %+v", got)
	}
	if row.Value(contract.EmployeeImportColumnFullName) != "BUDI  SANTOSO" {
		t.Fatal("the raw cell changed")
	}
	if got.EmployeeNumber != "" {
		t.Fatalf("employee number = %q, want empty", got.EmployeeNumber)
	}
	numbered := employee.TidyImportRow(rowWith(change{contract.EmployeeImportColumnEmployeeNumber: " abc-77 "}), firstNameTidyRules(t))
	if numbered.EmployeeNumber != "ABC-77" {
		t.Fatalf("employee number = %q, want ABC-77 (trimmed, upper case)", numbered.EmployeeNumber)
	}
}
