package announcement

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// maxAudienceListItems is the hard ceiling of one audience list (S22). The Settings value of the listed employees is
// lower or equal; the other lists have no Settings value.
const maxAudienceListItems = 1000

// Audience is the audience of an announcement (BR6). In the mode "filters" an empty dimension list means "no filter"
// and the companies are CompanyIDs, or every company when AllCompanies. In the mode "employees" only EmployeeIDs is set:
// the companies are derived from the listed employees.
type Audience struct {
	Mode            store.AnnouncementAudienceMode
	AllCompanies    bool
	CompanyIDs      []string
	EmployeeTypeIDs []string
	DivisionIDs     []string
	PositionIDs     []string
	LocationIDs     []string
	EmployeeIDs     []string
}

// AudiencePatch holds the audience fields of an edit. A nil field is "not sent": it keeps the stored value, except
// that a change of the mode starts from an empty audience of the new mode.
type AudiencePatch struct {
	Mode            *store.AnnouncementAudienceMode
	AllCompanies    *bool
	CompanyIDs      *[]string
	EmployeeTypeIDs *[]string
	DivisionIDs     *[]string
	PositionIDs     *[]string
	LocationIDs     *[]string
	EmployeeIDs     *[]string
}

func (p AudiencePatch) empty() bool {
	return p.Mode == nil && p.AllCompanies == nil && p.CompanyIDs == nil && p.EmployeeTypeIDs == nil &&
		p.DivisionIDs == nil && p.PositionIDs == nil && p.LocationIDs == nil && p.EmployeeIDs == nil
}

// apply overlays the patch on the stored audience.
func (a Audience) apply(p AudiencePatch) Audience {
	out := a
	if p.Mode != nil && *p.Mode != a.Mode {
		out = Audience{Mode: *p.Mode}
	}
	if p.AllCompanies != nil {
		out.AllCompanies = *p.AllCompanies
		if out.AllCompanies && p.CompanyIDs == nil {
			out.CompanyIDs = nil
		}
	}
	if p.CompanyIDs != nil {
		out.CompanyIDs = *p.CompanyIDs
		if len(out.CompanyIDs) > 0 && p.AllCompanies == nil {
			out.AllCompanies = false
		}
	}
	setList := func(dst *[]string, src *[]string) {
		if src != nil {
			*dst = *src
		}
	}
	setList(&out.EmployeeTypeIDs, p.EmployeeTypeIDs)
	setList(&out.DivisionIDs, p.DivisionIDs)
	setList(&out.PositionIDs, p.PositionIDs)
	setList(&out.LocationIDs, p.LocationIDs)
	setList(&out.EmployeeIDs, p.EmployeeIDs)
	return out
}

// storedAudience reads the audience of an announcement in one statement (D09).
func storedAudience(ctx context.Context, q *store.Queries, announcementID string) (Audience, error) {
	row, err := q.GetAudience(ctx, announcementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Audience{}, notFound(msgAnnouncementNotFound)
	}
	if err != nil {
		return Audience{}, err
	}
	a := Audience{
		Mode: row.AudienceMode, AllCompanies: row.AllCompanies, CompanyIDs: row.CompanyIds,
		EmployeeTypeIDs: row.EmployeeTypeIds, DivisionIDs: row.DivisionIds, PositionIDs: row.PositionIds,
		LocationIDs: row.LocationIds, EmployeeIDs: row.EmployeeIds,
	}
	if a.Mode == store.AnnouncementAudienceModeEmployees {
		// The stored companies of this mode are derived from the listed employees; they are not a filter.
		a.CompanyIDs = nil
	}
	return a, nil
}

// issue is a 422 with one issue, the `{ code, path, message }` shape of a zod issue.
func issue(code, message string, path ...any) *httpx.AppError {
	return httpx.Validation("Validasi gagal", []httpx.Issue{{Code: code, Path: path, Message: message}})
}

// unprocessable is a 422 that carries a stable machine code.
func unprocessable(code, message string) *httpx.AppError {
	e := httpx.Validation(message, nil)
	e.Code = code
	return e
}

