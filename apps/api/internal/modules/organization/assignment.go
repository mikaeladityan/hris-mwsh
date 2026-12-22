package organization

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
)

// maxReasonLength is the width of employee_assignments.cancel_reason, in characters.
const maxReasonLength = 500

// AssignmentInput is the body of an assignment add (BR1). Dates are business dates. The end date is the first
// day that the row no longer applies. The priority is never an input: the Settings policy gives it (BR2).
type AssignmentInput struct {
	IdempotencyKey    string
	AssignmentTypeID  string
	DivisionID        string
	PositionID        string
	LocationID        string
	EmployeeTypeID    string
	WorkArrangementID string
	ManagerID         *string
	StartDate         time.Time
	EndDate           *time.Time
}

// AddAssignment adds one assignment row to the employee (BR1 to BR14, BR23). The request user comes from ctx.
//
// One transaction holds the whole write. Lock order (D14, employee/flow.md): the request lock (step 1), then
// placement.Add takes the company advisory lock (step 2, only with a manager) and the employee row (step 3),
// then placement.ApplyJabatan takes the account session lock (step 4) and RBAC_GRANT (step 5). The key row and
// the activity log line commit with the effect, so a failed request leaves neither (S11, S02).
func (s *Service) AddAssignment(ctx context.Context, employeeID string, in AssignmentInput) (contract.ResponseAssignment, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseAssignment{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseAssignment{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "assignment.create:"+employeeID, in.hashFields())
	if err != nil {
		return contract.ResponseAssignment{}, err
	}

	var out contract.ResponseAssignment
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := req.lock(ctx, q); err != nil {
			return err
		}
		emp, err := employeeInScope(ctx, q, scope, employeeID)
		if err != nil {
			return err
		}
		// A replay answers the first result before any rule of this request runs (L232).
		prior, err := req.peek(ctx, q)
		if err != nil {
			return err
		}
		if prior != nil {
			out, err = readAssignment(ctx, q, prior.resultID)
			if isNoRows(err) || (err == nil && out.EmployeeId != employeeID) {
				return errReplayGone()
			}
			return err
		}

		add := placement.AddInput{
			EmployeeID: employeeID, AssignmentTypeID: in.AssignmentTypeID, DivisionID: in.DivisionID,
			PositionID: in.PositionID, LocationID: in.LocationID, EmployeeTypeID: in.EmployeeTypeID,
			WorkArrangementID: in.WorkArrangementID, ManagerID: in.ManagerID, StartsOn: in.StartDate, EndsOn: in.EndDate,
			DecidedByAccountID: user.ID, DecidedByName: actorName(user),
		}
		added, err := s.placer.Add(ctx, tx, add)
		if err != nil {
			return err
		}
		if _, err := placement.ApplyJabatan(ctx, tx, user.ID, add, added); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultAssignment, added.ID); err != nil {
			return err
		}
		desc := fmt.Sprintf("Penugasan %s karyawan %s dibuat (kolom: tipe, divisi, posisi, lokasi, tipe karyawan, mode kerja, atasan, tanggal mulai, tanggal selesai)",
			added.ID, emp.EmployeeNumber)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.CompanyID}, activity.Create, desc); err != nil {
			return err
		}
		out, err = readAssignment(ctx, q, added.ID)
		return err
	})
	return out, err
}

// CancelAssignment cancels a wrong live row with a reason (BR10). The row never applies again and never blocks an
// overlap. The close of the previous row stays: HR adds the correct row next. A row that is cancelled already
// answers 409 (D12: the conditional update decides, so two parallel cancels give one success).
func (s *Service) CancelAssignment(ctx context.Context, id, reason string) (contract.ResponseAssignment, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseAssignment{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseAssignment{}, err
	}

	var out contract.ResponseAssignment
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		owner, err := q.GetAssignmentOwner(ctx, id)
		if isNoRows(err) || (err == nil && !scope.Allows(owner.CompanyID)) {
			return notFoundAssignment()
		}
		if err != nil {
			return fmt.Errorf("read assignment owner: %w", err)
		}
		reason = strings.TrimSpace(reason)
		if n := utf8.RuneCountInString(reason); n == 0 || n > maxReasonLength {
			return httpx.Validation("Alasan pembatalan wajib diisi (1 sampai 500 karakter)", nil)
		}

		// Lock step 3: the employee row, as every write of an employee row does.
		if err := q.LockEmployeeRow(ctx, owner.EmployeeID); err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}
		n, err := q.CancelAssignment(ctx, store.CancelAssignmentParams{Reason: reason, CancelledByAccountID: user.ID, ID: id})
		if err != nil {
			return fmt.Errorf("cancel assignment: %w", err)
		}
		if n == 0 {
			return httpx.Conflict("Penugasan sudah dibatalkan", "", nil)
		}
		desc := fmt.Sprintf("Penugasan %s karyawan %s dibatalkan (kolom: status, alasan)", id, owner.EmployeeNumber)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{owner.CompanyID}, activity.Update, desc); err != nil {
			return err
		}
		out, err = readAssignment(ctx, q, id)
		return err
	})
	return out, err
}

