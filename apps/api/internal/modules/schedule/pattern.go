package schedule

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	openapi_types "github.com/oapi-codegen/runtime/types"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/schedule/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function with two or more writes
// runs in one transaction (D03); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// now is the clock; a test fixes it.
	now func() time.Time
	// zone is the zone of "today" for a company with no active location.
	zone *time.Location
	// settings resolves the roster period parameters (BR11). Each Service owns a reader; the reader checks the
	// Settings revision on every read, so the cache is never stale.
	settings *platformsettings.Reader
	// attendance answers which cells have attendance (BR34). The default answers none.
	attendance plannedwork.AttendancePort
	// planned reads the pattern day and the arrangement of an employee for the work-mode findings (BR51).
	planned *plannedwork.Reader
	// calendar answers the calendar entries of a date for EMPTY_WORK_MODE (BR51). The default answers none (plan N6).
	calendar plannedwork.Calendar
	// timeOff answers the approved time off of the board cells and of the entries (delta-time-off §3). Display and
	// WARN only. The default is not wired and answers none.
	timeOff timeoffports.TimeOffReader
	// jobs inserts the assignment import job in the execute transaction (BR43). Nil in a service that never executes.
	jobs *river.Client[pgx.Tx]
	// importChunkRows is the number of rows of one chunk transaction of the import job.
	importChunkRows int
}

// WithCalendar replaces the default calendar port. internal/app wires the real reader when the calendar module exists.
func (s *Service) WithCalendar(c plannedwork.Calendar) *Service {
	s.calendar = c
	return s
}

// defaultBusinessZone is the zone of platform/config when the variable is not set.
const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service on the pool. now is the clock (nil means time.Now). zoneName is the IANA zone of
// "today" for a company that has no active location (empty means Asia/Jakarta).
func NewService(pool *pgxpool.Pool, log *slog.Logger, now func() time.Time, zoneName string) *Service {
	if now == nil {
		now = time.Now
	}
	if zoneName == "" {
		zoneName = defaultBusinessZone
	}
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	sr := platformsettings.NewReader()
	return &Service{pool: pool, log: log, activity: activity.New(pool, log), now: now, zone: zone,
		settings: sr, attendance: plannedwork.NoAttendance{}, planned: plannedwork.NewReader(plannedwork.WithSettings(sr)),
		calendar: plannedwork.NoCalendar{}, timeOff: timeoffports.UnwiredTimeOffReader{}}
}

func (s *Service) scopeOf(ctx context.Context, user auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, s.pool, user)
}

// latestToday returns the latest local date among the active locations of the company: a date has begun when that
// date has been reached at any active location (BR2). A company with no active location uses the default zone.
func (s *Service) latestToday(ctx context.Context, q *store.Queries, companyID string) (time.Time, error) {
	zones, err := q.ListActiveLocationZones(ctx, companyID)
	if err != nil {
		return time.Time{}, fmt.Errorf("list location zones: %w", err)
	}
	latest := dayOf(s.now().In(s.zone))
	if len(zones) > 0 {
		latest = time.Time{}
	}
	for _, name := range zones {
		loc, err := time.LoadLocation(name)
		if err != nil {
			return time.Time{}, fmt.Errorf("location zone %q: %w", name, err)
		}
		if day := dayOf(s.now().In(loc)); day.After(latest) {
			latest = day
		}
	}
	return latest, nil
}

// request is one write that carries an idempotency key (S11, BR32). The key is lower case everywhere (L469). The
// hash covers the operation and the body without the key.
type request struct {
	accountID string
	key       string
	hash      []byte
}

func newRequest(accountID, key, operation string, payload any) (request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return request{}, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte(operation+"\x00"), raw...))
	return request{accountID: accountID, key: strings.ToLower(key), hash: sum[:]}, nil
}

// begin takes the request lock, the first statement of the transaction (lock step 1), and reads an earlier run. It
// answers the id of the stored result when the same key and body ran before, 409 when the body differs.
func (r request) begin(ctx context.Context, q *store.Queries, resultType string) (replayID string, err error) {
	if err := q.TakeIdempotencyLock(ctx, r.accountID+":"+r.key); err != nil {
		return "", fmt.Errorf("take request lock: %w", err)
	}
	row, err := q.GetRequest(ctx, store.GetRequestParams{ActorAccountID: r.accountID, IdempotencyKey: r.key})
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) || row.ResultType != resultType {
		return "", httpx.Conflict("Kunci idempotensi sudah dipakai untuk permintaan lain", codeIdempotencyKeyReused, nil)
	}
	return row.ResultID, nil
}

func (r request) finish(ctx context.Context, q *store.Queries, resultType, resultID string) error {
	return q.InsertRequest(ctx, store.InsertRequestParams{
		ActorAccountID: r.accountID, IdempotencyKey: r.key, RequestHash: r.hash, ResultType: resultType, ResultID: resultID,
	})
}

