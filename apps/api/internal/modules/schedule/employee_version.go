package schedule

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
)

// emptyVersion is the version of an employee with no row: the SHA-256 of the empty string.
func emptyVersion() string {
	sum := sha256.Sum256(nil)
	return hex.EncodeToString(sum[:])
}

const (
	fieldSeparator = "\x1f"
	rowSeparator   = "\x1e"
	nullMarker     = "\x00"
)

// HashedEntryColumns are the columns of schedule_roster_entries that the employee version covers, and
// ExcludedEntryColumns are the ones left out on purpose (data.md → Employee version). A test fails for a column that is
// in neither list, so a later column cannot be forgotten.
var (
	HashedEntryColumns   = []string{"work_date", "period_no", "shift_id", "is_day_off", "work_mode", "wfa_area_id", "pattern_version_id"}
	ExcludedEntryColumns = []string{"id", "roster_id", "employee_id", "created_at", "updated_at", "wfa_area_kind"}
)

func textOrNull(t pgtype.Text) string {
	if !t.Valid {
		return nullMarker
	}
	return t.String
}

// employeeVersions returns the version of each employee in the roster (BR60): the SHA-256, in lowercase hex, over the
// stored values of the entries ordered by date and period. An employee with no row has the hash of the empty string.
// The caller holds the company and chain locks, so the rows cannot change between this read and the write.
func employeeVersions(ctx context.Context, q *store.Queries, rosterID string, employeeIDs []string) (map[string]string, error) {
	rows, err := q.ListEmployeeVersionRows(ctx, store.ListEmployeeVersionRowsParams{RosterID: rosterID, EmployeeIds: employeeIDs})
	if err != nil {
		return nil, fmt.Errorf("list employee version rows: %w", err)
	}
	parts := map[string][]string{}
	for _, r := range rows {
		workMode := r.WorkMode
		if workMode == "" {
			workMode = nullMarker
		}
		fields := []string{r.WorkDate, r.PeriodNo, textOrNull(r.ShiftID), r.IsDayOff, workMode, textOrNull(r.WfaAreaID), textOrNull(r.PatternVersionID)}
		parts[r.EmployeeID] = append(parts[r.EmployeeID], strings.Join(fields, fieldSeparator))
	}
	out := make(map[string]string, len(employeeIDs))
	for _, id := range employeeIDs {
		sum := sha256.Sum256([]byte(strings.Join(parts[id], rowSeparator)))
		out[id] = hex.EncodeToString(sum[:])
	}
	return out, nil
}

// EmployeeVersions returns the version of each employee in a roster (BR60). The board read of T60 sends them to the
// client; a test reads them to prepare a scoped save. It takes no lock.
func (s *Service) EmployeeVersions(ctx context.Context, rosterID string, employeeIDs []string) (map[string]string, error) {
	return employeeVersions(ctx, store.New(s.pool), rosterID, employeeIDs)
}
