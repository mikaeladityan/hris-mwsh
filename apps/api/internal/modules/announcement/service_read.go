package announcement

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Paging limits of the HR lists (ADR 0026, ADR 0013).
const (
	defaultTake = 25
	maxTake     = 500
	maxWindow   = 10_000
)

// readOnlyRepeatable is the one transaction shape of a read that runs several statements (L389).
var readOnlyRepeatable = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

func (s *Service) readTx(ctx context.Context, fn func(q *store.Queries) error) error {
	tx, err := s.pool.BeginTx(ctx, readOnlyRepeatable)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(store.New(tx))
}

// CompanyRef, NamedRef, and EmployeeRef are the small shapes of the audience.
type CompanyRef struct{ ID, Code, Name string }
type NamedRef struct{ ID, Name string }
type EmployeeRef struct{ ID, EmployeeNumber, FullName string }

// AudienceSummary is the audience in short form for the list.
type AudienceSummary struct {
	Mode                                                                          store.AnnouncementAudienceMode
	AllCompanies                                                                  bool
	Companies                                                                     []CompanyRef
	EmployeeTypeCount, DivisionCount, PositionCount, LocationCount, EmployeeCount int
}

// AudienceDetail is the audience as stored, with names. Lists are never nil.
type AudienceDetail struct {
	Mode          store.AnnouncementAudienceMode
	AllCompanies  bool
	Companies     []CompanyRef
	EmployeeTypes []NamedRef
	Divisions     []NamedRef
	Positions     []NamedRef
	Locations     []NamedRef
	Employees     []EmployeeRef
}

// ListQuery is the query of the HR list (api.md #1). Zero values take the defaults.
type ListQuery struct {
	Status    string
	CompanyID string
	Page      int
	Take      int
	SortBy    string
	SortOrder string
}

// ListItem is one announcement with its shown version. AckCount is nil for a version without the flag (A5).
type ListItem struct {
	ID             string
	Title          string
	VersionNumber  int
	Status         store.AnnouncementVersionStatus
	Audience       AudienceSummary
	RecipientCount int
	AckCount       *int
	PublishedAt    *time.Time
	CreatedByName  string
	UpdatedAt      time.Time
}

// ListResult is one page and the total before paging.
type ListResult struct {
	Items []ListItem
	Total int
}

func unsetTime(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time
	return &v
}

func intPtr(n int) *int { return &n }

// paging checks page and take and returns the SQL window (api.md #1 and #13).
func paging(page, take int) (limit, offset int32, err error) {
	if page == 0 {
		page = 1
	}
	if take == 0 {
		take = defaultTake
	}
	switch {
	case page < 1:
		return 0, 0, issue("too_small", "Halaman minimal 1", "page")
	case take < 1 || take > maxTake:
		return 0, 0, issue("invalid_range", fmt.Sprintf("Jumlah baris harus 1 sampai %d", maxTake), "take")
	case page > maxWindow/take: // a division, so a huge page never overflows the product (qc09-F1)
		return 0, 0, issue("invalid_range", fmt.Sprintf("Jendela halaman melebihi %d baris", maxWindow), "page")
	}
	// The checks above bound take by maxTake and the offset by maxWindow, both far below the int32 range.
	return int32(take), int32((page - 1) * take), nil //nolint:gosec // bounded by maxTake and maxWindow
}

var (
	listSortColumns = []string{"updated_at", "title", "published_at"}
	versionStatuses = []store.AnnouncementVersionStatus{
		store.AnnouncementVersionStatusDRAFT, store.AnnouncementVersionStatusSCHEDULED,
		store.AnnouncementVersionStatusPUBLISHED, store.AnnouncementVersionStatusEXPIRED,
		store.AnnouncementVersionStatusARCHIVED,
	}
)

