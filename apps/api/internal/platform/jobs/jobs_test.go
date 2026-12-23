package jobs_test

import (
	"context"
	"os"
	"testing"

	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jobs"
)

func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "jobs"))
}

func TestKindNamesAreStableAndDistinct(t *testing.T) {
	if jobs.KindActivityLogCleanup != "activity_log_cleanup" || jobs.KindRefreshTokenCleanup != "refresh_token_cleanup" {
		t.Fatalf("kinds = %q, %q", jobs.KindActivityLogCleanup, jobs.KindRefreshTokenCleanup)
	}
	if jobs.KindActivityLogCleanup == jobs.KindRefreshTokenCleanup {
		t.Fatal("two kinds share one name")
	}
}

// The three Data Master import kinds are stored in river_job: the names never change, and no two kinds share one.
func TestDataMasterImportKindNamesAreStableAndDistinct(t *testing.T) {
	want := map[string]string{
		jobs.KindSettingsMasterDataImport:       "settings_master_data_import",
		jobs.KindOrganizationContractTypeImport: "organization_contract_type_import",
		jobs.KindRBACStructureImport:            "rbac_structure_import",
	}
	if len(want) != 3 {
		t.Fatalf("two import kinds share one name: %v", want)
	}
	for got, name := range want {
		if got != name {
			t.Fatalf("kind = %q, want %q", got, name)
		}
	}
}

// ADR 0034 §2: one migrate run sets up River's tables too.
func TestMigrateCreatesRiverTablesAndIsRepeatable(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)

	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatalf("second run must be a no-op: %v", err)
	}
	var n int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM information_schema.tables
		WHERE table_schema='public' AND table_name IN ('river_job','river_leader','river_queue')`).Scan(&n)
	if err != nil || n != 3 {
		t.Fatalf("river tables = %d, err = %v", n, err)
	}
}

// ADR 0034 §1 and §4: cmd/api only inserts; the insert joins the caller's transaction.
func TestInsertOnlyClientInsertsInTransaction(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	client, err := jobs.NewInsertOnlyClient(pool)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.InsertTx(ctx, tx, probeArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM river_job WHERE kind = 'probe'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("rolled-back insert left %d rows, err = %v", n, err)
	}
}

func TestWorkerClientBuilds(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	if err := jobs.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	workers := river.NewWorkers()
	river.AddWorker(workers, &probeWorker{})
	client, err := jobs.NewWorkerClient(pool, workers, nil)
	if err != nil {
		t.Fatal(err)
	}
	if client == nil {
		t.Fatal("nil client")
	}
}

type probeArgs struct{}

func (probeArgs) Kind() string { return "probe" }

type probeWorker struct {
	river.WorkerDefaults[probeArgs]
}

func (*probeWorker) Work(context.Context, *river.Job[probeArgs]) error { return nil }
