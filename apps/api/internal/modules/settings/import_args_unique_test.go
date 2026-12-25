package settings_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

// BR52, J03 (review finding s10-F4): the unique key of the import job is the import id alone. With `ByArgs`, River reads
// only the fields that carry `river:"unique"`; with no tag it reads every field, so two inserts of one run with a
// different actor email would make two live jobs.
func TestImportArgsUniqueByImportIDOnly(t *testing.T) {
	typ := reflect.TypeOf(settings.ImportArgs{})
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		got := field.Tag.Get("river") == "unique"
		if want := field.Name == "ImportID"; got != want {
			t.Errorf("field %s: river unique = %v, want %v", field.Name, got, want)
		}
	}
}

// BR52, J03 (finding mdi-r1-r1-s2-F2): the tag test above does not prove that River applies the key. This test inserts
// through the production insert-only client with the production options of ImportArgs: two inserts of one import id with
// a different actor email give one live job, and a second import id gives its own job.
func TestImportJobTwoInsertsOfOneImportIDGiveOneLiveJob(t *testing.T) {
	f := newImportFixture(t)
	ctx := context.Background()
	client, err := jobs.NewInsertOnlyClient(f.pool)
	if err != nil {
		t.Fatal(err)
	}
	const importID = "11111111-1111-4111-8111-111111111111"
	first := settings.ImportArgs{ImportID: importID, List: "companies", ActorID: "a1", ActorEmail: "one@example.test"}
	second := settings.ImportArgs{ImportID: importID, List: "companies", ActorID: "a1", ActorEmail: "two@example.test"}

	one, err := client.Insert(ctx, first, nil)
	if err != nil || one.UniqueSkippedAsDuplicate {
		t.Fatalf("first insert = %+v, %v; want a new job", one, err)
	}
	two, err := client.Insert(ctx, second, nil)
	if err != nil {
		t.Fatal(err)
	}

	if !two.UniqueSkippedAsDuplicate {
		t.Fatalf("second insert was not skipped as a duplicate: %+v", two)
	}
	live := `SELECT count(*)::int FROM river_job WHERE kind = 'settings_master_data_import' AND args->>'import_id' = $1
		AND state IN ('available', 'pending', 'retryable', 'running', 'scheduled')`
	if n := queryInt(t, f.pool, live, importID); n != 1 {
		t.Fatalf("live jobs for the import id = %d, want 1", n)
	}
	other, err := client.Insert(ctx, settings.ImportArgs{ImportID: "22222222-2222-4222-8222-222222222222", List: "companies", ActorID: "a1"}, nil)
	if err != nil || other.UniqueSkippedAsDuplicate {
		t.Fatalf("insert of another import id = %+v, %v; want a new job", other, err)
	}
}
