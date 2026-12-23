package employee_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Tests of the import readers (plan T13): the batch list, the batch detail, and the row list. The scope is the stored
// company set of the batch (BR25 r11), never the rows. A batch outside the scope answers 404.

// reader is an account that holds perms and the company access list of companies (an account id is unique per test).
func (e *env) reader(id string, perms []string, companies ...string) context.Context {
	e.t.Helper()
	dbtest.SeedPosition(e.t, e.pool, "pos-"+id, nil, false)
	dbtest.SeedRole(e.t, e.pool, "role-"+id, "div", "pos-"+id, perms)
	dbtest.SeedAccount(e.t, e.pool, id, "ACTIVE", "role-"+id)
	for _, company := range companies {
		mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2)`, id, company)
	}
	return auth.WithUser(context.Background(), auth.User{ID: id, Email: id + "@example.test", Perms: perms})
}

// purge moves the batch to a final state the way the publish does: the rows go and the header stays (BR36).
func (e *env) purge(batchID string) {
	e.t.Helper()
	mustExec(e.t, e.pool, `DELETE FROM employee_import_rows WHERE batch_id = $1`, batchID)
	mustExec(e.t, e.pool, `UPDATE employee_import_batches SET status = 'CANCELLED', rows_purged_at = now(), updated_at = now() WHERE id = $1`, batchID)
}

func (e *env) readQuery() employee.ImportBatchQuery {
	return employee.ImportBatchQuery{Page: 1, Take: 25, SortBy: "created_at", SortOrder: "desc"}
}

func batchIDs(list contract.ResponseEmployeeImportBatchList) []string {
	out := make([]string, len(list.Items))
	for i, b := range list.Items {
		out[i] = b.Id
	}
	return out
}

// AC61, AC83 (read part), AC135, AB17: V (import key only) and an approver of company X read the batch of U with
// 200 and `uploaded_by_me` false; an account of company Z gets 404; a batch of two companies is read only by an
// account that holds both. A purged batch keeps its scope: Z still gets 404, X still gets 200 with `companies`.
func TestImportReadScopeFollowsTheStoredCompanySet(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	one := e.mustStage(ctxU, e.goodRow(nil), e.goodRow(nil)) // company MDL only
	two := e.mustStage(ctxU, e.goodRow(nil), e.goodRow(csvRow{"company_code": "FLB", "location_code": "LFLB"}))

	ctxV := e.reader("reader-v", []string{rbac.EmployeeImport}, e.companyMDL)
	ctxApprover := e.reader("reader-approver", []string{rbac.EmployeeImportApprove}, e.companyMDL)
	ctxZ := e.reader("reader-z", []string{rbac.EmployeeImport}, e.companyFLB)
	ctxBoth := e.reader("reader-both", []string{rbac.EmployeeImportApprove}, e.companyMDL, e.companyFLB)

	for name, ctx := range map[string]context.Context{"import key": ctxV, "approve key": ctxApprover} {
		got, err := e.svc.ImportBatch(ctx, one.Id)
		if err != nil {
			t.Fatalf("%s reads the batch of its company: %v", name, err)
		}
		if got.UploadedByMe || len(got.Companies) != 1 || got.Companies[0].Id != e.companyMDL {
			t.Fatalf("%s: uploaded_by_me %v, companies %+v, want false and MDL", name, got.UploadedByMe, got.Companies)
		}
	}
	got, err := e.svc.ImportBatch(ctxU, one.Id)
	if err != nil || !got.UploadedByMe {
		t.Fatalf("uploader: uploaded_by_me %v, err %v, want true", got.UploadedByMe, err)
	}

	_, err = e.svc.ImportBatch(ctxZ, one.Id)
	wantCode(t, err, http.StatusNotFound, "")
	_, err = e.svc.ImportBatch(ctxV, two.Id) // one company of the set is outside the list of V
	wantCode(t, err, http.StatusNotFound, "")
	if _, err := e.svc.ImportBatch(ctxBoth, two.Id); err != nil {
		t.Fatalf("an account of both companies reads the batch of two: %v", err)
	}
	_, err = e.svc.ImportBatch(ctxV, "no-such-batch")
	wantCode(t, err, http.StatusNotFound, "")

	// The list holds the same scope: Z sees neither batch, V sees one, both-company sees two.
	for name, tc := range map[string]struct {
		ctx  context.Context
		want int
	}{"Z": {ctxZ, 0}, "V": {ctxV, 1}, "both": {ctxBoth, 2}, "uploader": {ctxU, 2}} {
		list, err := e.svc.ListImportBatches(tc.ctx, e.readQuery())
		if err != nil || len(list.Items) != tc.want || list.Total != tc.want {
			t.Fatalf("list of %s: %v items, total %d, err %v, want %d", name, batchIDs(list), list.Total, err, tc.want)
		}
	}

	// AC135: the rows are deleted at the final state; the stored set keeps the scope.
	e.purge(one.Id)
	_, err = e.svc.ImportBatch(ctxZ, one.Id)
	wantCode(t, err, http.StatusNotFound, "")
	purged, err := e.svc.ImportBatch(ctxV, one.Id)
	if err != nil || len(purged.Companies) != 1 || purged.Companies[0].Id != e.companyMDL || purged.Status != contract.EmployeeImportStatusCANCELLED {
		t.Fatalf("purged batch for V: %+v, err %v, want 200 with MDL from the stored set", purged, err)
	}
	if purged.RowsPurgedAt == nil || purged.TotalRows != 2 {
		t.Fatalf("purged batch: rows_purged_at %v, total_rows %d, want a time and the counts kept", purged.RowsPurgedAt, purged.TotalRows)
	}
	rows, err := e.svc.ListImportRows(ctxV, one.Id, employee.ImportRowQuery{Page: 1, Take: 25, Tab: "all", SortOrder: "asc"})
	if err != nil || len(rows.Items) != 0 || rows.Total != 0 {
		t.Fatalf("rows of a purged batch: %d items, total %d, err %v, want none (AC104)", len(rows.Items), rows.Total, err)
	}
	_, err = e.svc.ListImportRows(ctxZ, one.Id, employee.ImportRowQuery{Page: 1, Take: 25, Tab: "all", SortOrder: "asc"})
	wantCode(t, err, http.StatusNotFound, "")
}

// BR25 r11: a batch with an empty company set is read only by its uploader, also by an account of the all scope; the
// uploader keeps reading its own batch when its company access changes.
func TestImportReadEmptySetIsForTheUploaderOnly(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	batch := e.mustStage(ctxU, e.goodRow(nil))
	mustExec(t, e.pool, `DELETE FROM employee_import_batch_companies WHERE batch_id = $1`, batch.Id)

	ctxAll := e.reader("reader-all", []string{rbac.EmployeeImportApprove, rbac.CompanyAccessAll})
	ctxV := e.reader("reader-v", []string{rbac.EmployeeImport}, e.companyMDL)
	for name, ctx := range map[string]context.Context{"all scope": ctxAll, "company reader": ctxV} {
		_, err := e.svc.ImportBatch(ctx, batch.Id)
		if err == nil {
			t.Fatalf("%s reads a batch with an empty set", name)
		}
		wantCode(t, err, http.StatusNotFound, "")
		if list, err := e.svc.ListImportBatches(ctx, e.readQuery()); err != nil || len(list.Items) != 0 {
			t.Fatalf("list of %s: %d items, err %v, want none", name, len(list.Items), err)
		}
	}
	if _, err := e.svc.ImportBatch(ctxU, batch.Id); err != nil {
		t.Fatalf("uploader reads its own batch: %v", err)
	}
	mustExec(t, e.pool, `DELETE FROM account_companies WHERE account_id = $1`, uploaderID)
	if _, err := e.svc.ImportBatch(ctxU, batch.Id); err != nil {
		t.Fatalf("uploader without company access reads its own batch: %v", err)
	}

	// An account of the all scope reads a batch that has a set.
	other := e.mustStage(e.stager2(), e.goodRow(nil))
	if _, err := e.svc.ImportBatch(ctxAll, other.Id); err != nil {
		t.Fatalf("all scope reads a batch with a set: %v", err)
	}
}

// stager2 is the uploader again, with the company access list restored (a test may have cleared it).
func (e *env) stager2() context.Context {
	e.t.Helper()
	for _, company := range []string{e.companyMDL, e.companyFLB} {
		mustExec(e.t, e.pool, `INSERT INTO account_companies (account_id, company_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, uploaderID, company)
	}
	return auth.WithUser(context.Background(), auth.User{ID: uploaderID, Email: uploaderID + "@example.test", Perms: importKeys})
}

