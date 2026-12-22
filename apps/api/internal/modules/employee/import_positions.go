package employee

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbacadmin"
)

// lockImportCompanies takes the company advisory lock of each company that has a row with a manager, in ascending
// company id (lock step 2). The rows are ordered by company, so one pass takes each lock once.
func lockImportCompanies(ctx context.Context, tx pgx.Tx, rows []store.ListImportRowsForPublishRow) error {
	var locked string
	for _, r := range rows {
		if r.ManagerID.Valid && r.CompanyID.Valid && r.CompanyID.String != locked {
			if err := placement.LockCompany(ctx, tx, r.CompanyID.String); err != nil {
				return err
			}
			locked = r.CompanyID.String
		}
	}
	return nil
}

// createdByImport counts what the creation step made, for the activity line of the publish.
type createdByImport struct{ positions, jabatan int }

// createImportPositions creates the positions and the Jabatan that the rows need (BR50), through the shared code of
// platform/rbacadmin. It runs inside the publish transaction, before the first employee row, in the order of the
// first row that needs each object. It sets the id of a new position on the rows that use it.
//
// Lock order (D14, N2): DIVISION_TREE (step 4.1), then POSITION_ORDER (4.2), the order of the RBAC screen. The
// caller takes RBAC_GRANT (step 5) after this call. Inside the locks the function re-reads: a position of the same
// name (also one that another admin made meanwhile) is reused, a pair that already has a Jabatan is left alone, and a
// division that is now hidden fails the row with ROW_INVALID. A new Jabatan has no key and a new position is not
// cross-division (rbacadmin). A missing key of the uploader fails the batch with JABATAN_CREATE_FORBIDDEN.
func (s *Service) createImportPositions(ctx context.Context, tx pgx.Tx, uploader auth.User, batchID string,
	rows []store.ListImportRowsForPublishRow) (createdByImport, error) {

	var need []int
	for i, r := range rows {
		if r.CreatesPosition || r.CreatesJabatan {
			need = append(need, i)
		}
	}
	if len(need) == 0 {
		return createdByImport{}, nil
	}
	// The order of the file: the position of the lowest row number gets the lowest new rank.
	sort.Slice(need, func(a, b int) bool { return rows[need[a]].RowNumber < rows[need[b]].RowNumber })

	for _, i := range need {
		r := rows[i]
		if (r.CreatesPosition && !rbac.HasPerm(uploader, rbac.SystemPositionManage)) || !rbac.HasPerm(uploader, rbac.SystemRoleManage) {
			return createdByImport{}, &importFailure{code: contract.EmployeeImportFailureJABATANCREATEFORBIDDEN, rowNumber: int(r.RowNumber)}
		}
	}

	if err := rbacadmin.LockDivisionTree(ctx, tx); err != nil { // step 4.1
		return createdByImport{}, err
	}
	if err := rbacadmin.LockPositionOrder(ctx, tx); err != nil { // step 4.2
		return createdByImport{}, err
	}

	var made createdByImport
	positions := map[string]string{} // lower-case name -> id, for a name that two rows share
	pairs := map[string]bool{}       // division id + position id of a Jabatan that this step has settled
	for _, i := range need {
		r := &rows[i]
		if r.CreatesPosition {
			name := strings.TrimSpace(r.PositionText.String)
			key := strings.ToLower(name)
			id, ok := positions[key]
			if !ok {
				found, exists, err := rbacadmin.FindPosition(ctx, tx, name)
				if err != nil {
					return createdByImport{}, err
				}
				id = found
				if !exists {
					if id, err = rbacadmin.CreatePosition(ctx, tx, name, false); err != nil {
						return createdByImport{}, rowFailureOfCreation(int(r.RowNumber), err)
					}
					made.positions++
					if err := s.logCreated(ctx, tx, uploader, fmt.Sprintf("Posisi baru %s dibuat oleh impor batch %s", name, batchID)); err != nil {
						return createdByImport{}, err
					}
				}
				positions[key] = id
			}
			r.PositionID = pgtype.Text{String: id, Valid: true}
		}
		pair := r.DivisionID.String + "|" + r.PositionID.String
		if pairs[pair] {
			continue
		}
		pairs[pair] = true
		exists, err := rbacadmin.JabatanExists(ctx, tx, r.DivisionID.String, r.PositionID.String)
		if err != nil {
			return createdByImport{}, err
		}
		if exists {
			continue
		}
		if _, err := rbacadmin.CreateRole(ctx, tx, r.DivisionID.String, r.PositionID.String); err != nil {
			return createdByImport{}, rowFailureOfCreation(int(r.RowNumber), err)
		}
		made.jabatan++
		if err := s.logCreated(ctx, tx, uploader, fmt.Sprintf("Jabatan baru untuk posisi %s dibuat oleh impor batch %s", r.PositionID.String, batchID)); err != nil {
			return createdByImport{}, err
		}
	}
	return made, nil
}

// logCreated writes the activity line of one created object: the batch id and the object, no cell value (BR50 item 9).
func (s *Service) logCreated(ctx context.Context, tx pgx.Tx, uploader auth.User, description string) error {
	return s.activity.LogAsTx(ctx, tx, uploader.Email, "", activity.Create, description)
}

// rowFailureOfCreation turns a business error of the shared create code (a hidden division, a system position, a name
// that a system position holds) into a ROW_INVALID failure of the row. Any other error is a system error.
func rowFailureOfCreation(rowNumber int, err error) error {
	var app *httpx.AppError
	if errors.As(err, &app) && (app.Status == http.StatusNotFound || app.Status == http.StatusForbidden || app.Status == http.StatusConflict) {
		return &importFailure{code: contract.EmployeeImportFailureROWINVALID, rowNumber: rowNumber, cause: err}
	}
	return err
}