// List returns one page of the announcements in the company scope of the actor (BR24). An announcement whose audience
// has a company outside the scope is left out. The list is one statement (D09).
func (s *Service) List(ctx context.Context, in ListQuery) (ListResult, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return ListResult{}, err
	}
	limit, offset, err := paging(in.Page, in.Take)
	if err != nil {
		return ListResult{}, err
	}
	sortBy, sortOrder := in.SortBy, in.SortOrder
	if sortBy == "" {
		sortBy = "updated_at"
	}
	if sortOrder == "" {
		sortOrder = "desc"
	}
	if !slices.Contains(listSortColumns, sortBy) {
		return ListResult{}, issue("invalid_enum", "Kolom urutan tidak dikenal", "sortBy")
	}
	if sortOrder != "asc" && sortOrder != "desc" {
		return ListResult{}, issue("invalid_enum", "Arah urutan harus asc atau desc", "sortOrder")
	}
	params := store.ListAnnouncementsParams{SortBy: sortBy, SortOrder: sortOrder, RowLimit: limit, RowOffset: offset}
	if in.Status != "" {
		st := store.AnnouncementVersionStatus(in.Status)
		if !slices.Contains(versionStatuses, st) {
			return ListResult{}, issue("invalid_enum", "Status tidak dikenal", "status")
		}
		params.Status = store.NullAnnouncementVersionStatus{AnnouncementVersionStatus: st, Valid: true}
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return ListResult{}, err
	}
	if in.CompanyID != "" {
		// A company outside the scope needs no 404: an announcement that holds it is outside the scope too, so the
		// scope filter of the same statement leaves nothing (the list contract has no 404, api.md #1).
		params.CompanyID = pgtype.Text{String: in.CompanyID, Valid: true}
	}
	params.HasAllCompanies, params.CompanyIds = scope.All, nonNilStrings(scope.IDs)

	rows, err := store.New(s.pool).ListAnnouncements(ctx, params)
	if err != nil {
		return ListResult{}, err
	}
	out := ListResult{Items: make([]ListItem, 0, len(rows))}
	for _, r := range rows {
		companies, err := decodeJSON[[]companyJSON](r.Companies)
		if err != nil {
			return ListResult{}, err
		}
		item := ListItem{
			ID: r.ID, Title: r.Title, VersionNumber: int(r.VersionNumber), Status: r.Status,
			RecipientCount: int(r.RecipientCount), PublishedAt: unsetTime(r.PublishedAt),
			CreatedByName: r.CreatedByName, UpdatedAt: r.UpdatedAt.Time,
			Audience: AudienceSummary{
				Mode: r.AudienceMode, AllCompanies: r.AllCompanies, Companies: companyRefs(companies),
				EmployeeTypeCount: int(r.EmployeeTypeCount), DivisionCount: int(r.DivisionCount),
				PositionCount: int(r.PositionCount), LocationCount: int(r.LocationCount), EmployeeCount: int(r.EmployeeCount),
			},
		}
		if r.AckCounted {
			item.AckCount = intPtr(int(r.AckCount))
		}
		out.Total = int(r.Total)
		out.Items = append(out.Items, item)
	}
	return out, nil
}

type companyJSON struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type namedJSON struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type employeeJSON struct {
	ID             string `json:"id"`
	EmployeeNumber string `json:"employee_number"`
	FullName       string `json:"full_name"`
}

func decodeJSON[T any](raw []byte) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("announcement: decode audience: %w", err)
	}
	return v, nil
}

func companyRefs(in []companyJSON) []CompanyRef {
	out := make([]CompanyRef, len(in))
	for i, c := range in {
		out[i] = CompanyRef(c)
	}
	return out
}

func namedRefs(in []namedJSON) []NamedRef {
	out := make([]NamedRef, len(in))
	for i, n := range in {
		out[i] = NamedRef(n)
	}
	return out
}

