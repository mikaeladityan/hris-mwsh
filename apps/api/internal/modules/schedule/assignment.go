package schedule

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
)

const (
	codeAssignmentOverlap = "ASSIGNMENT_OVERLAP"
	pgExclusionViolation  = "23P01"
	resultTypeAssignment  = "assignment"
)

func notFoundAssignment() *httpx.AppError {
	return httpx.NotFound("Penetapan pola tidak ditemukan", "")
}

// targetColumns maps a target level and id to the sqlc params of one target column (BR3: exactly one is set) and to
// the key of the exclusion constraint. A COMPANY target has no id and uses the company id as its key.
func targetColumns(level contract.ScheduleTargetLevel, targetID *string, companyID string) (store.InsertAssignmentParams, string, error) {
	p := store.InsertAssignmentParams{TargetLevel: store.ScheduleTargetLevel(level)}
	if level == contract.ScheduleTargetLevelCOMPANY {
		if targetID != nil {
			return p, "", invalid("target_id", "Target perusahaan tidak memakai id")
		}
		return p, companyID, nil
	}
	if targetID == nil || *targetID == "" {
		return p, "", invalid("target_id", "Target harus diisi")
	}
	id := pgtype.Text{String: *targetID, Valid: true}
	switch level {
	case contract.ScheduleTargetLevelLOCATION:
		p.LocationID = id
	case contract.ScheduleTargetLevelDIVISION:
		p.DivisionID = id
	case contract.ScheduleTargetLevelPOSITION:
		p.PositionID = id
	case contract.ScheduleTargetLevelEMPLOYEETYPE:
		p.EmployeeTypeID = id
	case contract.ScheduleTargetLevelEMPLOYEE:
		p.EmployeeID = id
	default:
		return p, "", invalid("target_level", "Tingkat target tidak dikenal")
	}
	return p, *targetID, nil
}

// CreateAssignment assigns a pattern to one target from a date that has not begun. It closes the live open-ended row
// of the same target at that date (BR3, AC4). Any other overlap answers 409 ASSIGNMENT_OVERLAP (AC5). It answers the
// id of the new row; a retry with the same key and body answers the same id.
func (s *Service) CreateAssignment(ctx context.Context, in contract.RequestScheduleAssignmentCreate) (string, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return "", err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return "", err
	}
	pattern, err := s.patternOf(ctx, store.New(s.pool), in.PatternId, scope.Allows)
	if err != nil {
		return "", err
	}
	params, targetKey, err := targetColumns(in.TargetLevel, in.TargetId, pattern.CompanyID)
	if err != nil {
		return "", err
	}
	from := dayOf(in.ValidFrom.Time)
	params.CompanyID, params.PatternID, params.ValidFrom = pattern.CompanyID, in.PatternId, pgDate(from)
	var until *time.Time
	if in.ValidUntil != nil {
		u := dayOf(in.ValidUntil.Time)
		if !untilAfterFrom(from, &u) {
			return "", invalid("valid_until", "Tanggal akhir harus setelah tanggal mulai")
		}
		until = &u
		params.ValidUntil = pgDate(u)
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "assignment.create", struct {
		Pattern, Level, Target, From, Until string
	}{in.PatternId, string(in.TargetLevel), targetKey, from.Format(time.DateOnly), untilText(until)})
	if err != nil {
		return "", err
	}

	var id string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if id, err = req.begin(ctx, q, resultTypeAssignment); err != nil || id != "" {
			return err
		}
		if err := s.requireUnbegun(ctx, q, pattern.CompanyID, from); err != nil {
			return err
		}
		ok, err := q.TargetInCompany(ctx, store.TargetInCompanyParams{
			TargetLevel: string(in.TargetLevel), TargetID: targetKey, CompanyID: pattern.CompanyID,
		})
		if err != nil {
			return fmt.Errorf("check target: %w", err)
		}
		if !ok {
			return invalid("target_id", "Target tidak ada di perusahaan pola")
		}
		if err := q.CloseOpenAssignment(ctx, store.CloseOpenAssignmentParams{
			CompanyID: pattern.CompanyID, TargetKey: targetKey, ValidUntil: pgDate(from),
		}); err != nil {
			return fmt.Errorf("close previous assignment: %w", err)
		}
		id, err = q.InsertAssignment(ctx, params)
		switch code := db.ErrorCode(err); {
		case code == pgExclusionViolation:
			return httpx.Conflict("Target sudah punya penetapan pola pada tanggal tersebut", codeAssignmentOverlap, nil)
		case code == pgForeignKeyViolation:
			return invalid("target_id", "Target tidak ditemukan")
		case err != nil:
			return fmt.Errorf("insert assignment: %w", err)
		}
		if err := req.finish(ctx, q, resultTypeAssignment, id); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Create,
			fmt.Sprintf(`Penetapan pola "%s": %s mulai %s`, pattern.Name, in.TargetLevel, from.Format(time.DateOnly)))
	})
	return id, err
}

