package schedule

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

const (
	codeRosterExists     = "ROSTER_EXISTS"
	codeInvalidState     = "INVALID_STATE"
	resultTypeRoster     = "roster"
	statusDraft          = "DRAFT"
	isoWeekdaySunday     = 7
	hoursPerDay          = 24
	rosterNotFoundMsg    = "Roster tidak ditemukan"
	locationNotFoundMsg  = "Lokasi tidak ditemukan"
	defaultRosterPeriod  = 0
	rosterPeriodMaxLimit = 31
)

func notFoundRoster() *httpx.AppError { return httpx.NotFound(rosterNotFoundMsg, "") }

// authorizeLocation applies the access rules of BR21 and BR24 to one location. The company access list always
// applies (404 outside). A holder of schedule:manage or schedule:roster:lock stops there. A holder of only
// schedule:roster:manage writes the location of its own effective placement; an actor without an employee or a
// placement gets 404.
func (s *Service) authorizeLocation(ctx context.Context, q *store.Queries, user auth.User, scope rbac.Scope, companyID, locationID string) error {
	if !scope.Allows(companyID) {
		return notFoundRoster()
	}
	if rbac.HasPerm(user, rbac.ScheduleManage) || rbac.HasPerm(user, rbac.ScheduleRosterLock) || rbac.HasPerm(user, rbac.ScheduleRosterApprove) {
		return nil
	}
	own, err := q.ActorPlacementLocation(ctx, store.ActorPlacementLocationParams{
		AccountID: user.ID, OnDate: pgDate(dayOf(s.now().In(s.zone))),
	})
	if isNoRows(err) || (err == nil && own != locationID) {
		return notFoundRoster()
	}
	if err != nil {
		return fmt.Errorf("read placement of the actor: %w", err)
	}
	return nil
}

// locationDenied names the location in the 404 of authorizeLocation (S05). An operational error keeps its kind, so a
// database failure does not look like a missing location.
func locationDenied(err error) error {
	var appErr *httpx.AppError
	if errors.As(err, &appErr) && appErr.Status == http.StatusNotFound {
		return httpx.NotFound(locationNotFoundMsg, "")
	}
	return err
}

// rosterPeriod resolves the period length and the start weekday from Settings at the location, on the period start
// (BR11, AC31). A roster keeps the length that it was created with, because the end date is stored.
func (s *Service) rosterPeriod(ctx context.Context, d store.DBTX, companyID, locationID string, start time.Time) (days int, err error) {
	read := func(key platformsettings.Key) (int, error) {
		n, err := s.settingInt(ctx, d, key, companyID, locationID, start)
		if errors.Is(err, platformsettings.ErrNoValue) {
			// No Settings version covers the period start (Settings BR7): the date is the input at fault.
			return 0, invalid("period_start", "Tanggal mulai periode belum tercakup pengaturan roster yang berlaku")
		}
		return n, err
	}
	weekday, err := read(plannedwork.KeyRosterStartWeekday)
	if err != nil {
		return defaultRosterPeriod, err
	}
	if isoWeekday(start) != weekday {
		return defaultRosterPeriod, invalid("period_start", "Hari pertama periode harus sesuai hari mulai roster di pengaturan")
	}
	days, err = read(plannedwork.KeyRosterPeriodDays)
	if err != nil {
		return defaultRosterPeriod, err
	}
	if days < 1 || days > rosterPeriodMaxLimit {
		return defaultRosterPeriod, fmt.Errorf("roster period days %d out of range", days)
	}
	return days, nil
}

// settingInt resolves an integer Settings parameter at the company and location on a date.
func (s *Service) settingInt(ctx context.Context, d store.DBTX, key platformsettings.Key, companyID, locationID string, on time.Time) (int, error) {
	res, err := s.settings.Resolve(ctx, d, key, platformsettings.Subject{CompanyID: companyID, LocationID: locationID}, on)
	if err != nil {
		return 0, fmt.Errorf("resolve %s: %w", key, err)
	}
	var n int
	if err := json.Unmarshal(res.Value, &n); err != nil {
		return 0, fmt.Errorf("decode %s: %w", key, err)
	}
	return n, nil
}

// isoWeekday is Monday 1 to Sunday 7.
func isoWeekday(t time.Time) int {
	if w := int(t.Weekday()); w != 0 {
		return w
	}
	return isoWeekdaySunday
}