// Version is one version with its counts. AckCount and PendingCount are nil for a version that does not require
// acknowledgement or is not yet published (A5).
type Version struct {
	ID               string
	Number           int
	Status           store.AnnouncementVersionStatus
	Title            string
	Body             string
	AckRequired      bool
	DueDate          *time.Time
	DisplayEndsAt    *time.Time
	PublishAt        *time.Time
	PublishedAt      *time.Time
	ContentHash      *string
	SettingsVersions map[string]string
	EndedAt          *time.Time
	RecipientCount   int
	AckCount         *int
	PendingCount     *int
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// VersionSummary is one row of the version history. It holds no text.
type VersionSummary struct {
	ID          string
	Number      int
	Status      store.AnnouncementVersionStatus
	PublishedAt *time.Time
	EndedAt     *time.Time
	UpdatedAt   time.Time
}

// Detail is the announcement with its audience, its current and open versions, and its history (api.md #3).
type Detail struct {
	ID                string
	Audience          AudienceDetail
	RecipientsFixedAt *time.Time
	CreatedByName     string
	CreatedAt         time.Time
	UpdatedAt         time.Time
	Current           Version
	Open              *Version
	Versions          []VersionSummary
}

func isLive(st store.AnnouncementVersionStatus) bool {
	return st == store.AnnouncementVersionStatusPUBLISHED || st == store.AnnouncementVersionStatusEXPIRED ||
		st == store.AnnouncementVersionStatusARCHIVED
}

// versionOf maps a stored version and adds its counts. recipients is the recipient count of the announcement.
func versionOf(ctx context.Context, q *store.Queries, v store.AnnouncementVersion, recipients int) (Version, error) {
	out := Version{
		ID: v.ID, Number: int(v.Number), Status: v.Status, Title: v.Title, Body: v.Body, AckRequired: v.AckRequired,
		DisplayEndsAt: unsetTime(v.DisplayEndsAt), PublishAt: unsetTime(v.PublishAt), PublishedAt: unsetTime(v.PublishedAt),
		EndedAt: unsetTime(v.EndedAt), RecipientCount: recipients, CreatedAt: v.CreatedAt.Time, UpdatedAt: v.UpdatedAt.Time,
	}
	if v.DueDate.Valid {
		d := v.DueDate.Time
		out.DueDate = &d
	}
	if v.ContentHash.Valid {
		h := v.ContentHash.String
		out.ContentHash = &h
	}
	if len(v.SettingsVersions) > 0 {
		m, err := decodeJSON[map[string]string](v.SettingsVersions)
		if err != nil {
			return Version{}, err
		}
		out.SettingsVersions = m
	}
	if v.AckRequired && isLive(v.Status) {
		acks, err := q.CountVersionAcks(ctx, v.ID)
		if err != nil {
			return Version{}, err
		}
		pending := max(recipients-int(acks), 0)
		out.AckCount, out.PendingCount = intPtr(int(acks)), intPtr(pending)
	}
	return out, nil
}

// Get returns the detail of an announcement in scope (api.md #3). Out of scope answers 404 (BR24).
func (s *Service) Get(ctx context.Context, announcementID string) (Detail, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Detail{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return Detail{}, err
	}
	var out Detail
	err = s.readTx(ctx, func(q *store.Queries) error {
		if err := announcementInScope(ctx, q, scope, announcementID); err != nil {
			return err
		}
		header, err := q.GetAnnouncement(ctx, announcementID)
		if err != nil {
			return err
		}
		audience, err := audienceDetail(ctx, q, announcementID)
		if err != nil {
			return err
		}
		versions, err := q.ListVersions(ctx, announcementID) // newest first
		if err != nil {
			return err
		}
		recipients, err := q.CountRecipients(ctx, announcementID)
		if err != nil {
			return err
		}

		out = Detail{
			ID: header.ID, Audience: audience, RecipientsFixedAt: unsetTime(header.RecipientsFixedAt),
			CreatedByName: header.CreatedByName, CreatedAt: header.CreatedAt.Time, UpdatedAt: header.UpdatedAt.Time,
			Versions: make([]VersionSummary, 0, len(versions)),
		}
		var current, open *store.AnnouncementVersion
		for i := range versions {
			v := versions[i]
			out.Versions = append(out.Versions, VersionSummary{
				ID: v.ID, Number: int(v.Number), Status: v.Status, PublishedAt: unsetTime(v.PublishedAt),
				EndedAt: unsetTime(v.EndedAt), UpdatedAt: v.UpdatedAt.Time,
			})
			switch {
			case isLive(v.Status) && current == nil:
				current = &versions[i]
			case (v.Status == store.AnnouncementVersionStatusDRAFT || v.Status == store.AnnouncementVersionStatusSCHEDULED):
				open = &versions[i]
			}
		}
		if current == nil { // a first version that is still a DRAFT or SCHEDULED
			current, open = open, nil
		}
		if current == nil {
			return notFound(msgAnnouncementNotFound)
		}
		if out.Current, err = versionOf(ctx, q, *current, int(recipients)); err != nil {
			return err
		}
		if open != nil {
			v, err := versionOf(ctx, q, *open, int(recipients))
			if err != nil {
				return err
			}
			out.Open = &v
		}
		return nil
	})
	return out, err
}

func audienceDetail(ctx context.Context, q *store.Queries, announcementID string) (AudienceDetail, error) {
	row, err := q.GetAudienceDetail(ctx, announcementID)
	if err != nil {
		return AudienceDetail{}, err
	}
	companies, err := decodeJSON[[]companyJSON](row.Companies)
	if err != nil {
		return AudienceDetail{}, err
	}
	types, err := decodeJSON[[]namedJSON](row.EmployeeTypes)
	if err != nil {
		return AudienceDetail{}, err
	}
	divisions, err := decodeJSON[[]namedJSON](row.Divisions)
	if err != nil {
		return AudienceDetail{}, err
	}
	positions, err := decodeJSON[[]namedJSON](row.Positions)
	if err != nil {
		return AudienceDetail{}, err
	}
	locations, err := decodeJSON[[]namedJSON](row.Locations)
	if err != nil {
		return AudienceDetail{}, err
	}
	employees, err := decodeJSON[[]employeeJSON](row.Employees)
	if err != nil {
		return AudienceDetail{}, err
	}
	out := AudienceDetail{
		Mode: row.AudienceMode, AllCompanies: row.AllCompanies, Companies: companyRefs(companies),
		EmployeeTypes: namedRefs(types), Divisions: namedRefs(divisions), Positions: namedRefs(positions),
		Locations: namedRefs(locations), Employees: make([]EmployeeRef, len(employees)),
	}
	for i, e := range employees {
		out.Employees[i] = EmployeeRef(e)
	}
	return out, nil
}

// GetVersion returns one version with its counts (api.md #4). An unknown number answers 404.
func (s *Service) GetVersion(ctx context.Context, announcementID string, number int) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return Version{}, err
	}
	var out Version
	err = s.readTx(ctx, func(q *store.Queries) error {
		v, recipients, err := readVersion(ctx, q, scope, announcementID, number)
		if err != nil {
			return err
		}
		out, err = versionOf(ctx, q, v, recipients)
		return err
	})
	return out, err
}

