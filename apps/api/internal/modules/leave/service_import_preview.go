package leave

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/csvimport"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/importrun"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// adjustImportItem is one valid row in the stored payload. Row is the source line of the file: the execute job writes
// the operation reference `<import_id>:<row>` from it (BR18, AC27). Units is signed half days.
type adjustImportItem struct {
	Row        int    `json:"row"`
	EmployeeID string `json:"employee_id"`
	Units      int32  `json:"units"`
}

// adjustImportPayload is the payload of an adjustments run: the reason for every row and the valid rows in file order.
// A row with an issue is never in it (BR16).
type adjustImportPayload struct {
	// ChunkRows is the rows of one chunk. The preview stores it, so the job cuts the same spans on every retry.
	ChunkRows int                `json:"chunk_rows"`
	Reason    string             `json:"reason"`
	Items     []adjustImportItem `json:"items"`
}

// adjustCandidate is a row whose cells and employee are valid. The balance check follows for a negative row.
type adjustCandidate struct {
	row  csvimport.Row
	item adjustImportItem
}

// Preview checks every row of the table and stores a `previewed` run of the actor (BR16, BR17). It writes no ledger
// entry. It reads the database in a fixed number of batched queries, however many rows the file has (D09). A row with an
// issue does not stop the preview: it is listed and the run skips it. A row has at most one issue. The checks come in
// this order: formula, required cells, days, employee, duplicate, own number, status, balance.
//
// Note on the check of the balance: a row of a negative value must fit the usable units of the annual bucket today. Rows
// of one employee never add up, because a second row of an employee is a duplicate.
func (a *AdjustImporter) Preview(ctx context.Context, table *csvimport.Table, reason string) (contract.LeaveAdjustmentImportPreview, error) {
	var none contract.LeaveAdjustmentImportPreview
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return none, errors.New("leave: no request user in the context of an adjustment preview")
	}
	reason, err := checkAdjustReason(reason)
	if err != nil {
		return none, err
	}
	scope, err := rbac.CompanyScope(ctx, a.pool, user)
	if err != nil {
		return none, err
	}
	q := store.New(a.pool)

	numberCol, daysCol := table.Col(colEmployeeNumber), table.Col(colDays)
	numbers := make([]string, 0, len(table.Rows))
	for _, r := range table.Rows {
		if key := codeKey(r.Cells[numberCol]); key != "" && !slices.Contains(numbers, key) {
			numbers = append(numbers, key)
		}
	}
	found := map[string]store.ImportAdjustEmployeesRow{}
	if len(numbers) > 0 {
		rows, err := q.ImportAdjustEmployees(ctx, numbers)
		if err != nil {
			return none, fmt.Errorf("leave: read the employees of the upload: %w", err)
		}
		for _, e := range rows {
			found[e.EmployeeNumber] = e
		}
	}
	own, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(user.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return none, fmt.Errorf("leave: get the employee of the actor: %w", err)
	}

	issues := csvimport.NewIssues(0)
	seen := map[string]bool{}
	// formulaFound refuses the whole file for execute (AC21, AB6): the formula guard of the platform lists the cells,
	// and the run keeps no row to write.
	formulaFound := false
	var candidates []adjustCandidate
	for _, r := range table.Rows {
		fail := func(column, code string) {
			issues.Add(csvimport.Issue{Row: r.Number, Column: column, Code: code, Severity: csvimport.SeverityError})
		}
		before := issues.Total()
		csvimport.CheckRow(table, r, issues)
		if issues.Total() > before {
			formulaFound = true
			continue // a formula character: the row is not read any further
		}
		number, days := codeKey(r.Cells[numberCol]), r.Cells[daysCol]
		switch {
		case number == "":
			fail(colEmployeeNumber, issueRequiredMissing)
			continue
		case days == "":
			fail(colDays, issueRequiredMissing)
			continue
		}
		units, code := parseAdjustDays(days)
		if code != "" {
			fail(colDays, code)
			continue
		}
		// An unknown number and a number outside the company access list give the same issue (BR17, S05).
		emp, ok := found[number]
		if !ok || !scope.Allows(emp.CompanyID) {
			fail(colEmployeeNumber, issueEmployeeNotFound)
			continue
		}
		if seen[emp.ID] {
			fail(colEmployeeNumber, issueDuplicateEmployee)
			continue
		}
		seen[emp.ID] = true
		switch {
		case emp.ID == own:
			fail(colEmployeeNumber, issueSelfAdjust)
		case emp.Status != "ACTIVE":
			fail(colEmployeeNumber, issueEmployeeInactive)
		default:
			candidates = append(candidates, adjustCandidate{row: r, item: adjustImportItem{Row: r.Number, EmployeeID: emp.ID, Units: units}})
		}
	}

	// The balance check runs on every row, so the preview shows the balance issues next to the formula issue (s10-F1).
	accepted, err := a.checkBalances(ctx, q, candidates, issues)
	if err != nil {
		return none, err
	}
	if formulaFound {
		accepted = nil
	}
	return a.storePreview(ctx, user.ID, table, reason, accepted, issues)
}

