package organization_test

import (
	"reflect"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization"
)

// BR52, J03 (review finding s3-F2): the unique key of the import job is the import id alone. With `ByArgs`, River reads
// only the fields that carry `river:"unique"`; with no tag it reads every field, so two inserts of one run with a
// different actor email would make two live jobs.
func TestImportArgsUniqueByImportIDOnly(t *testing.T) {
	typ := reflect.TypeOf(organization.ContractTypeImportArgs{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		got := field.Tag.Get("river") == "unique"
		if want := field.Name == "ImportID"; got != want {
			t.Errorf("field %s: river unique = %v, want %v", field.Name, got, want)
		}
	}
}
