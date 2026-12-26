package seed

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/seed/store"
)

// This file is the seed of the first workflow versions of the five time off processes (plan T89, release order N5,
// docs/modules/settings/delta-time-off.md §4). It is not part of the default sync: `migrate seed-atasan` runs it once,
// after the API, the BFF, and the step editor are deployed. Before that, an old client could not read an ATASAN step.
//
// Step 1 is ATASAN for all five. Only `permohonan.time_off` and `overtime.order_rest_day` store the HR key as step 2.
// The HR step of the other three is a run-time fallback (plan T19), so a stored second step would make the approval of
// the Atasan wait for HR.

// ErrWorkflowVersionExists is returned when a process already holds a version, cancelled or not, that is not the
// first version of this seed. HR owns that version, so the command writes nothing.
var ErrWorkflowVersionExists = errors.New("seed-atasan: a workflow version already exists")

// atasanStep is one stored step of a seeded version. An empty Permission is an ATASAN step.
type atasanStep struct {
	Permission string
}

type atasanProcessSeed struct {
	Key            string
	TimeLimitHours int32
	Steps          []atasanStep
}

// atasanSeeds are the five processes in key order. The time limits are the first values that HR confirms before
// go-live (delta-time-off.md §4); the escalation key is the one of the calendar process.
var atasanSeeds = []atasanProcessSeed{
	{Key: "overtime.order", TimeLimitHours: 24, Steps: []atasanStep{{}}},
	{Key: "overtime.order_rest_day", TimeLimitHours: 24, Steps: []atasanStep{{}, {Permission: rbac.OvertimeHrStepApprove}}},
	{Key: "permohonan.attendance", TimeLimitHours: 72, Steps: []atasanStep{{}}},
	{Key: "permohonan.day_change", TimeLimitHours: 72, Steps: []atasanStep{{}}},
	{Key: "permohonan.time_off", TimeLimitHours: 72, Steps: []atasanStep{{}, {Permission: rbac.PermohonanHrStepApprove}}},
}

const (
	stepKindAtasan     = "ATASAN"
	stepKindPermission = "PERMISSION"
)

// stepRows are the rows that a seeded version holds, in the form of the query that reads them back.
func (p atasanProcessSeed) stepRows() []store.ListSeedWorkflowStepsRow {
	rows := make([]store.ListSeedWorkflowStepsRow, len(p.Steps))
	for i, s := range p.Steps {
		rows[i] = store.ListSeedWorkflowStepsRow{
			StepOrder: int32(i + 1), ApproverKind: stepKindAtasan, EscalationPermission: rbac.CompanyAccessAll,
			TimeLimitHours: p.TimeLimitHours,
		}
		if s.Permission != "" {
			rows[i].ApproverKind = stepKindPermission
			rows[i].ApproverPermission = pgtype.Text{String: s.Permission, Valid: true}
		}
	}
	return rows
}

// AtasanSeedResult counts the rows that one run wrote. A repeated run reports zero in every field.
type AtasanSeedResult struct {
	Versions, Steps int
}

// Changed reports whether the run wrote a row.
func (r AtasanSeedResult) Changed() bool { return r.Versions+r.Steps > 0 }

// String is the line that cmd/migrate prints.
func (r AtasanSeedResult) String() string {
	return fmt.Sprintf("seed-atasan: %d workflow versions, %d workflow steps", r.Versions, r.Steps)
}

// SeedAtasan writes the first workflow version of the five processes in one transaction. today is the business date in
// the zone of BUSINESS_TIME_ZONE: the effective date of the versions. It runs under the lock of the catalog sync.
//
// It fails, and writes nothing, when the catalog sync has not written a process or the process does not allow ATASAN,
// and with ErrWorkflowVersionExists when a process holds any version other than the one this seed wrote. A repeated run
// finds exactly its own version in each process and changes nothing.
func SeedAtasan(ctx context.Context, pool *pgxpool.Pool, today time.Time) (AtasanSeedResult, error) {
	var result AtasanSeedResult
	day := pgtype.Date{Time: time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if err := dbstore.New(tx).LockCatalogSync(ctx); err != nil {
			return fmt.Errorf("seed-atasan: lock: %w", err)
		}
		q := store.New(tx)
		for _, p := range atasanSeeds {
			allows, err := q.GetSeedWorkflowProcess(ctx, p.Key)
			if err != nil {
				return fmt.Errorf("seed-atasan: process %q (run the catalog sync first): %w", p.Key, err)
			}
			if !allows {
				return fmt.Errorf("seed-atasan: process %q does not allow ATASAN", p.Key)
			}
			seeded, err := holdsOnlyTheSeededVersion(ctx, q, p, day)
			if err != nil {
				return err
			}
			if seeded {
				continue
			}
			versionID, err := q.InsertSeedAtasanVersion(ctx, store.InsertSeedAtasanVersionParams{ProcessKey: p.Key, EffectiveFrom: day})
			if err != nil {
				return fmt.Errorf("seed-atasan: version of %q: %w", p.Key, err)
			}
			result.Versions++
			for _, s := range p.stepRows() {
				err := q.InsertSeedAtasanStep(ctx, store.InsertSeedAtasanStepParams{
					VersionID: versionID, StepOrder: s.StepOrder, ApproverKind: s.ApproverKind,
					ApproverPermission: s.ApproverPermission, EscalationPermission: s.EscalationPermission, TimeLimitHours: s.TimeLimitHours,
				})
				if err != nil {
					return fmt.Errorf("seed-atasan: step %d of %q: %w", s.StepOrder, p.Key, err)
				}
				result.Steps++
			}
		}
		return nil
	})
	if err != nil {
		return AtasanSeedResult{}, err
	}
	return result, nil
}

// holdsOnlyTheSeededVersion reports true when the process holds exactly one live version for all companies with the
// steps of this seed (an earlier run). It reports false when the process holds no version. It returns
// ErrWorkflowVersionExists for any other version, cancelled or not.
//
// The version must also be in force on the run date: it starts on or before today and has no end date. A seeded version
// always starts on the date of the first run, so a version that starts later or has ended is the work of HR, even when
// its steps are the same (towire-r1-s16-F1). The command then fails and the five processes stay untouched.
func holdsOnlyTheSeededVersion(ctx context.Context, q *store.Queries, p atasanProcessSeed, today pgtype.Date) (bool, error) {
	versions, err := q.ListSeedWorkflowVersions(ctx, p.Key)
	if err != nil {
		return false, fmt.Errorf("seed-atasan: list versions of %q: %w", p.Key, err)
	}
	if len(versions) == 0 {
		return false, nil
	}
	refused := fmt.Errorf("%w for process %q", ErrWorkflowVersionExists, p.Key)
	if len(versions) != 1 || versions[0].Cancelled || !versions[0].AllCompanies {
		return false, refused
	}
	if versions[0].EffectiveFrom.Time.After(today.Time) || versions[0].EffectiveTo.Valid {
		return false, refused
	}
	steps, err := q.ListSeedWorkflowSteps(ctx, versions[0].ID)
	if err != nil {
		return false, fmt.Errorf("seed-atasan: list steps of %q: %w", p.Key, err)
	}
	if !slices.Equal(steps, p.stepRows()) {
		return false, refused
	}
	return true, nil
}
