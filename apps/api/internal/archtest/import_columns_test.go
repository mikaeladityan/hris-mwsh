package archtest_test

import (
	"bytes"
	"encoding/csv"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
)

// AC53 (BR26, BR27): the import column list is one list. The spec enum EmployeeImportColumn, the Go list that the
// validator reads, and the header of the template must hold the same names in the same order. A change of one
// without the others fails here and names the column.

const employeeSpec = "../../../../packages/contract/openapi/components/employee.yaml"

var enumItem = regexp.MustCompile(`^\s+-\s+([a-z_]+)\s*$`)

// specColumns reads the enum values of EmployeeImportColumn, in order, from the text of the spec file. The layout of
// that file is flat, so a line scan is enough and needs no YAML library.
func specColumns(t *testing.T, spec string) []string {
	t.Helper()
	var out []string
	in := false
	for _, line := range strings.Split(spec, "\n") {
		switch {
		case strings.HasPrefix(line, "EmployeeImportColumn:"):
			in = true
		case in && strings.TrimSpace(line) == "" && len(out) > 0:
			return out
		case in && !strings.HasPrefix(line, " ") && line != "":
			return out
		case in:
			if m := enumItem.FindStringSubmatch(line); m != nil {
				out = append(out, m[1])
			}
		}
	}
	return out
}

// columnDiff describes how list differs from want, or returns "" when they are equal.
func columnDiff(listName string, list []string, wantName string, want []string) string {
	var problems []string
	for _, c := range want {
		if !slices.Contains(list, c) {
			problems = append(problems, listName+" lacks the column "+c+" of "+wantName)
		}
	}
	for _, c := range list {
		if !slices.Contains(want, c) {
			problems = append(problems, listName+" holds the column "+c+" that "+wantName+" lacks")
		}
	}
	if len(problems) == 0 && !slices.Equal(list, want) {
		problems = append(problems, listName+" and "+wantName+" hold the same columns in a different order")
	}
	return strings.Join(problems, "; ")
}

func readSpec(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile(employeeSpec)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func templateHeader(t *testing.T) []string {
	t.Helper()
	r := csv.NewReader(bytes.NewReader(employee.BuildImportTemplate(nil)))
	r.FieldsPerRecord = -1
	records, err := r.ReadAll()
	if err != nil || len(records) == 0 {
		t.Fatalf("template: %v, %d records", err, len(records))
	}
	return records[0]
}

func TestImportColumnsTheSpecEnumTheValidatorListAndTheTemplateHeaderAreOneList(t *testing.T) { // AC53
	spec := specColumns(t, readSpec(t))
	if len(spec) == 0 {
		t.Fatal("the spec enum EmployeeImportColumn was not found: the scan is broken")
	}
	list := employee.ImportHeader()

	if d := columnDiff("the Go column list", list, "the spec enum", spec); d != "" {
		t.Fatal(d)
	}
	if d := columnDiff("the template header", templateHeader(t), "the Go column list", list); d != "" {
		t.Fatal(d)
	}
}

// The positive control of AC53: the same comparison fails and names the column when a list differs.
func TestImportColumnsCheckFailsWhenAColumnIsAddedRemovedOrMoved(t *testing.T) { // AC53 control
	spec := specColumns(t, readSpec(t))

	for name, c := range map[string]struct {
		list []string
		want string
	}{
		"a column added to the Go list only": {append(slices.Clone(spec), "extra_column"), "holds the column extra_column"},
		"a column removed from the Go list":  {slices.DeleteFunc(slices.Clone(spec), func(s string) bool { return s == "gender" }), "lacks the column gender"},
		"two columns swapped":                {swap(spec, 0, 1), "different order"},
	} {
		got := columnDiff("the Go column list", c.list, "the spec enum", spec)
		if !strings.Contains(got, c.want) {
			t.Errorf("%s: diff = %q, want it to contain %q", name, got, c.want)
		}
	}
	if d := columnDiff("a", spec, "b", slices.Clone(spec)); d != "" {
		t.Fatalf("equal lists: diff = %q, want none", d)
	}
}

// The scan reads a spec text with a column added, as a change of the spec file would look.
func TestImportColumnsScanReadsAnAddedSpecColumn(t *testing.T) { // AC53 control
	text := "Other:\n  enum:\n    - nope\n\nEmployeeImportColumn:\n  type: string\n  description: >-\n    words - not a value\n  enum:\n    - company_code\n    - nik\n\nNext:\n  enum:\n    - later\n"

	got := specColumns(t, text)

	if want := []string{"company_code", "nik"}; !slices.Equal(got, want) {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	if d := columnDiff("the Go column list", employee.ImportHeader(), "the spec enum", got); d == "" {
		t.Fatal("the Go list and a spec with another column are equal, want a difference")
	}
}

func swap(list []string, i, j int) []string {
	out := slices.Clone(list)
	out[i], out[j] = out[j], out[i]
	return out
}
