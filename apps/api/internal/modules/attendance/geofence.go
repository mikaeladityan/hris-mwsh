package attendance

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/attendance/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// ZoneRuleKind is what the zone check of a WFO punch must do on a local date (BR11, BR12).
type ZoneRuleKind string

// The kinds.
const (
	// ZoneRuleCheck: judge the point against the zones of the version.
	ZoneRuleCheck ZoneRuleKind = "CHECK"
	// ZoneRuleException: an active exception of the employee wins. No zone check applies (AC13).
	ZoneRuleException ZoneRuleKind = "EXCEPTION"
	// ZoneRuleNoGeofence: neither a version nor an exception covers the date. Clock In is not available (BR12).
	ZoneRuleNoGeofence ZoneRuleKind = "NO_GEOFENCE"
)

// Zone is one circle of a geofence version.
type Zone struct {
	ID        string
	Name      string
	Latitude  float64
	Longitude float64
	RadiusM   int
}

// ZoneRule is the answer of ResolveZoneRule.
type ZoneRule struct {
	Kind        ZoneRuleKind
	VersionID   string // set for ZoneRuleCheck
	Zones       []Zone // set for ZoneRuleCheck, ordered by name
	ExceptionID string // set for ZoneRuleException
}

// ResolveZoneRule answers what the zone check does for the employee at the location on a local date (BR11, BR12,
// AC13). An active exception wins and needs no version. The end date of a version and of an exception is exclusive.
// localDate is the work date in the zone of the location: only its year, month, and day count. db may be a pool or
// the transaction of the punch.
func ResolveZoneRule(ctx context.Context, d store.DBTX, locationID, employeeID string, localDate time.Time) (ZoneRule, error) {
	q := store.New(d)
	on := dateArg(localDate)
	exceptionID, err := q.ActiveGeofenceExceptionAt(ctx, store.ActiveGeofenceExceptionAtParams{EmployeeID: employeeID, OnDate: on})
	if err == nil {
		return ZoneRule{Kind: ZoneRuleException, ExceptionID: exceptionID}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ZoneRule{}, fmt.Errorf("attendance: read the active exception: %w", err)
	}
	versionID, err := q.ActiveGeofenceVersionAt(ctx, store.ActiveGeofenceVersionAtParams{LocationID: locationID, OnDate: on})
	if errors.Is(err, pgx.ErrNoRows) {
		return ZoneRule{Kind: ZoneRuleNoGeofence}, nil
	}
	if err != nil {
		return ZoneRule{}, fmt.Errorf("attendance: read the active version: %w", err)
	}
	rows, err := q.ListGeofenceZones(ctx, []string{versionID})
	if err != nil {
		return ZoneRule{}, fmt.Errorf("attendance: read the zones: %w", err)
	}
	zones := make([]Zone, len(rows))
	for i, z := range rows {
		zones[i] = Zone{ID: z.ID, Name: z.Name, Latitude: z.Latitude, Longitude: z.Longitude, RadiusM: int(z.RadiusM)}
	}
	return ZoneRule{Kind: ZoneRuleCheck, VersionID: versionID, Zones: zones}, nil
}

// Messages of the 404 answers. A missing id and an out-of-scope id use the same text (S05, AB4).
const (
	msgLocationNotFound  = "Lokasi kerja tidak ditemukan"
	msgVersionNotFound   = "Versi zona tidak ditemukan"
	msgEmployeeNotFound  = "Karyawan tidak ditemukan"
	msgExceptionNotFound = "Pengecualian zona tidak ditemukan"
)

// ── versions ─────────────────────────────────────────────────────────────────

