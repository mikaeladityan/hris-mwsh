package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// LeaveSettings reads the Settings values of the leave module (plan T65). It implements leave.Settings,
// leave.GrantSettings, leave.ExpirySettings, and leave.ImportSettings over the one process reader, so a committed Settings
// change reaches the next read. The code holds no value: a key with no version fails closed, except the numbers of a
// leave type, which BR12 defines as zero when no value exists.
type LeaveSettings struct {
	pool   *pgxpool.Pool
	reader *platformsettings.Reader
	source placement.Source
}

// NewLeaveSettings returns the reader. pool serves the reads that have no transaction of the caller.
func NewLeaveSettings(pool *pgxpool.Pool, reader *platformsettings.Reader) *LeaveSettings {
	return &LeaveSettings{pool: pool, reader: reader}
}

var (
	_ leave.Settings       = (*LeaveSettings)(nil)
	_ leave.GrantSettings  = (*LeaveSettings)(nil)
	_ leave.ExpirySettings = (*LeaveSettings)(nil)
	_ leave.ImportSettings = (*LeaveSettings)(nil)
)

// halfDaysPerDay converts the whole days of Settings into the half-day units of the ledger.
const halfDaysPerDay = 2

// intValue resolves an integer key for the subject on the date.
func (s *LeaveSettings) intValue(ctx context.Context, d store.DBTX, key platformsettings.Key, subject platformsettings.Subject, on time.Time) (int, error) {
	got, err := s.reader.Resolve(ctx, d, key, subject, on)
	if err != nil {
		return 0, err
	}
	return decodeInt(key, got.Value)
}

func decodeInt(key platformsettings.Key, raw json.RawMessage) (int, error) {
	var n int
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, fmt.Errorf("leave: %s is not an integer: %w", key, err)
	}
	return n, nil
}