// AC81 (read part), AC83, BR40: the list filters by state, narrows with uploader=me, sorts, pages, and caps the window.
func TestImportReadBatchListFiltersSortsAndPages(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	small := e.mustStage(ctxU, e.goodRow(nil))
	big := e.mustStage(ctxU, e.goodRow(nil), e.goodRow(nil), e.goodRow(nil))
	ctxV := e.reader("reader-v", []string{rbac.EmployeeImport}, e.companyMDL, e.companyFLB)
	mine := e.mustStage(ctxV, e.goodRow(nil))
	mustExec(t, e.pool, `UPDATE employee_import_batches SET status = 'CANCELLED', updated_at = now() WHERE id = $1`, small.Id)

	q := e.readQuery()
	q.Status = "STAGED"
	list, err := e.svc.ListImportBatches(ctxV, q)
	if err != nil || list.Total != 2 {
		t.Fatalf("status STAGED: total %d, err %v, want 2", list.Total, err)
	}

	q = e.readQuery()
	q.UploaderMe = true
	list, err = e.svc.ListImportBatches(ctxV, q)
	if err != nil || len(list.Items) != 1 || list.Items[0].Id != mine.Id || !list.Items[0].UploadedByMe {
		t.Fatalf("uploader=me: %v, err %v, want only the own batch", batchIDs(list), err)
	}

	q = e.readQuery()
	q.SortBy, q.SortOrder = "total_rows", "desc"
	list, err = e.svc.ListImportBatches(ctxV, q)
	if err != nil || len(list.Items) != 3 || list.Items[0].Id != big.Id {
		t.Fatalf("sort total_rows desc: %v, err %v, want the 3-row batch first", batchIDs(list), err)
	}

	q = e.readQuery()
	q.Take = 2
	first, err := e.svc.ListImportBatches(ctxV, q)
	q.Page = 2
	second, err2 := e.svc.ListImportBatches(ctxV, q)
	if err != nil || err2 != nil || len(first.Items) != 2 || len(second.Items) != 1 || first.Total != 3 || second.Total != 3 {
		t.Fatalf("paging: %d and %d items, totals %d and %d, errors %v %v", len(first.Items), len(second.Items), first.Total, second.Total, err, err2)
	}
	if first.Items[0].Id == second.Items[0].Id || first.Items[1].Id == second.Items[0].Id {
		t.Fatal("the pages share a batch")
	}

	q = e.readQuery()
	q.Page, q.Take = 101, 100 // page × take is 10,100: over the window (D10)
	_, err = e.svc.ListImportBatches(ctxV, q)
	wantCode(t, err, http.StatusUnprocessableEntity, "")
}