// dedupe returns the values without repeats, in the order of the first appearance.
func dedupe(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// normalize removes repeats from every list, so the checks below count each id once.
func (a Audience) normalize() Audience {
	a.CompanyIDs = dedupe(a.CompanyIDs)
	a.EmployeeTypeIDs = dedupe(a.EmployeeTypeIDs)
	a.DivisionIDs = dedupe(a.DivisionIDs)
	a.PositionIDs = dedupe(a.PositionIDs)
	a.LocationIDs = dedupe(a.LocationIDs)
	a.EmployeeIDs = dedupe(a.EmployeeIDs)
	return a
}

// checkShape applies the rules that need no database: the two modes are not mixed (BR6, AC11), the lists stay
// under the ceiling (S22), and a company filter and "every company" are not both set (BR7).
func (a Audience) checkShape() error {
	lists := map[string]int{
		"company_ids": len(a.CompanyIDs), "employee_type_ids": len(a.EmployeeTypeIDs), "division_ids": len(a.DivisionIDs),
		"position_ids": len(a.PositionIDs), "location_ids": len(a.LocationIDs), "employee_ids": len(a.EmployeeIDs),
	}
	for field, n := range lists {
		if n > maxAudienceListItems {
			return issue("too_big", fmt.Sprintf("Daftar maksimal %d item", maxAudienceListItems), field)
		}
	}
	switch a.Mode {
	case store.AnnouncementAudienceModeFilters:
		if len(a.EmployeeIDs) > 0 {
			return issue("invalid_mix", "Daftar karyawan tidak dapat digabung dengan filter", "employee_ids")
		}
		if a.AllCompanies && len(a.CompanyIDs) > 0 {
			return issue("invalid_mix", "Semua perusahaan tidak dapat digabung dengan daftar perusahaan", "company_ids")
		}
		if !a.AllCompanies && len(a.CompanyIDs) == 0 {
			return issue("too_small", "Pilih paling sedikit satu perusahaan", "company_ids")
		}
	case store.AnnouncementAudienceModeEmployees:
		if a.AllCompanies || len(a.CompanyIDs) > 0 || len(a.EmployeeTypeIDs) > 0 || len(a.DivisionIDs) > 0 ||
			len(a.PositionIDs) > 0 || len(a.LocationIDs) > 0 {
			return issue("invalid_mix", "Daftar karyawan tidak dapat digabung dengan filter", "audience_mode")
		}
		if len(a.EmployeeIDs) == 0 {
			return issue("too_small", "Pilih paling sedikit satu karyawan", "employee_ids")
		}
	default:
		return issue("invalid_enum_value", "Mode sasaran tidak dikenal", "audience_mode")
	}
	return nil
}

// checkScope validates the audience against the company scope and returns the companies to store (BR7, BR27).
// A company or an employee that is unknown or outside the scope answers the same 404. A list over the Settings cap
// answers 422 AUDIENCE_TOO_LARGE before any database read.
func (s *Service) checkScope(ctx context.Context, d store.DBTX, scope rbac.Scope, a Audience) ([]string, error) {
	q := store.New(d)
	if a.Mode == store.AnnouncementAudienceModeFilters {
		if a.AllCompanies && !scope.All {
			return nil, notFound(msgCompanyNotFound)
		}
		for _, id := range a.CompanyIDs {
			if !scope.Allows(id) {
				return nil, notFound(msgCompanyNotFound)
			}
		}
		return a.CompanyIDs, nil
	}

	limit, err := s.settingInt(ctx, d, KeyMaxListedEmployees)
	if err != nil {
		return nil, err
	}
	if len(a.EmployeeIDs) > limit {
		return nil, unprocessable(CodeAudienceTooLarge,
			fmt.Sprintf("Daftar karyawan melebihi batas %d (%s)", limit, KeyMaxListedEmployees))
	}
	rows, err := q.ListCompanyIDsOfEmployees(ctx, a.EmployeeIDs)
	if err != nil {
		return nil, err
	}
	if len(rows) != len(a.EmployeeIDs) {
		return nil, notFound(msgEmployeeNotFound)
	}
	companies := make([]string, 0, len(rows))
	for _, r := range rows {
		if !scope.Allows(r.CompanyID) {
			return nil, notFound(msgEmployeeNotFound)
		}
		companies = append(companies, r.CompanyID)
	}
	companies = dedupe(companies)
	slices.Sort(companies)
	return companies, nil
}

// replaceAudience rewrites the six audience tables and the header of a DRAFT announcement. The caller holds the
// announcement row lock and checked that the recipients are not fixed. The audience triggers are the second barrier.
func replaceAudience(ctx context.Context, q *store.Queries, announcementID string, a Audience, companies []string) error {
	deletes := []func(context.Context, string) error{
		q.DeleteAudienceCompanies, q.DeleteAudienceEmployeeTypes, q.DeleteAudienceDivisions,
		q.DeleteAudiencePositions, q.DeleteAudienceLocations, q.DeleteAudienceEmployees,
	}
	for _, del := range deletes {
		if err := del(ctx, announcementID); err != nil {
			return mapAudienceError(err)
		}
	}
	return insertAudience(ctx, q, announcementID, a, companies)
}

// insertAudience writes the lists that are not empty, one statement per table (D09).
func insertAudience(ctx context.Context, q *store.Queries, announcementID string, a Audience, companies []string) error {
	steps := []struct {
		ids []string
		run func() error
	}{
		{companies, func() error {
			return q.InsertAudienceCompanies(ctx, store.InsertAudienceCompaniesParams{AnnouncementID: announcementID, CompanyIds: companies})
		}},
		{a.EmployeeTypeIDs, func() error {
			return q.InsertAudienceEmployeeTypes(ctx, store.InsertAudienceEmployeeTypesParams{AnnouncementID: announcementID, EmployeeTypeIds: a.EmployeeTypeIDs})
		}},
		{a.DivisionIDs, func() error {
			return q.InsertAudienceDivisions(ctx, store.InsertAudienceDivisionsParams{AnnouncementID: announcementID, DivisionIds: a.DivisionIDs})
		}},
		{a.PositionIDs, func() error {
			return q.InsertAudiencePositions(ctx, store.InsertAudiencePositionsParams{AnnouncementID: announcementID, PositionIds: a.PositionIDs})
		}},
		{a.LocationIDs, func() error {
			return q.InsertAudienceLocations(ctx, store.InsertAudienceLocationsParams{AnnouncementID: announcementID, LocationIds: a.LocationIDs})
		}},
		{a.EmployeeIDs, func() error {
			return q.InsertAudienceEmployees(ctx, store.InsertAudienceEmployeesParams{AnnouncementID: announcementID, EmployeeIds: a.EmployeeIDs})
		}},
	}
	for _, step := range steps {
		if len(step.ids) == 0 {
			continue
		}
		if err := step.run(); err != nil {
			return mapAudienceError(err)
		}
	}
	return nil
}

// mapAudienceError turns the database refusals of an audience write into the answers of api.md.
func mapAudienceError(err error) error {
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch {
	case pgErr.Code == "23001" && pgErr.ConstraintName == "announcement_audience_locked":
		return httpx.Conflict("Sasaran tidak dapat diubah setelah pengumuman terbit", CodeAudienceLocked, nil)
	case pgErr.Code == "23503" && strings.Contains(pgErr.ConstraintName, "company_id_fkey"):
		return notFound(msgCompanyNotFound)
	case pgErr.Code == "23503" && strings.Contains(pgErr.ConstraintName, "employee_id_fkey"):
		return notFound(msgEmployeeNotFound)
	case pgErr.Code == "23503":
		return issue("invalid_reference", "Ada pilihan sasaran yang tidak dikenal", "audience")
	}
	return err
}

// AudienceCountInput is the input of the audience count (#14): a stored announcement, or an audience that the form
// has not saved yet.
type AudienceCountInput struct {
	AnnouncementID string
	Audience       Audience
}

// AudienceCount returns the number of ACTIVE employees that match the audience on the business date. With an
// announcement whose recipients are fixed it returns the stored recipient count and fixed = true. A count over
// `announcement.max_recipients` answers 422 AUDIENCE_TOO_LARGE (BR8, S22).
func (s *Service) AudienceCount(ctx context.Context, in AudienceCountInput) (count int, fixed bool, err error) {
	user, err := requestUser(ctx)
	if err != nil {
		return 0, false, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return 0, false, err
	}
	q := store.New(s.pool)
	audience := in.Audience.normalize()
	if in.AnnouncementID != "" {
		if err := announcementInScope(ctx, q, scope, in.AnnouncementID); err != nil {
			return 0, false, err
		}
		header, err := q.GetAnnouncement(ctx, in.AnnouncementID)
		if err != nil {
			return 0, false, err
		}
		if header.RecipientsFixedAt.Valid {
			n, err := q.CountRecipients(ctx, in.AnnouncementID)
			return int(n), true, err
		}
		if audience, err = storedAudience(ctx, q, in.AnnouncementID); err != nil {
			return 0, false, err
		}
	} else {
		if err := audience.checkShape(); err != nil {
			return 0, false, err
		}
		if _, err := s.checkScope(ctx, s.pool, scope, audience); err != nil {
			return 0, false, err
		}
	}
	ids, err := s.resolveRecipients(ctx, s.pool, audience, s.businessDate())
	return len(ids), false, err
}

// resolveRecipients resolves the audience to employee ids in one statement (D09). It asks for one row more than
// `announcement.max_recipients`: a longer result answers 422 AUDIENCE_TOO_LARGE and returns no id.
func (s *Service) resolveRecipients(ctx context.Context, d placement.DBTX, a Audience, businessDate time.Time) ([]string, error) {
	limit, err := s.settingInt(ctx, d, KeyMaxRecipients)
	if err != nil {
		return nil, err
	}
	if limit < 0 || limit >= math.MaxInt32 {
		return nil, fmt.Errorf("announcement: %s = %d is outside the range of the query limit", KeyMaxRecipients, limit)
	}
	ids, err := placement.ResolveAudience(ctx, d, placement.AudienceInput{
		Mode: string(a.Mode), BusinessDate: businessDate,
		CompanyIDs: a.CompanyIDs, EmployeeTypeIDs: a.EmployeeTypeIDs, DivisionIDs: a.DivisionIDs,
		PositionIDs: a.PositionIDs, LocationIDs: a.LocationIDs, EmployeeIDs: a.EmployeeIDs,
		Limit: int32(limit) + 1,
	})
	if err != nil {
		return nil, err
	}
	if len(ids) > limit {
		return nil, unprocessable(CodeAudienceTooLarge,
			fmt.Sprintf("Sasaran melebihi batas %d penerima (%s)", limit, KeyMaxRecipients))
	}
	return ids, nil
}