// subjectOf is the Settings subject of an employee on the date: the employee and the effective assignment.
func (s *LeaveSettings) subjectOf(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (platformsettings.Subject, error) {
	return platformsettings.SubjectOf(ctx, d, s.source, employeeID, on)
}

// units converts whole days to half-day units and refuses a negative or overflowing value.
func units(days int, key platformsettings.Key) (int32, error) {
	if days < 0 || days > 1<<20 {
		return 0, fmt.Errorf("leave: %s is %d", key, days)
	}
	return int32(days * halfDaysPerDay), nil
}

// periodMonths narrows the months of a period to int32. The job validates the range again (a period of 0 or over 1200
// months is refused), so this check only keeps the conversion safe.
func periodMonths(n int) (int32, error) {
	if n < 0 || n > 1<<20 {
		return 0, fmt.Errorf("leave: leave.annual.period_months is %d", n)
	}
	return int32(n), nil
}

// CompExpiryDays implements leave.Settings.
func (s *LeaveSettings) CompExpiryDays(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (int, error) {
	subject, err := s.subjectOf(ctx, d, employeeID, on)
	if err != nil {
		return 0, err
	}
	return s.intValue(ctx, d, settings.KeyLeaveCompExpiryDays, subject, on)
}

// AnnualTerms implements leave.Settings.
func (s *LeaveSettings) AnnualTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (leave.AnnualTerms, error) {
	subject, err := s.subjectOf(ctx, d, employeeID, on)
	if err != nil {
		return leave.AnnualTerms{}, err
	}
	period, err := s.intValue(ctx, d, settings.KeyLeaveAnnualPeriodMonths, subject, on)
	if err != nil {
		return leave.AnnualTerms{}, err
	}
	expiry, err := s.intValue(ctx, d, settings.KeyLeaveAnnualExpiryMonths, subject, on)
	if err != nil {
		return leave.AnnualTerms{}, err
	}
	return leave.AnnualTerms{PeriodMonths: period, ExpiryMonths: expiry}, nil
}

// PeriodMonthsHistory implements leave.Settings: one read of the global versions of leave.annual.period_months (D09).
func (s *LeaveSettings) PeriodMonthsHistory(ctx context.Context, d store.DBTX, _ string, from, to time.Time) ([]leave.PeriodMonthsChange, error) {
	changes, err := s.reader.GlobalHistory(ctx, d, settings.KeyLeaveAnnualPeriodMonths, from, to)
	if err != nil {
		return nil, err
	}
	out := make([]leave.PeriodMonthsChange, 0, len(changes))
	for _, c := range changes {
		months, err := decodeInt(settings.KeyLeaveAnnualPeriodMonths, c.Value)
		if err != nil {
			return nil, err
		}
		out = append(out, leave.PeriodMonthsChange{From: c.From, Months: months})
	}
	return out, nil
}

// typeNumberKeys are the three keys of the numbers of a leave type, in the order of leave.TypeNumbers fields.
var typeNumberKeys = [...]platformsettings.Key{
	settings.KeyLeaveTypeMaxDaysPerRequest,
	settings.KeyPermohonanBackdateMaxWorkDays,
	settings.KeyPermohonanAttachmentFromDay,
}

// TypeNumbers implements leave.Settings. A key with no value is zero (BR12).
func (s *LeaveSettings) TypeNumbers(ctx context.Context, d store.DBTX, typeID string, asOf time.Time) (leave.TypeNumbers, error) {
	all, err := s.TypeNumbersFor(ctx, d, []string{typeID}, asOf)
	if err != nil {
		return leave.TypeNumbers{}, err
	}
	return all[typeID], nil
}

// TypeNumbersFor implements leave.Settings. It resolves every key of every type under one read of the Settings
// revision (D09): the list of types costs one revision read, not three per type.
func (s *LeaveSettings) TypeNumbersFor(ctx context.Context, d store.DBTX, typeIDs []string, asOf time.Time) (map[string]leave.TypeNumbers, error) {
	requests := make([]platformsettings.Request, 0, len(typeIDs)*len(typeNumberKeys))
	for _, id := range typeIDs {
		for _, key := range typeNumberKeys {
			requests = append(requests, platformsettings.Request{Key: key, Subject: platformsettings.Subject{LeaveTypeID: id}})
		}
	}
	got, err := s.reader.ResolveMany(ctx, d, requests, asOf)
	if err != nil {
		return nil, err
	}
	out := make(map[string]leave.TypeNumbers, len(typeIDs))
	for i, id := range typeIDs {
		var n leave.TypeNumbers
		for j, dst := range []*int{&n.MaxDaysPerRequest, &n.BackdateMaxWorkDays, &n.AttachmentFromDay} {
			r := got[i*len(typeNumberKeys)+j]
			if r.Value == nil {
				continue
			}
			v, err := decodeInt(typeNumberKeys[j], r.Value)
			if err != nil {
				return nil, err
			}
			*dst = v
		}
		out[id] = n
	}
	return out, nil
}

// GrantTerms implements leave.GrantSettings.
func (s *LeaveSettings) GrantTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (leave.GrantTerms, error) {
	subject, err := s.subjectOf(ctx, d, employeeID, on)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	days, err := s.intValue(ctx, d, settings.KeyLeaveAnnualDays, subject, on)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	u, err := units(days, settings.KeyLeaveAnnualDays)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	terms, err := s.AnnualTerms(ctx, d, employeeID, on)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	got, err := s.reader.Resolve(ctx, d, settings.KeyLeaveAnnualEligible, subject, on)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	var eligible bool
	if err := json.Unmarshal(got.Value, &eligible); err != nil {
		return leave.GrantTerms{}, fmt.Errorf("leave: %s is not a boolean: %w", settings.KeyLeaveAnnualEligible, err)
	}
	months, err := periodMonths(terms.PeriodMonths)
	if err != nil {
		return leave.GrantTerms{}, err
	}
	return leave.GrantTerms{Units: u, PeriodMonths: months, ExpiryMonths: terms.ExpiryMonths, Eligible: eligible}, nil
}

// ExpiryTerms implements leave.ExpirySettings.
func (s *LeaveSettings) ExpiryTerms(ctx context.Context, d store.DBTX, employeeID string, on time.Time) (leave.ExpiryTerms, error) {
	subject, err := s.subjectOf(ctx, d, employeeID, on)
	if err != nil {
		return leave.ExpiryTerms{}, err
	}
	carry, err := s.intValue(ctx, d, settings.KeyLeaveAnnualCarryOverMaxDays, subject, on)
	if err != nil {
		return leave.ExpiryTerms{}, err
	}
	u, err := units(carry, settings.KeyLeaveAnnualCarryOverMaxDays)
	if err != nil {
		return leave.ExpiryTerms{}, err
	}
	terms, err := s.AnnualTerms(ctx, d, employeeID, on)
	if err != nil {
		return leave.ExpiryTerms{}, err
	}
	months, err := periodMonths(terms.PeriodMonths)
	if err != nil {
		return leave.ExpiryTerms{}, err
	}
	return leave.ExpiryTerms{CarryOverUnits: u, PeriodMonths: months, ExpiryMonths: terms.ExpiryMonths}, nil
}

// AdjustImportMaxRows implements leave.ImportSettings. The global level is the only one of the key.
func (s *LeaveSettings) AdjustImportMaxRows(ctx context.Context) (int, error) {
	return s.intValue(ctx, s.pool, settings.KeyLeaveAdjustImportMaxRows, platformsettings.Subject{}, time.Now())
}

// leaveBindings are the objects that leave gives to the router and to the other time off modules.
type leaveBindings struct {
	Services leave.Services
	Ledger   *leave.Ledger
	Types    *leave.Types
}

// newLeaveBindings builds the leave services and ports from the process dependencies. One Ledger serves the balance
// service, the import runner, and the ports of permohonan and overtime (Ledger and CompCreditor are one object).
func newLeaveBindings(p ProcessDeps, reader *platformsettings.Reader, loc *time.Location) leaveBindings {
	cfg := NewLeaveSettings(p.Pool, reader)
	ledger := leave.NewLedger(cfg, time.Now, loc)
	return leaveBindings{
		Services: leave.Services{
			Balances:     leave.NewBalances(p.Pool, ledger, p.Logger, time.Now, loc),
			Types:        leave.NewTypeAdmin(p.Pool, cfg, p.Logger, time.Now, loc),
			Importer:     leave.NewAdjustImporter(p.Pool, cfg, time.Now, loc),
			ImportRunner: leave.NewAdjustImportRunner(p.Pool, ledger, p.Jobs, p.Logger, time.Now),
		},
		Ledger: ledger,
		Types:  leave.NewTypes(cfg),
	}
}

// RegisterLeaveJobs registers the workers of leave (leave_annual_grant, leave_lot_expiry, the adjustment import) and
// returns the two periodic jobs. cmd/worker calls it (plan T65). The import runner has no insert client here: only the
// API process inserts the job.
func RegisterLeaveJobs(workers *river.Workers, pool *pgxpool.Pool, logger *slog.Logger, reader *platformsettings.Reader, loc *time.Location) ([]*river.PeriodicJob, error) {
	cfg := NewLeaveSettings(pool, reader)
	ledger := leave.NewLedger(cfg, time.Now, loc)
	grant := leave.NewGrantJob(pool, cfg, time.Now, loc, logger)
	expiry := leave.NewExpiryJob(pool, cfg, time.Now, loc, logger)
	if err := river.AddWorkerSafely(workers, leave.NewGrantWorker(grant)); err != nil {
		return nil, err
	}
	if err := river.AddWorkerSafely(workers, leave.NewExpiryWorker(expiry)); err != nil {
		return nil, err
	}
	if err := river.AddWorkerSafely(workers, leave.NewAdjustImportWorker(leave.NewAdjustImportRunner(pool, ledger, nil, logger, time.Now))); err != nil {
		return nil, err
	}
	grantPeriodic, err := leave.NewGrantPeriodicJob(grant)
	if err != nil {
		return nil, err
	}
	expiryPeriodic, err := leave.NewExpiryPeriodicJob(expiry)
	if err != nil {
		return nil, err
	}
	return []*river.PeriodicJob{grantPeriodic, expiryPeriodic}, nil
}