// BR40, BR55: the detail holds `expiry_days`, `source_format`, the counts, `credentials_available` (the file exists and
// is younger than the TTL), and the new positions and Jabatan of a batch that still holds rows. It never holds a password.
func TestImportReadDetailFields(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	batch := e.mustStage(ctxU, e.goodRow(nil), e.goodRow(nil))

	got, err := e.svc.ImportBatch(ctxU, batch.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceFormat == nil || *got.SourceFormat != contract.HRISTEMPLATE || got.ExpiryDays == nil || *got.ExpiryDays != 7 {
		t.Fatalf("source format %v, expiry days %v, want HRIS_TEMPLATE and the seed 7", got.SourceFormat, got.ExpiryDays)
	}
	if got.TotalRows != 2 || got.ReadyRows != 2 || got.Reference == "" || got.ContentHash == "" || got.UploaderName == "" {
		t.Fatalf("counts or header fields missing: %+v", got)
	}
	if got.CredentialsAvailable == nil || *got.CredentialsAvailable {
		t.Fatalf("credentials_available = %v, want false before a file exists", got.CredentialsAvailable)
	}
	if got.NewObjects == nil || len(*got.NewObjects) != 0 {
		t.Fatalf("new_objects = %v, want an empty list", got.NewObjects)
	}

	// A row that needs a new position and Jabatan shows in new_objects (BR50).
	mustExec(t, e.pool, `UPDATE employee_import_rows SET creates_position = true, creates_jabatan = true, position_id = NULL, position_tidy = 'Staf Baru'
		WHERE batch_id = $1 AND row_number = 2`, batch.Id) // the first data row is source line 2 (BR68)
	got, err = e.svc.ImportBatch(ctxU, batch.Id)
	if err != nil || got.NewObjects == nil || len(*got.NewObjects) != 2 {
		t.Fatalf("new_objects = %v, err %v, want a POSITION and a JABATAN line", got.NewObjects, err)
	}
	for _, o := range *got.NewObjects {
		if o.Name != "Staf Baru" || o.DivisionName != "div" || o.RowCount != 1 {
			t.Fatalf("new object = %+v, want Staf Baru in div with one row", o)
		}
	}

	// credentials_available: a fresh file counts; an older one than credential_ttl_hours does not (BR55).
	mustExec(t, e.pool, `INSERT INTO employee_import_credentials (batch_id, ciphertext, account_count) VALUES ($1, decode(repeat('ab', 40), 'hex'), 2)`, batch.Id)
	got, _ = e.svc.ImportBatch(ctxU, batch.Id)
	if got.CredentialsAvailable == nil || !*got.CredentialsAvailable {
		t.Fatalf("credentials_available = %v, want true for a fresh file", got.CredentialsAvailable)
	}
	mustExec(t, e.pool, `UPDATE employee_import_credentials SET created_at = now() - interval '25 hours' WHERE batch_id = $1`, batch.Id)
	got, _ = e.svc.ImportBatch(ctxU, batch.Id)
	if got.CredentialsAvailable == nil || *got.CredentialsAvailable {
		t.Fatalf("credentials_available = %v, want false after the TTL", got.CredentialsAvailable)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(strings.ToLower(string(raw)), "password") || strings.Contains(string(raw), "ciphertext") {
		t.Fatalf("the detail holds a password or ciphertext field: %s", raw)
	}
}

// AC90 (import part), AC92 (read part), BR28, BR44: the row list masks the NIK, returns no address, and holds issues as
// {severity, column, code}. The tabs filter, the order and the page work.
func TestImportReadRowsMaskTheNikAndFilterByTab(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	batch := e.mustStage(ctxU,
		e.goodRow(csvRow{"nik": "3201010101010001", "address_id_card": "Jalan Rahasia 9", "address_residential": "Gang Pribadi 5"}),
		e.goodRow(csvRow{"manager_number": "ZZZ999"}), // a warning: the manager is not found (BR51)
		e.goodRow(csvRow{"full_name": ""}),            // an error: a required cell is empty
	)
	ctxV := e.reader("reader-v", []string{rbac.EmployeeImportApprove}, e.companyMDL)

	read := func(tab, order string, page, take int32) contract.ResponseEmployeeImportRowList {
		t.Helper()
		out, err := e.svc.ListImportRows(ctxV, batch.Id, employee.ImportRowQuery{Page: page, Take: take, Tab: tab, SortOrder: order})
		if err != nil {
			t.Fatalf("rows (%s): %v", tab, err)
		}
		return out
	}
	all := read("all", "asc", 1, 25)
	// BR68 (row changed): the numbers are source lines, so the three data rows are lines 2, 3, and 4.
	if all.Total != 3 || len(all.Items) != 3 || all.Items[0].RowNumber != 2 || all.Items[2].RowNumber != 4 {
		t.Fatalf("all: total %d, %d items", all.Total, len(all.Items))
	}
	first := all.Items[0].Values
	if first.NikMasked == nil || *first.NikMasked != "************0001" {
		t.Fatalf("nik_masked = %v, want ************0001", first.NikMasked)
	}
	raw, _ := json.Marshal(all)
	for _, secret := range []string{"3201010101010001", "Jalan Rahasia 9", "Gang Pribadi 5", "address"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("the row list holds %q: %s", secret, raw)
		}
	}
	if first.FullName == nil || first.CompanyCode == nil || *first.CompanyCode != "MDL" {
		t.Fatalf("values = %+v, want the full name and the company code", first)
	}

	for tab, want := range map[string]int{"error": 1, "warning": 1, "ready": 2, "duplicate": 0} {
		if got := read(tab, "asc", 1, 25); got.Total != want || len(got.Items) != want {
			t.Fatalf("tab %s: total %d, %d items, want %d", tab, got.Total, len(got.Items), want)
		}
	}
	errorRow := read("error", "asc", 1, 25).Items[0]
	if errorRow.State != contract.EmployeeImportRowStateERROR || len(errorRow.Issues) == 0 ||
		errorRow.Issues[0].Severity != contract.ImportIssueSeverity(contract.EmployeeImportIssueSeverityERROR) ||
		errorRow.Issues[0].Column == nil || *errorRow.Issues[0].Column != string(contract.EmployeeImportColumnFullName) {
		t.Fatalf("error row = %+v, want an ERROR issue on full_name", errorRow)
	}
	// AC145 (row_number part): the issue item carries the number of its own row (BR64).
	if errorRow.Issues[0].RowNumber != errorRow.RowNumber || errorRow.Issues[0].Params != nil {
		t.Fatalf("issue = %+v, want row_number %d and no params", errorRow.Issues[0], errorRow.RowNumber)
	}
	warn := read("warning", "asc", 1, 25).Items[0]
	if !warn.HasWarning || warn.RowNumber != 3 {
		t.Fatalf("warning row = %+v, want line 3", warn)
	}

	desc := read("all", "desc", 1, 1)
	if len(desc.Items) != 1 || desc.Items[0].RowNumber != 4 || desc.Total != 3 {
		t.Fatalf("desc page 1 of take 1: %+v", desc)
	}
	if page2 := read("all", "desc", 2, 1); len(page2.Items) != 1 || page2.Items[0].RowNumber != 3 {
		t.Fatalf("desc page 2 of take 1: %+v", page2)
	}

	_, err := e.svc.ListImportRows(ctxV, batch.Id, employee.ImportRowQuery{Page: 101, Take: 100, Tab: "all", SortOrder: "asc"})
	wantCode(t, err, http.StatusUnprocessableEntity, "")
}

// AC151 (BR64, A-ADP1): a stored issue holds no row_number. The row list adds the number of its row to the item, and
// keeps the fixed code and the column key. A row-level issue has a null column.
func TestImportReadRowsIssueItemTakesTheRowNumber(t *testing.T) {
	e := newEnv(t)
	ctxU := e.stager(importKeys...)
	batch := e.mustStage(ctxU, e.goodRow(nil))
	mustExec(t, e.pool, `UPDATE employee_import_rows SET row_number = 7, state = 'ERROR',
		issues = '[{"severity":"ERROR","column":"email","code":"INVALID_EMAIL"},{"severity":"WARNING","column":"","code":"NEW_POSITION"}]'::jsonb
		WHERE batch_id = $1`, batch.Id)

	got, err := e.svc.ListImportRows(ctxU, batch.Id, employee.ImportRowQuery{Page: 1, Take: 25, Tab: "all", SortOrder: "asc"})
	if err != nil || len(got.Items) != 1 {
		t.Fatalf("rows = %+v, err %v, want one row", got, err)
	}
	row := got.Items[0]
	if row.RowNumber != 7 || len(row.Issues) != 2 {
		t.Fatalf("row = %+v, want row_number 7 and two issues", row)
	}
	email, rowLevel := row.Issues[0], row.Issues[1]
	if email.RowNumber != 7 || email.Column == nil || *email.Column != "email" || email.Code != "INVALID_EMAIL" ||
		email.Severity != contract.ImportIssueSeverity("ERROR") || email.Params != nil {
		t.Fatalf("issue 0 = %+v, want {7, email, INVALID_EMAIL, ERROR} with no params", email)
	}
	if rowLevel.RowNumber != 7 || rowLevel.Column != nil || rowLevel.Code != "NEW_POSITION" {
		t.Fatalf("issue 1 = %+v, want {7, null column, NEW_POSITION}", rowLevel)
	}
}