type zoneInput struct {
	Name      string  `json:"name"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
	RadiusM   int     `json:"radius_m"`
}

type versionInput struct {
	ValidFrom time.Time
	Zones     []zoneInput
}

func (s *service) locationInScope(ctx context.Context, q *store.Queries, scope rbac.Scope, id string) (store.GetLocationInScopeRow, error) {
	loc, err := q.GetLocationInScope(ctx, store.GetLocationInScopeParams{ID: id, HasAllCompanies: scope.All, CompanyIds: companyIDs(scope)})
	if errors.Is(err, pgx.ErrNoRows) {
		return loc, domainError(CodeNotFound, msgLocationNotFound)
	}
	if err != nil {
		return loc, fmt.Errorf("attendance: read the location: %w", err)
	}
	return loc, nil
}

func zoneLoc(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}
	return loc
}

// versionState is the state of a version on a local date. The server computes it (the spec says it is not stored).
func versionState(v store.ListGeofenceVersionsRow, today time.Time) contract.AttendanceVersionState {
	switch {
	case v.CancelledAt.Valid:
		return contract.AttendanceVersionStateCANCELLED
	case v.ValidFrom.Time.After(today):
		return contract.AttendanceVersionStateUPCOMING
	case v.ValidUntil.Valid && !v.ValidUntil.Time.After(today):
		return contract.AttendanceVersionStateENDED
	default:
		return contract.AttendanceVersionStateACTIVE
	}
}

// versionsOf reads the versions of a location (or one version) with their zones.
func (s *service) versionsOf(ctx context.Context, q *store.Queries, locationID, versionID string, today time.Time) ([]contract.AttendanceGeofenceVersion, error) {
	rows, err := q.ListGeofenceVersions(ctx, store.ListGeofenceVersionsParams{
		LocationID: locationID, VersionID: pgtype.Text{String: versionID, Valid: versionID != ""},
	})
	if err != nil {
		return nil, fmt.Errorf("attendance: list versions: %w", err)
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	zones, err := q.ListGeofenceZones(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("attendance: list zones: %w", err)
	}
	byVersion := map[string][]contract.AttendanceZone{}
	for _, z := range zones {
		byVersion[z.VersionID] = append(byVersion[z.VersionID], contract.AttendanceZone{
			Id: z.ID, Name: z.Name, Latitude: z.Latitude, Longitude: z.Longitude, RadiusM: int(z.RadiusM),
		})
	}
	out := make([]contract.AttendanceGeofenceVersion, len(rows))
	for i, r := range rows {
		zs := byVersion[r.ID]
		if zs == nil {
			zs = []contract.AttendanceZone{}
		}
		created := contract.AttendanceInstant(r.CreatedAt.Time)
		out[i] = contract.AttendanceGeofenceVersion{
			Id: r.ID, ValidFrom: dateOut(r.ValidFrom), ValidUntil: datePtrOut(r.ValidUntil), State: versionState(r, today),
			InUse: r.InUse, RowVersion: int(r.RowVersion), Zones: zs, CreatedAt: &created,
		}
	}
	return out, nil
}

func (s *service) listLocations(ctx context.Context, user auth.User, companyID string, page, take int) (contract.ResponseAttendanceGeofenceList, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceGeofenceList{}, err
	}
	q := store.New(s.pool)
	skip, limit := pageOf(page, take)
	company := pgtype.Text{String: companyID, Valid: companyID != ""}
	total, err := q.CountGeofenceLocations(ctx, store.CountGeofenceLocationsParams{HasAllCompanies: scope.All, CompanyIds: companyIDs(scope), CompanyID: company})
	if err != nil {
		return contract.ResponseAttendanceGeofenceList{}, fmt.Errorf("attendance: count locations: %w", err)
	}
	rows, err := q.ListGeofenceLocations(ctx, store.ListGeofenceLocationsParams{
		At: pgtype.Timestamptz{Time: s.now(), Valid: true}, HasAllCompanies: scope.All, CompanyIds: companyIDs(scope),
		CompanyID: company, Skip: skip, Take: limit,
	})
	if err != nil {
		return contract.ResponseAttendanceGeofenceList{}, fmt.Errorf("attendance: list locations: %w", err)
	}
	items := make([]contract.AttendanceGeofenceLocationRow, len(rows))
	for i, r := range rows {
		items[i] = contract.AttendanceGeofenceLocationRow{
			LocationId: r.LocationID, LocationName: r.LocationName, CompanyId: r.CompanyID, CompanyName: r.CompanyName,
			ActiveVersionId: textPtrOut(r.ActiveVersionID), ActiveValidFrom: datePtrOut(r.ActiveValidFrom), ZoneCount: int(r.ZoneCount),
		}
	}
	return contract.ResponseAttendanceGeofenceList{Items: items, Total: int(total), Page: pageNumber(page), Take: int(limit)}, nil
}

func pageNumber(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func (s *service) getLocation(ctx context.Context, user auth.User, locationID string) (contract.ResponseAttendanceGeofenceLocation, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceGeofenceLocation{}, err
	}
	q := store.New(s.pool)
	loc, err := s.locationInScope(ctx, q, scope, locationID)
	if err != nil {
		return contract.ResponseAttendanceGeofenceLocation{}, err
	}
	versions, err := s.versionsOf(ctx, q, loc.ID, "", civil(s.now(), zoneLoc(loc.TimeZone)))
	if err != nil {
		return contract.ResponseAttendanceGeofenceLocation{}, err
	}
	return contract.ResponseAttendanceGeofenceLocation{LocationId: loc.ID, LocationName: loc.Name, TimeZone: loc.TimeZone, Versions: versions}, nil
}

func validateZones(zones []zoneInput) error {
	if len(zones) < 1 || len(zones) > maxZonesPerVersion {
		return errValidation("zone_count", "Versi memerlukan 1 sampai 100 zona", "zones")
	}
	seen := map[string]bool{}
	for i, z := range zones {
		name := strings.TrimSpace(z.Name)
		if name == "" {
			return errValidation("name_required", "Nama zona wajib diisi", "zones", i, "name")
		}
		if seen[strings.ToLower(name)] {
			return errValidation("zone_name_taken", "Nama zona harus berbeda dalam satu versi", "zones", i, "name")
		}
		seen[strings.ToLower(name)] = true
		if z.RadiusM < radiusMinMeters || z.RadiusM > radiusMaxMeters {
			return errValidation("radius_range", "Radius zona 1 sampai 10.000 meter", "zones", i, "radius_m")
		}
	}
	return nil
}

func (s *service) createVersion(ctx context.Context, user auth.User, locationID string, in versionInput) (contract.AttendanceGeofenceVersion, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.AttendanceGeofenceVersion{}, err
	}
	loc, err := s.locationInScope(ctx, store.New(s.pool), scope, locationID)
	if err != nil {
		return contract.AttendanceGeofenceVersion{}, err
	}
	if err := validateZones(in.Zones); err != nil {
		return contract.AttendanceGeofenceVersion{}, err
	}
	today := civil(s.now(), zoneLoc(loc.TimeZone))
	if in.ValidFrom.Before(today) {
		return contract.AttendanceGeofenceVersion{}, errValidation("start_in_past", "Tanggal mulai versi tidak boleh sebelum hari ini", "valid_from")
	}

	var out contract.AttendanceGeofenceVersion
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// Flow.md → Locks step 8: one writer per location, so the overlap rule and the zone count hold.
		if _, err := q.LockLocation(ctx, loc.ID); err != nil {
			return fmt.Errorf("attendance: lock the location: %w", err)
		}
		if _, err := q.EndOpenGeofenceVersion(ctx, store.EndOpenGeofenceVersionParams{ValidUntil: dateArg(in.ValidFrom), LocationID: loc.ID}); err != nil {
			return fmt.Errorf("attendance: end the open version: %w", err)
		}
		id, err := q.InsertGeofenceVersion(ctx, store.InsertGeofenceVersionParams{LocationID: loc.ID, ValidFrom: dateArg(in.ValidFrom), ActorAccountID: user.ID})
		if db.ErrorCode(err) == pgExclusionViolation {
			return httpx.Conflict("Versi zona bertumpuk dengan versi lain di lokasi ini", "", nil)
		}
		if err != nil {
			return fmt.Errorf("attendance: insert the version: %w", err)
		}
		for _, z := range in.Zones {
			err := q.InsertGeofenceZone(ctx, store.InsertGeofenceZoneParams{
				VersionID: id, Name: strings.TrimSpace(z.Name), Latitude: z.Latitude, Longitude: z.Longitude, RadiusM: int32(z.RadiusM), //nolint:gosec // 1 to 10,000, checked above
			})
			if db.ErrorCode(err) == pgUniqueViolation {
				return errValidation("zone_name_taken", "Nama zona harus berbeda dalam satu versi", "zones")
			}
			if err != nil {
				return fmt.Errorf("attendance: insert a zone: %w", err)
			}
		}
		desc := fmt.Sprintf("Geofence version created: %s (location %s, from %s, %d zones)", id, loc.ID, in.ValidFrom.Format(time.DateOnly), len(in.Zones))
		if err := s.activity.LogTxCompanies(ctx, tx, []string{loc.CompanyID}, activity.Create, desc); err != nil {
			return err
		}
		versions, err := s.versionsOf(ctx, q, loc.ID, id, today)
		if err != nil {
			return err
		}
		out = versions[0]
		return nil
	})
	return out, err
}

func (s *service) cancelVersion(ctx context.Context, user auth.User, locationID, versionID string, rowVersion int) (contract.AttendanceGeofenceVersion, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.AttendanceGeofenceVersion{}, err
	}
	loc, err := s.locationInScope(ctx, store.New(s.pool), scope, locationID)
	if err != nil {
		return contract.AttendanceGeofenceVersion{}, err
	}
	today := civil(s.now(), zoneLoc(loc.TimeZone))

	var out contract.AttendanceGeofenceVersion
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// The same order as the create: the location row first, then the version rows.
		if _, err := q.LockLocation(ctx, loc.ID); err != nil {
			return fmt.Errorf("attendance: lock the location: %w", err)
		}
		v, err := q.GetGeofenceVersionForUpdate(ctx, store.GetGeofenceVersionForUpdateParams{ID: versionID, LocationID: loc.ID})
		if errors.Is(err, pgx.ErrNoRows) {
			return domainError(CodeNotFound, msgVersionNotFound)
		}
		if err != nil {
			return fmt.Errorf("attendance: lock the version: %w", err)
		}
		if v.CancelledAt.Valid || int(v.RowVersion) != rowVersion {
			return domainError(CodeStaleVersion, "Versi zona sudah berubah. Muat ulang lalu coba lagi")
		}
		inUse, err := q.GeofenceVersionInUse(ctx, pgtype.Text{String: v.ID, Valid: true})
		if err != nil {
			return fmt.Errorf("attendance: check the version use: %w", err)
		}
		// A version that has begun is locked, used or not: a punch of today may be on its way (BR11, AC12).
		if inUse || !v.ValidFrom.Time.After(today) {
			return domainError(CodeVersionInUse, "Versi zona sudah berlaku atau sudah dipakai absen. Buat versi baru")
		}
		n, err := q.CancelGeofenceVersion(ctx, store.CancelGeofenceVersionParams{
			ActorAccountID: pgtype.Text{String: user.ID, Valid: true}, ID: v.ID, RowVersion: v.RowVersion,
		})
		if err != nil {
			return fmt.Errorf("attendance: cancel the version: %w", err)
		}
		if n == 0 {
			return domainError(CodeStaleVersion, "Versi zona sudah berubah. Muat ulang lalu coba lagi")
		}
		if _, err := q.ReopenGeofencePredecessor(ctx, store.ReopenGeofencePredecessorParams{
			NewValidUntil: v.ValidUntil, LocationID: loc.ID, CancelledValidFrom: v.ValidFrom, CancelledID: v.ID,
		}); err != nil {
			return fmt.Errorf("attendance: reopen the predecessor: %w", err)
		}
		desc := fmt.Sprintf("Geofence version cancelled: %s (location %s, from %s)", v.ID, loc.ID, v.ValidFrom.Time.Format(time.DateOnly))
		if err := s.activity.LogTxCompanies(ctx, tx, []string{loc.CompanyID}, activity.Update, desc); err != nil {
			return err
		}
		versions, err := s.versionsOf(ctx, q, loc.ID, v.ID, today)
		if err != nil {
			return err
		}
		out = versions[0]
		return nil
	})
	return out, err
}

// ── exceptions ───────────────────────────────────────────────────────────────

type exceptionInput struct {
	EmployeeID string
	ValidFrom  time.Time
	ValidUntil time.Time
	Reason     string
}

func exceptionOut(r store.ListGeofenceExceptionsRow) contract.AttendanceGeofenceExceptionRow {
	return contract.AttendanceGeofenceExceptionRow{
		Id: r.ID, EmployeeId: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, EmployeeName: r.EmployeeName,
		Mode: contract.AttendanceExceptionMode(r.Mode), ValidFrom: dateOut(r.ValidFrom), ValidUntil: dateOut(r.ValidUntil),
		Reason: r.Reason, Status: contract.AttendanceExceptionStatus(r.Status), CreatedByAccountId: r.CreatedByAccountID,
		CreatedByName: textPtrOut(r.CreatedByName), CancelledAt: instantPtrOut(r.CancelledAt), CancelReason: textPtrOut(r.CancelReason),
	}
}

// checkReason applies the 10 to 1,000 characters rule to the trimmed text (BR22). The schema counts the raw text, so
// ten spaces and a letter pass the schema and fail here.
func checkReason(reason string) (string, error) {
	text := strings.TrimSpace(reason)
	if n := utf8.RuneCountInString(text); n < reasonMinLength || n > reasonMaxLength {
		return "", errValidation("reason_length", "Alasan 10 sampai 1.000 karakter", "reason")
	}
	return text, nil
}

func (s *service) businessToday() time.Time { return civil(s.now(), s.zone) }

func (s *service) listExceptions(ctx context.Context, user auth.User, employeeID, status string, page, take int) (contract.ResponseAttendanceGeofenceExceptionList, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseAttendanceGeofenceExceptionList{}, err
	}
	q := store.New(s.pool)
	skip, limit := pageOf(page, take)
	emp := pgtype.Text{String: employeeID, Valid: employeeID != ""}
	st := pgtype.Text{String: status, Valid: status != ""}
	total, err := q.CountGeofenceExceptions(ctx, store.CountGeofenceExceptionsParams{
		Status: st, Today: dateArg(s.businessToday()), HasAllCompanies: scope.All, CompanyIds: companyIDs(scope), EmployeeID: emp,
	})
	if err != nil {
		return contract.ResponseAttendanceGeofenceExceptionList{}, fmt.Errorf("attendance: count exceptions: %w", err)
	}
	rows, err := q.ListGeofenceExceptions(ctx, store.ListGeofenceExceptionsParams{
		Status: st, Skip: skip, Take: limit, Today: dateArg(s.businessToday()), HasAllCompanies: scope.All, CompanyIds: companyIDs(scope), EmployeeID: emp,
	})
	if err != nil {
		return contract.ResponseAttendanceGeofenceExceptionList{}, fmt.Errorf("attendance: list exceptions: %w", err)
	}
	items := make([]contract.AttendanceGeofenceExceptionRow, len(rows))
	for i, r := range rows {
		items[i] = exceptionOut(r)
	}
	return contract.ResponseAttendanceGeofenceExceptionList{Items: items, Total: int(total), Page: pageNumber(page), Take: int(limit)}, nil
}

func (s *service) createException(ctx context.Context, user auth.User, in exceptionInput) (contract.AttendanceGeofenceExceptionRow, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, err
	}
	emp, err := store.New(s.pool).GetEmployeeInScope(ctx, store.GetEmployeeInScopeParams{ID: in.EmployeeID, HasAllCompanies: scope.All, CompanyIds: companyIDs(scope)})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.AttendanceGeofenceExceptionRow{}, domainError(CodeNotFound, msgEmployeeNotFound)
	}
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, fmt.Errorf("attendance: read the employee: %w", err)
	}
	if !in.ValidUntil.After(in.ValidFrom) {
		return contract.AttendanceGeofenceExceptionRow{}, errValidation("range_order", "Tanggal akhir harus setelah tanggal mulai", "valid_until")
	}
	reason, err := checkReason(in.Reason)
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, err
	}

	var out contract.AttendanceGeofenceExceptionRow
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		id, err := q.InsertGeofenceException(ctx, store.InsertGeofenceExceptionParams{
			EmployeeID: emp.ID, ValidFrom: dateArg(in.ValidFrom), ValidUntil: dateArg(in.ValidUntil), Reason: reason, ActorAccountID: user.ID,
		})
		if db.ErrorCode(err) == pgExclusionViolation {
			return httpx.Conflict("Karyawan sudah punya pengecualian zona pada tanggal tersebut", "", nil)
		}
		if err != nil {
			return fmt.Errorf("attendance: insert the exception: %w", err)
		}
		desc := fmt.Sprintf("Geofence exception created: %s (employee %s, %s to %s, reason: %s)", id, emp.ID,
			in.ValidFrom.Format(time.DateOnly), in.ValidUntil.Format(time.DateOnly), reason)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.CompanyID}, activity.Create, desc); err != nil {
			return err
		}
		row, err := s.exceptionRow(ctx, q, scope, id)
		out = row
		return err
	})
	return out, err
}

// exceptionRow reads one exception inside the scope. A missing and an out-of-scope id give the same 404.
func (s *service) exceptionRow(ctx context.Context, q *store.Queries, scope rbac.Scope, id string) (contract.AttendanceGeofenceExceptionRow, error) {
	rows, err := q.ListGeofenceExceptions(ctx, store.ListGeofenceExceptionsParams{
		Today: dateArg(s.businessToday()), HasAllCompanies: scope.All, CompanyIds: companyIDs(scope),
		ID: pgtype.Text{String: id, Valid: true}, Take: 1,
	})
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, fmt.Errorf("attendance: read the exception: %w", err)
	}
	if len(rows) == 0 {
		return contract.AttendanceGeofenceExceptionRow{}, domainError(CodeNotFound, msgExceptionNotFound)
	}
	return exceptionOut(rows[0]), nil
}

func (s *service) cancelException(ctx context.Context, user auth.User, id, reason string) (contract.AttendanceGeofenceExceptionRow, error) {
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, err
	}
	cancelReason, err := checkReason(reason)
	if err != nil {
		return contract.AttendanceGeofenceExceptionRow{}, err
	}
	var out contract.AttendanceGeofenceExceptionRow
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		// The scope check comes first, so a foreign id never reaches the lock or the update.
		rows, err := q.ListGeofenceExceptions(ctx, store.ListGeofenceExceptionsParams{
			Today: dateArg(s.businessToday()), HasAllCompanies: scope.All, CompanyIds: companyIDs(scope), ID: pgtype.Text{String: id, Valid: true}, Take: 1,
		})
		if err != nil {
			return fmt.Errorf("attendance: read the exception: %w", err)
		}
		if len(rows) == 0 {
			return domainError(CodeNotFound, msgExceptionNotFound)
		}
		row := rows[0]
		locked, err := q.LockGeofenceException(ctx, id)
		if err != nil {
			return fmt.Errorf("attendance: lock the exception: %w", err)
		}
		if locked.CancelledAt.Valid {
			return httpx.Conflict("Pengecualian zona sudah dibatalkan", "", nil)
		}
		n, err := q.CancelGeofenceException(ctx, store.CancelGeofenceExceptionParams{
			ActorAccountID: pgtype.Text{String: user.ID, Valid: true}, CancelReason: pgtype.Text{String: cancelReason, Valid: true}, ID: id,
		})
		if err != nil {
			return fmt.Errorf("attendance: cancel the exception: %w", err)
		}
		if n == 0 {
			return httpx.Conflict("Pengecualian zona sudah dibatalkan", "", nil)
		}
		desc := fmt.Sprintf("Geofence exception cancelled: %s (employee %s, reason: %s)", id, row.EmployeeID, cancelReason)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{row.CompanyID}, activity.Update, desc); err != nil {
			return err
		}
		out, err = s.exceptionRow(ctx, q, scope, id)
		return err
	})
	return out, err
}
