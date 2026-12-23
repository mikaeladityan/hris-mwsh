package schedule

import (
	"context"
	"fmt"
	"slices"
	"sort"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const (
	codeOutOfScope          = "OUT_OF_SCOPE"
	codeStaleScope          = "STALE_SCOPE"
	codeEmployeeNotOnBoard  = "EMPLOYEE_NOT_ON_BOARD"
	scopeVersionsMismatchMg = "Versi baris pegawai tidak lengkap atau tidak cocok dengan daftar cakupan"
)

// scopedSave is the scope of an entry save (BR60): the employees in view and the version of each that the client read.
type scopedSave struct {
	on   bool
	ids  []string
	sent map[string]string
}

// checkScope validates the scope of a save before the transaction: one version for each scoped employee (422
// VALIDATION_ERROR), every scoped employee is on the board (422 EMPLOYEE_NOT_ON_BOARD), and no entry is for another
// employee (422 OUT_OF_SCOPE). A save with no scope returns on == false.
func (s *Service) checkScope(ctx context.Context, q *store.Queries, head store.GetRosterRow, in contract.RequestScheduleEntriesSave) (scopedSave, error) {
	if in.ScopeEmployeeIds == nil {
		return scopedSave{}, nil
	}
	out := scopedSave{on: true, ids: []string{}, sent: map[string]string{}}
	for _, id := range *in.ScopeEmployeeIds {
		if !slices.Contains(out.ids, id) {
			out.ids = append(out.ids, id)
		}
	}
	sort.Strings(out.ids)
	if in.ScopeVersions != nil {
		for _, v := range *in.ScopeVersions {
			out.sent[v.EmployeeId] = v.Version
		}
	}
	if len(out.sent) != len(out.ids) || (in.ScopeVersions != nil && len(*in.ScopeVersions) != len(out.ids)) {
		return out, invalid("scope_versions", scopeVersionsMismatchMg)
	}
	for _, id := range out.ids {
		if _, ok := out.sent[id]; !ok {
			return out, invalid("scope_versions", scopeVersionsMismatchMg)
		}
	}
	board, err := q.ListBoardEmployees(ctx, store.ListBoardEmployeesParams{
		CompanyID: head.CompanyID, RosterID: head.ID, LocationID: head.LocationID, PeriodStart: head.PeriodStart, PeriodEnd: head.PeriodEnd,
	})
	if err != nil {
		return out, fmt.Errorf("list board: %w", err)
	}
	onBoard := map[string]bool{}
	for _, e := range board {
		onBoard[e.ID] = true
	}
	for _, id := range out.ids {
		if !onBoard[id] {
			return out, unprocessable("Pegawai tidak ada di papan jadwal", codeEmployeeNotOnBoard, []issue{{Field: "scope_employee_ids", Message: id}})
		}
	}
	for i, e := range in.Entries {
		if !slices.Contains(out.ids, e.EmployeeId) {
			return out, unprocessable("Entri untuk pegawai di luar cakupan", codeOutOfScope,
				[]issue{{Field: fmt.Sprintf("entries[%d].employee_id", i), Message: "Pegawai tidak termasuk cakupan simpan"}})
		}
	}
	return out, nil
}

// verify compares the stored version of each scoped employee with the version that the client sent. It runs under
// the company and chain locks. A difference answers 409 STALE_SCOPE with the changed employees and saves nothing.
func (sc scopedSave) verify(ctx context.Context, q *store.Queries, rosterID string) error {
	current, err := employeeVersions(ctx, q, rosterID, sc.ids)
	if err != nil {
		return err
	}
	var stale []issue
	for _, id := range sc.ids {
		if current[id] != sc.sent[id] {
			stale = append(stale, issue{Field: "scope_versions", Message: id})
		}
	}
	if len(stale) > 0 {
		return httpx.Conflict("Baris pegawai telah diubah; muat ulang papan", codeStaleScope, stale)
	}
	return nil
}