// checkBalances refuses a negative row that is over the usable units of the annual bucket today (WOULD_GO_NEGATIVE).
// One read covers every negative row. It answers the rows that stay valid, in file order.
func (a *AdjustImporter) checkBalances(ctx context.Context, q *store.Queries, rows []adjustCandidate, issues *csvimport.Issues) ([]adjustCandidate, error) {
	var ids []string
	for _, c := range rows {
		if c.item.Units < 0 {
			ids = append(ids, c.item.EmployeeID)
		}
	}
	usable := map[string]int32{}
	if len(ids) > 0 {
		got, err := q.ImportAdjustUsable(ctx, store.ImportAdjustUsableParams{EmployeeIds: ids, AsOf: dateValue(a.businessDate())})
		if err != nil {
			return nil, fmt.Errorf("leave: read the usable balances of the upload: %w", err)
		}
		for _, u := range got {
			usable[u.EmployeeID] = u.UsableUnits
		}
	}
	accepted := make([]adjustCandidate, 0, len(rows))
	for _, c := range rows {
		if c.item.Units < 0 && -c.item.Units > usable[c.item.EmployeeID] {
			issues.Add(csvimport.Issue{Row: c.row.Number, Column: colDays, Code: issueWouldGoNegative, Severity: csvimport.SeverityError})
			continue
		}
		accepted = append(accepted, c)
	}
	return accepted, nil
}

// storePreview builds the answer and stores the run with the payload of the valid rows. A preview with no valid row
// stores no payload; execute refuses it (platform BR12).
func (a *AdjustImporter) storePreview(ctx context.Context, accountID string, table *csvimport.Table, reason string, accepted []adjustCandidate, issues *csvimport.Issues) (contract.LeaveAdjustmentImportPreview, error) {
	var none contract.LeaveAdjustmentImportPreview
	sample := []contract.ImportSampleRow{}
	payload := adjustImportPayload{ChunkRows: adjustImportChunk, Reason: reason, Items: make([]adjustImportItem, 0, len(accepted))}
	for _, c := range accepted {
		payload.Items = append(payload.Items, c.item)
		if len(sample) < adjustSampleRows {
			cells := make(map[string]string, len(table.Headers))
			for i, h := range table.Headers {
				cells[h] = c.row.Cells[i]
			}
			sample = append(sample, contract.ImportSampleRow{RowNumber: c.row.Number, Cells: cells})
		}
	}

	runID := importrun.NewID()
	expires := a.now().Add(importrun.PreviewTTL)
	body := contract.LeaveAdjustmentImportPreview{
		ImportId: runID, TotalRows: len(table.Rows), ValidRows: len(accepted), ErrorRows: issues.ErrorRows(),
		WarningRows: issues.WarningRows(), Issues: importrun.IssuesOf(issues), IssuesTotal: issues.Total(),
		Headers: table.Headers, SampleRows: sample, ExpiresAt: jsontime.Time(expires), Reason: reason,
	}
	previewJSON, err := json.Marshal(body)
	if err != nil {
		return none, err
	}
	var payloadJSON json.RawMessage
	if len(accepted) > 0 {
		if payloadJSON, err = json.Marshal(payload); err != nil {
			return none, err
		}
	}
	// S02: the run and its activity line commit together. The execute writes the summary line of the run (BR18).
	err = db.InTx(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := importrun.NewStore(a.pool).WithClock(a.now).Create(ctx, tx, importrun.CreateParams{
			ID:        runID,
			Scope:     importrun.Scope{Module: importModule, ImportType: adjustImportType, OwnerAccountID: accountID},
			TotalRows: len(accepted), ChunkTotal: len(importrun.FixedSpans(len(accepted), payload.ChunkRows)),
			Preview: previewJSON, Payload: payloadJSON,
		}); err != nil {
			return err
		}
		return a.activity.LogTx(ctx, tx, activity.Create,
			fmt.Sprintf("Pratinjau penyesuaian saldo cuti dari berkas %s: %d baris valid, %d baris bermasalah, alasan: %s", runID, len(accepted), issues.ErrorRows(), reason))
	})
	if err != nil {
		return none, err
	}
	return body, nil
}
