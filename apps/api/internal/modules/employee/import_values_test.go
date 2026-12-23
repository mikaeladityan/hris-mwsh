package employee_test

import (
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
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

// BR47, AC99: the row helper tidies the four text columns and maps the four lists; the raw row is not changed.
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

	got := employee.TidyImportRow(row)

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
	numbered := employee.TidyImportRow(rowWith(change{contract.EmployeeImportColumnEmployeeNumber: " abc-77 "}))
	if numbered.EmployeeNumber != "ABC-77" {
		t.Fatalf("employee number = %q, want ABC-77 (trimmed, upper case)", numbered.EmployeeNumber)
	}
}