// CreateRoster adds revision 1 of a location and a period start as a DRAFT (BR11). It binds the roster to the SHIFT
// version of the most specific live SHIFT assignment (LOCATION, else COMPANY) on the period start; the roster keeps
// that version when the live version changes inside the period. A chain that exists answers 409 ROSTER_EXISTS.
// With copy_previous it copies the previous period under the company lock and the chain lock. It answers the id.
func (s *Service) CreateRoster(ctx context.Context, in contract.RequestScheduleRosterCreate) (string, error) {
	var report CopyReport
	return s.createRoster(ctx, in, &report)
}

// CreateRosterReport is CreateRoster with the report of the copy (AC57): the answer of POST /rosters lists the skipped
// cells. A replay of a stored request answers an empty report, because it copies nothing.
func (s *Service) CreateRosterReport(ctx context.Context, in contract.RequestScheduleRosterCreate) (string, CopyReport, error) {
	var report CopyReport
	id, err := s.createRoster(ctx, in, &report)
	return id, report, err
}

func (s *Service) createRoster(ctx context.Context, in contract.RequestScheduleRosterCreate, report *CopyReport) (string, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return "", err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return "", err
	}
	q := store.New(s.pool)
	loc, err := q.GetLocation(ctx, in.LocationId)
	if isNoRows(err) {
		return "", httpx.NotFound(locationNotFoundMsg, "")
	}
	if err != nil {
		return "", fmt.Errorf("read location: %w", err)
	}
	if err := s.authorizeLocation(ctx, q, user, scope, loc.CompanyID, loc.ID); err != nil {
		return "", locationDenied(err)
	}
	start := dayOf(in.PeriodStart.Time)
	copyPrevious := in.CopyPrevious != nil && *in.CopyPrevious
	req, err := newRequest(user.ID, in.IdempotencyKey, "roster.create", struct {
		Location, Start string
		Copy            bool
	}{loc.ID, start.Format(time.DateOnly), copyPrevious})
	if err != nil {
		return "", err
	}

	var id string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if id, err = req.begin(ctx, q, resultTypeRoster); err != nil || id != "" {
			return err
		}
		days, err := s.rosterPeriod(ctx, tx, loc.CompanyID, loc.ID, start)
		if err != nil {
			return err
		}
		if copyPrevious {
			// Lock step 2: the company lock, before the entries of the previous period are read.
			if err := q.TakeCompanyEntriesLock(ctx, loc.CompanyID); err != nil {
				return fmt.Errorf("take company lock: %w", err)
			}
		}
		// Lock step 3: the chain lock.
		if err := q.TakeChainLock(ctx, store.TakeChainLockParams{LocationID: loc.ID, PeriodStart: pgDate(start)}); err != nil {
			return fmt.Errorf("take chain lock: %w", err)
		}
		n, err := q.RosterChainCount(ctx, store.RosterChainCountParams{LocationID: loc.ID, PeriodStart: pgDate(start)})
		if err != nil {
			return fmt.Errorf("count chain: %w", err)
		}
		if n > 0 {
			return httpx.Conflict("Roster lokasi dan periode ini sudah ada", codeRosterExists, nil)
		}
		versionID, err := q.ShiftVersionForLocation(ctx, store.ShiftVersionForLocationParams{
			OnDate: pgDate(start), CompanyID: loc.CompanyID, LocationID: loc.ID,
		})
		if isNoRows(err) {
			// BR50: a location with no SHIFT assignment gets a roster with no shift list. A shift entry answers
			// NO_SHIFT_LIST; a work-mode entry and a day off still work.
			versionID, err = "", nil
		}
		if err != nil {
			return fmt.Errorf("find shift version: %w", err)
		}
		end := start.AddDate(0, 0, days-1)
		id, err = q.InsertRoster(ctx, store.InsertRosterParams{
			LocationID: loc.ID, PeriodStart: pgDate(start), PeriodEnd: pgDate(end), PatternVersionID: versionID, AccountID: user.ID,
		})
		if db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Roster lokasi dan periode ini sudah ada", codeRosterExists, nil)
		}
		if err != nil {
			return fmt.Errorf("insert roster: %w", err)
		}
		if copyPrevious {
			var source *time.Time
			if in.SourcePeriodStart != nil {
				day := dayOf(in.SourcePeriodStart.Time)
				source = &day
			}
			copied, err := copyPreviousInto(ctx, q, id, loc.ID, start, end, versionID, source, nil)
			if err != nil {
				return err
			}
			*report = copied
		}
		if err := req.finish(ctx, q, resultTypeRoster, id); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Create,
			fmt.Sprintf("Roster %s periode %s dibuat", loc.Code, start.Format(time.DateOnly)))
	})
	return id, err
}
