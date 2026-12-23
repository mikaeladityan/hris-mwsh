package settings

import (
	"context"
	"slices"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
)

// The lists that a Data Master import serves: the `{list}` values of the contract (SettingsImportList).
const (
	importCompanies = "companies"
	importLocations = "locations"
)

// importMaxFileBytes is the fixed file size limit of the platform (BR43, S06). The row cap is the Settings
// parameter master_data.import.max_rows.
const importMaxFileBytes int64 = 5 << 20

// importChunkSize is the most rows one job transaction writes (BR51).
const importChunkSize = 500

// importList is one list of the import: its columns in file order, its example row, and what it refers to.
// The header row is one ordered list, read by the validator and by the template (BR44).
type importList struct {
	// Name is the `{list}` path value and the `import_type` of the run.
	Name string
	// Kind is the reference list kind of a reference list import; empty for companies and locations.
	Kind string
	// Required and Optional are the columns in file order (`api.md` → Import columns).
	Required, Optional []string
	// Example is the `#CONTOH` row of the template, one cell per column. The first cell starts with `#`, so an unedited template never imports its example (platform BR5).
	Example []string
}

// headers returns every column in file order.
func (l importList) headers() []string { return append(slices.Clone(l.Required), l.Optional...) }

func (l importList) spec() csvimport.Spec {
	return csvimport.Spec{Required: l.Required, Optional: l.Optional}
}

// referenceImportLists maps each reference list path value to its kind in the table (BR39).
var referenceImportLists = map[string]string{
	"location-types":        "location_type",
	"employee-types":        "employee_type",
	"work-arrangements":     "work_arrangement",
	"assignment-types":      "assignment_type",
	"status-change-reasons": "status_change_reason",
}

// importListFor returns the definition of a `{list}` value, or false for any other value (the route answers 404).
func importListFor(name string) (importList, bool) {
	switch name {
	case importCompanies:
		return importList{
			Name: name, Required: []string{"code", "legal_name"},
			Example: []string{"#CONTOH", "Nama Hukum Perusahaan"},
		}, true
	case importLocations:
		return importList{
			Name: name, Required: []string{"company_code", "code", "name", "location_type_code", "time_zone"},
			Example: []string{"#CONTOH", "JKT", "Kantor Pusat", "HQ", "Asia/Jakarta"},
		}, true
	}
	kind, ok := referenceImportLists[name]
	if !ok {
		return importList{}, false
	}
	return importList{
		Name: name, Kind: kind, Required: []string{"code", "name"}, Optional: []string{"sort_order"},
		Example: []string{"#CONTOH", "Nama butir", "10"},
	}, true
}

// requireImportAccess checks the company rule of the list on top of the route key (BR53): the companies import also
// needs `company:access:all`, because the manual create of a company does (BR27). The key of the route is checked
// by RequirePerm before the service runs.
func requireImportAccess(user auth.User, def importList) error {
	if def.Name != importCompanies {
		return nil
	}
	return requireAllCompanies(user, "Hanya pemegang akses semua perusahaan yang dapat mengimpor perusahaan")
}

// importContext resolves the list and the user of a request and applies the company rule of the list.
func importContext(ctx context.Context, list string) (auth.User, importList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return auth.User{}, importList{}, err
	}
	def, ok := importListFor(list)
	if !ok {
		return auth.User{}, importList{}, notFound("Daftar tidak ditemukan")
	}
	if err := requireImportAccess(user, def); err != nil {
		return auth.User{}, importList{}, err
	}
	return user, def, nil
}

// ImportTemplateFile is the template of a list: the file name, the header row, and one `#CONTOH` row (BR44). The
// handler sends it with csvimport.ServeTemplate. It writes no activity line.
type ImportTemplateFile struct {
	Filename string
	Headers  []string
	Notes    [][]string
}

// ImportTemplate checks the list and the company rule and returns the template content.
func (s *Service) ImportTemplate(ctx context.Context, list string) (ImportTemplateFile, error) {
	_, def, err := importContext(ctx, list)
	if err != nil {
		return ImportTemplateFile{}, err
	}
	return ImportTemplateFile{Filename: "templat-" + def.Name + ".csv", Headers: def.headers(), Notes: [][]string{def.Example}}, nil
}