// ListAssignments returns the rows of the employee, newest start first (BR1, BR11). Without asOf it returns the
// full history, cancelled rows included. With asOf it returns only the live and closed rows whose period holds
// that date. The ids come from the stored row; a rename or move of a division changes no id (BR11).
func (s *Service) ListAssignments(ctx context.Context, employeeID string, asOf *time.Time) ([]contract.ResponseAssignment, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	if _, err := employeeInScope(ctx, q, scope, employeeID); err != nil {
		return nil, err
	}
	arg := store.SelectAssignmentsParams{EmployeeID: pgtype.Text{String: employeeID, Valid: true}}
	if asOf != nil {
		arg.AsOf = pgtype.Date{Time: *asOf, Valid: true}
	}
	rows, err := q.SelectAssignments(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list assignments: %w", err)
	}
	items := make([]contract.ResponseAssignment, 0, len(rows))
	for _, row := range rows {
		items = append(items, toAssignment(row))
	}
	return items, nil
}

// EffectiveAssignment returns the row that applies to the employee on the date: among the live and closed rows
// that hold the date, the one with the highest stored priority (BR4). It returns nil when no row holds the
// date. A nil asOf means today in the business zone.
func (s *Service) EffectiveAssignment(ctx context.Context, employeeID string, asOf *time.Time) (*contract.ResponseAssignment, error) {
	day := s.today()
	if asOf != nil {
		day = *asOf
	}
	rows, err := s.ListAssignments(ctx, employeeID, &day)
	if err != nil {
		return nil, err
	}
	var best *contract.ResponseAssignment
	for i := range rows {
		if best == nil || rows[i].Priority > best.Priority {
			best = &rows[i]
		}
	}
	return best, nil
}

// hashFields is the payload of the request hash: the body without the key, dates as text so the hash does not
// depend on the time of day or zone of a time value.
func (in AssignmentInput) hashFields() map[string]any {
	fields := map[string]any{
		"assignment_type_id":  in.AssignmentTypeID,
		"division_id":         in.DivisionID,
		"position_id":         in.PositionID,
		"location_id":         in.LocationID,
		"employee_type_id":    in.EmployeeTypeID,
		"work_arrangement_id": in.WorkArrangementID,
		"manager_id":          in.ManagerID,
		"start_date":          in.StartDate.Format(time.DateOnly),
		"end_date":            nil,
	}
	if in.EndDate != nil {
		fields["end_date"] = in.EndDate.Format(time.DateOnly)
	}
	return fields
}

// readAssignment reads one row with the names of its references.
func readAssignment(ctx context.Context, q *store.Queries, id string) (contract.ResponseAssignment, error) {
	rows, err := q.SelectAssignments(ctx, store.SelectAssignmentsParams{ID: pgtype.Text{String: id, Valid: true}})
	if err != nil {
		return contract.ResponseAssignment{}, fmt.Errorf("read assignment: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseAssignment{}, pgx.ErrNoRows
	}
	return toAssignment(rows[0]), nil
}

func toAssignment(r store.SelectAssignmentsRow) contract.ResponseAssignment {
	out := contract.ResponseAssignment{
		Id:              r.ID,
		EmployeeId:      r.EmployeeID,
		AssignmentType:  contract.OrganizationNamedRef{Id: r.AssignmentTypeID, Name: r.AssignmentTypeName},
		Priority:        int(r.Priority),
		StartDate:       openapi_types.Date{Time: r.StartsOn.Time},
		Division:        contract.OrganizationNamedRef{Id: r.DivisionID, Name: r.DivisionName},
		Position:        contract.OrganizationNamedRef{Id: r.PositionID, Name: r.PositionName},
		Location:        contract.OrganizationNamedRef{Id: r.LocationID, Name: r.LocationName},
		EmployeeType:    contract.OrganizationNamedRef{Id: r.EmployeeTypeID, Name: r.EmployeeTypeName},
		WorkArrangement: contract.OrganizationNamedRef{Id: r.WorkArrangementID, Name: r.WorkArrangementName},
		DecidedByName:   r.DecidedByName,
		CreatedAt:       jsontime.Time(r.CreatedAt.Time),
	}
	if r.EndsOn.Valid {
		out.EndDate = &openapi_types.Date{Time: r.EndsOn.Time}
	}
	if r.ManagerID.Valid {
		out.Manager = &contract.OrganizationManagerRef{Id: r.ManagerID.String, EmployeeNumber: r.ManagerNumber.String, FullName: r.ManagerName.String}
	}
	if r.CancelledAt.Valid {
		out.Cancelled = &contract.OrganizationCancelInfo{CancelledAt: jsontime.Time(r.CancelledAt.Time), Reason: r.CancelReason.String}
	}
	return out
}