func untilText(t *time.Time) string {
	if t == nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

// EndAssignment sets the first day that the assignment no longer applies. The date has not begun, lies after the
// start of the row, and shortens the period (BR3, AC56). A begun row can end; its past stays.
func (s *Service) EndAssignment(ctx context.Context, id string, in contract.RequestScheduleAssignmentEnd) error {
	until := dayOf(in.ValidUntil.Time)
	return s.changeAssignment(ctx, id, func(ctx context.Context, q *store.Queries, row store.LockAssignmentRow, today time.Time) (string, error) {
		if !until.After(today) {
			return "", unprocessable("Tanggal akhir harus setelah hari ini", codeStartBegun, []issue{{Field: "valid_until", Message: "Tanggal akhir sudah berjalan"}})
		}
		if !until.After(row.ValidFrom.Time) || row.ValidUntil.Valid && !until.Before(row.ValidUntil.Time) {
			return "", invalid("valid_until", "Tanggal akhir harus setelah tanggal mulai dan sebelum akhir saat ini")
		}
		if err := q.EndAssignment(ctx, store.EndAssignmentParams{ID: id, ValidUntil: pgDate(until)}); err != nil {
			return "", fmt.Errorf("end assignment: %w", err)
		}
		return "berakhir " + until.Format(time.DateOnly), nil
	})
}

// CancelAssignment cancels a row that has not begun, with a reason (BR3, AC56).
func (s *Service) CancelAssignment(ctx context.Context, id, reason string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	reason = strings.TrimSpace(reason)
	if reason == "" || len(reason) > maxCancelReasonLength {
		return invalid("reason", "Alasan pembatalan harus 1 sampai 500 karakter")
	}
	return s.changeAssignment(ctx, id, func(ctx context.Context, q *store.Queries, row store.LockAssignmentRow, today time.Time) (string, error) {
		if !row.ValidFrom.Time.After(today) {
			return "", unprocessable("Penetapan sudah berjalan dan tidak dapat dibatalkan", codeStartBegun, nil)
		}
		if err := q.CancelAssignment(ctx, store.CancelAssignmentParams{ID: id, Reason: reason, AccountID: user.ID}); err != nil {
			return "", fmt.Errorf("cancel assignment: %w", err)
		}
		return "dibatalkan", nil
	})
}

// changeAssignment runs one change of a live row: lock the row, check the scope (404 outside), refuse a cancelled
// row, then call change and write one activity line.
func (s *Service) changeAssignment(ctx context.Context, id string,
	change func(context.Context, *store.Queries, store.LockAssignmentRow, time.Time) (string, error)) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.LockAssignment(ctx, id)
		if isNoRows(err) || (err == nil && !scope.Allows(row.CompanyID)) {
			return notFoundAssignment()
		}
		if err != nil {
			return fmt.Errorf("lock assignment: %w", err)
		}
		if row.CancelledAt.Valid {
			return invalid("id", "Penetapan sudah dibatalkan")
		}
		today, err := s.latestToday(ctx, q, row.CompanyID)
		if err != nil {
			return err
		}
		what, err := change(ctx, q, row, today)
		if err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Penetapan pola mulai %s %s", row.ValidFrom.Time.Format(time.DateOnly), what))
	})
}