// CreatePattern adds a pattern and its first version in one transaction (BR1, BR2). It answers the id of the pattern.
// The first version starts on a date that has not begun. A retry with the same key and body answers the same id.
func (s *Service) CreatePattern(ctx context.Context, in contract.RequestSchedulePatternCreate) (string, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return "", err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return "", err
	}
	if !scope.Allows(in.CompanyId) {
		return "", httpx.NotFound("Perusahaan tidak ditemukan", "")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxPatternNameLength {
		return "", invalid("name", "Nama pola harus 1 sampai 100 karakter")
	}
	b := bodyOf(in.Days, in.Shifts, in.SubstituteStart, in.SubstituteEnd, in.CycleWeeks, in.CycleAnchor)
	if err := validateBody(in.PatternType, b); err != nil {
		return "", err
	}
	sub, err := substitutePair(b)
	if err != nil {
		return "", err
	}
	payload := struct {
		Company, Name, Type, From string
		Body                      body
	}{in.CompanyId, name, string(in.PatternType), in.ValidFrom.Format(time.DateOnly), b}
	req, err := newRequest(user.ID, in.IdempotencyKey, "pattern.create", payload)
	if err != nil {
		return "", err
	}

	var patternID string
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if patternID, err = req.begin(ctx, q, resultTypePattern); err != nil || patternID != "" {
			return err
		}
		if err := s.requireUnbegun(ctx, q, in.CompanyId, dayOf(in.ValidFrom.Time)); err != nil {
			return err
		}
		patternID, err = q.InsertPattern(ctx, store.InsertPatternParams{
			CompanyID: in.CompanyId, Name: name, PatternType: store.SchedulePatternType(in.PatternType),
		})
		switch code := db.ErrorCode(err); {
		case code == pgUniqueViolation:
			return httpx.Conflict("Nama pola sudah dipakai di perusahaan ini", codePatternNameTaken, nil)
		case code == pgForeignKeyViolation:
			return httpx.NotFound("Perusahaan tidak ditemukan", "")
		case err != nil:
			return fmt.Errorf("insert pattern: %w", err)
		}
		versionID, err := q.InsertVersion(ctx, store.InsertVersionParams{
			PatternID: patternID, PatternType: store.SchedulePatternType(in.PatternType),
			ValidFrom: pgDate(dayOf(in.ValidFrom.Time)), SubstituteStart: sub.start, SubstituteEnd: sub.end,
			CycleWeeks: int16(b.CycleWeeks), CycleAnchor: pgAnchor(b.CycleAnchor), //nolint:gosec // cycle weeks is 1 to 4 (spec and validation)
		})
		if err != nil {
			return fmt.Errorf("insert first version: %w", err)
		}
		if err := writeBody(ctx, q, versionID, in.PatternType, b); err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultTypePattern, patternID); err != nil {
			return fmt.Errorf("store request: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Create, `Pola kerja "`+name+`" dibuat`)
	})
	return patternID, err
}

// requireUnbegun refuses a start date that has begun at any active location of the company (BR2, BR3): 422 START_BEGUN.
func (s *Service) requireUnbegun(ctx context.Context, q *store.Queries, companyID string, from time.Time) error {
	today, err := s.latestToday(ctx, q, companyID)
	if err != nil {
		return err
	}
	if hasBegun(from, today) {
		return unprocessable("Tanggal mulai harus setelah hari ini", codeStartBegun, []issue{{Field: "valid_from", Message: "Tanggal mulai sudah berjalan"}})
	}
	return nil
}

// UpdatePattern changes the name and the active flag (BR1). The type and the company never change.
func (s *Service) UpdatePattern(ctx context.Context, id string, in contract.RequestSchedulePatternUpdate) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	var name *string
	if in.Name != nil {
		trimmed := strings.TrimSpace(*in.Name)
		if trimmed == "" || len(trimmed) > maxPatternNameLength {
			return invalid("name", "Nama pola harus 1 sampai 100 karakter")
		}
		name = &trimmed
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.GetPattern(ctx, id)
		if isNoRows(err) || (err == nil && !scope.Allows(row.CompanyID)) {
			return notFoundPattern()
		}
		if err != nil {
			return fmt.Errorf("read pattern: %w", err)
		}
		args := store.UpdatePatternParams{ID: id}
		if name != nil {
			args.Name.String, args.Name.Valid = *name, true
		}
		if in.Active != nil {
			args.Active.Bool, args.Active.Valid = *in.Active, true
		}
		if _, err := q.UpdatePattern(ctx, args); db.ErrorCode(err) == pgUniqueViolation {
			return httpx.Conflict("Nama pola sudah dipakai di perusahaan ini", codePatternNameTaken, nil)
		} else if err != nil {
			return fmt.Errorf("update pattern: %w", err)
		}
		return s.activity.LogTx(ctx, tx, activity.Update, `Pola kerja "`+row.Name+`" diubah`)
	})
}