// readVersion checks the scope, then reads the version and the recipient count of its announcement.
func readVersion(ctx context.Context, q *store.Queries, scope rbac.Scope, announcementID string, number int) (store.AnnouncementVersion, int, error) {
	if err := announcementInScope(ctx, q, scope, announcementID); err != nil {
		return store.AnnouncementVersion{}, 0, err
	}
	v, err := versionByNumber(ctx, q, announcementID, number)
	if err != nil {
		return store.AnnouncementVersion{}, 0, err
	}
	n, err := q.CountRecipients(ctx, announcementID)
	return v, int(n), err
}

// RecipientQuery is the query of the recipient table (api.md #13). Status is "", "pending", or "acknowledged".
type RecipientQuery struct {
	Status string
	Page   int
	Take   int
}

// RecipientRow is one recipient with its state for the version.
type RecipientRow struct {
	EmployeeID     string
	EmployeeNumber string
	FullName       string
	EmployeeStatus store.EmployeeStatus
	AcknowledgedAt *time.Time
	Overdue        bool
}

// RecipientList is one page of recipients and the total of the filter.
type RecipientList struct {
	Items []RecipientRow
	Total int
}

// Recipients returns the recipients of an announcement with their status for one version (api.md #13). The route
// never returns the body or a hash.
func (s *Service) Recipients(ctx context.Context, announcementID string, number int, in RecipientQuery) (RecipientList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return RecipientList{}, err
	}
	limit, offset, err := paging(in.Page, in.Take)
	if err != nil {
		return RecipientList{}, err
	}
	if in.Status != "" && in.Status != "pending" && in.Status != "acknowledged" {
		return RecipientList{}, issue("invalid_enum", "Status harus pending atau acknowledged", "status")
	}
	status := pgtype.Text{String: in.Status, Valid: in.Status != ""}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return RecipientList{}, err
	}

	var out RecipientList
	err = s.readTx(ctx, func(q *store.Queries) error {
		v, _, err := readVersion(ctx, q, scope, announcementID, number)
		if err != nil {
			return err
		}
		total, err := q.CountRecipientsForVersion(ctx, store.CountRecipientsForVersionParams{
			VersionID: v.ID, AnnouncementID: announcementID, Status: status,
		})
		if err != nil {
			return err
		}
		rows, err := q.ListRecipientsForVersion(ctx, store.ListRecipientsForVersionParams{
			DueDate: v.DueDate, BusinessDate: pgDate(ptr(s.businessDate())), VersionID: v.ID, AnnouncementID: announcementID,
			Status: status, RowLimit: limit, RowOffset: offset,
		})
		if err != nil {
			return err
		}
		out = RecipientList{Items: make([]RecipientRow, len(rows)), Total: int(total)}
		for i, r := range rows {
			out.Items[i] = RecipientRow{
				EmployeeID: r.EmployeeID, EmployeeNumber: r.EmployeeNumber, FullName: r.FullName,
				EmployeeStatus: r.EmployeeStatus, AcknowledgedAt: unsetTime(r.AcknowledgedAt), Overdue: r.Overdue,
			}
		}
		return nil
	})
	return out, err
}

func ptr[T any](v T) *T { return &v }