// GetPattern returns a pattern with every version, newest first, with its days or shifts (BR1). A pattern outside the
// company access list answers 404 (BR21).
func (s *Service) GetPattern(ctx context.Context, id string) (contract.ResponseSchedulePattern, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSchedulePattern{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSchedulePattern{}, err
	}
	q := store.New(s.pool)
	row, err := q.GetPattern(ctx, id)
	if isNoRows(err) || (err == nil && !scope.Allows(row.CompanyID)) {
		return contract.ResponseSchedulePattern{}, notFoundPattern()
	}
	if err != nil {
		return contract.ResponseSchedulePattern{}, fmt.Errorf("read pattern: %w", err)
	}
	today, err := s.latestToday(ctx, q, row.CompanyID)
	if err != nil {
		return contract.ResponseSchedulePattern{}, err
	}
	versions, err := q.ListVersions(ctx, id)
	if err != nil {
		return contract.ResponseSchedulePattern{}, fmt.Errorf("list versions: %w", err)
	}
	out := contract.ResponseSchedulePattern{
		Id: row.ID, Name: row.Name, PatternType: contract.SchedulePatternType(row.PatternType), Active: row.Active,
		Company:   contract.ScheduleNamedRef{Id: row.CompanyID, Name: row.CompanyName},
		CreatedAt: jsontime.Time(row.CreatedAt.Time), UpdatedAt: jsontime.Time(row.UpdatedAt.Time),
		Versions: []contract.ScheduleVersion{},
	}
	for _, v := range versions {
		item, err := s.versionView(ctx, q, v, today)
		if err != nil {
			return contract.ResponseSchedulePattern{}, err
		}
		out.Versions = append(out.Versions, item)
	}
	return out, nil
}

func (s *Service) versionView(ctx context.Context, q *store.Queries, v store.ListVersionsRow, today time.Time) (contract.ScheduleVersion, error) {
	days, err := q.ListDays(ctx, v.ID)
	if err != nil {
		return contract.ScheduleVersion{}, fmt.Errorf("list days: %w", err)
	}
	shifts, err := q.ListShifts(ctx, v.ID)
	if err != nil {
		return contract.ScheduleVersion{}, fmt.Errorf("list shifts: %w", err)
	}
	begun := !v.ValidFrom.Time.After(today)
	out := contract.ScheduleVersion{
		Id: v.ID, VersionNo: int(v.VersionNo), RowVersion: int(v.RowVersion),
		ValidFrom: openapi_types.Date{Time: v.ValidFrom.Time},
		Days:      []contract.ScheduleDay{}, Shifts: []contract.ScheduleShift{},
		SubstituteStart: emptyToNil(v.SubstituteStart), SubstituteEnd: emptyToNil(v.SubstituteEnd),
		CycleWeeks: ptr(int(v.CycleWeeks)),
	}
	if v.CycleAnchor.Valid {
		out.CycleAnchor = &openapi_types.Date{Time: v.CycleAnchor.Time}
	}
	if v.ValidTo.Valid {
		out.ValidUntil = &openapi_types.Date{Time: v.ValidTo.Time}
	}
	switch {
	case v.CancelledAt.Valid:
		out.Status = contract.ScheduleValidityStatusCANCELLED
		out.CancelledAt = ptr(jsontime.Time(v.CancelledAt.Time))
		if v.CancelReason.Valid {
			out.CancelReason = &v.CancelReason.String
		}
	case !begun:
		out.Status = contract.ScheduleValidityStatusUPCOMING
	case v.ValidTo.Valid && !v.ValidTo.Time.After(today):
		out.Status = contract.ScheduleValidityStatusENDED
	default:
		out.Status = contract.ScheduleValidityStatusACTIVE
	}
	for _, d := range days {
		out.Days = append(out.Days, contract.ScheduleDay{
			Weekday: int(d.Weekday), WeekNo: ptr(int(d.WeekNo)), PeriodNo: ptr(int(d.PeriodNo)),
			IsDayOff: d.IsDayOff, BreakMinutes: int(d.BreakMinutes), BreakPaid: d.BreakPaid,
			StartTime: emptyToNil(d.StartTime), EndTime: emptyToNil(d.EndTime),
			EarliestStart: emptyToNil(d.EarliestStart), LatestStart: emptyToNil(d.LatestStart),
			CoreStart: emptyToNil(d.CoreStart), CoreEnd: emptyToNil(d.CoreEnd),
			MinWorkMinutes: intPtr(d.MinWorkMinutes.Int32, d.MinWorkMinutes.Valid),
		})
	}
	for _, sh := range shifts {
		out.Shifts = append(out.Shifts, contract.ScheduleShift{
			Id: sh.ID, Code: sh.Code, Name: sh.Name, StartTime: sh.StartTime, EndTime: sh.EndTime,
			EndsNextDay: sh.EndsNextDay, BreakMinutes: int(sh.BreakMinutes), BreakPaid: sh.BreakPaid, Used: sh.Used || begun,
		})
	}
	return out, nil
}

func emptyToNil(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intPtr(v int32, valid bool) *int {
	if !valid {
		return nil
	}
	return ptr(int(v))
}
