// Package privacynotice is the privacy-notice feature module: the versions of the notice that tells employees how
// HRIS uses their personal data, the review chain before a version is published, and (in later files) the
// publication jobs (docs/modules/privacy-notice/). The reader that attendance calls lives in
// platform/privacynotice; the acknowledgement lives in platform/privacynotice and modules/me. This file holds the
// service shell and the draft writes and reads: create, edit, delete, get, and list.
package privacynotice

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Error codes of api.md → Error codes that this file raises.
const (
	codeNotDraft         = "NOT_DRAFT"
	codeAlreadySubmitted = "ALREADY_SUBMITTED"
)

const (
	pgForeignKeyViolation = "23503"
	// pgRestrictViolation is the SQLSTATE of an ON DELETE RESTRICT key; NO ACTION gives 23503.
	pgRestrictViolation = "23001"

	maxTitleLength = 200
	maxBodyLength  = 20000
	defaultTake    = 25
	maxTake        = 500

	// The list kinds that a version references (data.md → Audience and category tables).
	kindEmployeeType = "employee_type"
	kindCategory     = "privacy_change_category"
)

// Service is the data-access and business layer of the module (ADR 0031 §4). A function that makes two or more
// writes runs in one transaction (D03); a read uses the pool.
type Service struct {
	pool     *pgxpool.Pool
	log      *slog.Logger
	activity *activity.Writer
	// now is the clock and zone the business zone (BUSINESS_TIME_ZONE); a test fixes the clock (WithClock).
	now  func() time.Time
	zone *time.Location
	// settings reads the Settings parameters; jobs inserts River jobs with InsertTx (nil: no job); pusher adds a push
	// job to each notification (nil: the rows only).
	settings *settings.Reader
	jobs     *river.Client[pgx.Tx]
	pusher   *notify.Pusher
}

// defaultBusinessZone is the zone of platform/config when the variable is not set.
const defaultBusinessZone = "Asia/Jakarta"

// NewService returns the Service on the pool with the real clock, the default business zone, a Settings reader of its
// own, and no job client or pusher. WithClock, WithSettings, WithJobs, and WithPusher change them.
func NewService(pool *pgxpool.Pool, log *slog.Logger) *Service {
	s := &Service{pool: pool, log: log, activity: activity.New(pool, log), now: time.Now, settings: settings.NewReader()}
	return s.WithClock(time.Now, defaultBusinessZone)
}

// WithClock sets the clock and the IANA name of the business zone. An unknown zone falls back to UTC.
func (s *Service) WithClock(now func() time.Time, zoneName string) *Service {
	s.now = now
	zone, err := time.LoadLocation(zoneName)
	if err != nil {
		zone = time.UTC
	}
	s.zone = zone
	return s
}

// WithSettings sets the Settings reader. The process shares one reader for its cache.
func (s *Service) WithSettings(r *settings.Reader) *Service {
	s.settings = r
	return s
}

// WithJobs sets the River client that inserts the jobs of a submit and a decision in the transaction of the
// change (J02). A nil client inserts none.
func (s *Service) WithJobs(c *river.Client[pgx.Tx]) *Service {
	s.jobs = c
	return s
}

// WithPusher sets the pusher that adds a push job to each notification. A nil pusher writes the rows only.
func (s *Service) WithPusher(p *notify.Pusher) *Service {
	s.pusher = p
	return s
}

// businessToday is the business date in the business zone, as a UTC midnight.
func (s *Service) businessToday() time.Time {
	y, m, d := s.now().In(s.zone).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Ref names a row of a reference: a company, an employee type, or a change category. Code is set for a category only.
type Ref struct {
	ID   string
	Code string
	Name string
}

// Version is one notice version with its audience and categories (api.md endpoint 3, without the review data that
// later tasks add).
type Version struct {
	ID              string
	VersionNo       *int
	Title           string
	Body            string
	Status          string
	SubmitRound     int
	Material        *bool
	ContentHash     *string
	AuthorAccountID string
	SubmittedAt     *time.Time
	PublishedAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Companies       []Ref
	EmployeeTypes   []Ref
	Categories      []Ref
}

// VersionSummary is one row of the list (api.md endpoint 1). CurrentStep is the step that waits now (IN_REVIEW only).
// AckCount counts the acknowledgements of the version. AudienceCount is set for a published version only.
type VersionSummary struct {
	ID            string
	VersionNo     *int
	Title         string
	Status        string
	Material      *bool
	PublishedAt   *time.Time
	CreatedAt     time.Time
	Companies     []Ref
	CurrentStep   *int
	AckCount      int
	AudienceCount *int
}

// CreateVersionInput is the body of a create (api.md endpoint 2). EmployeeTypeIDs may be empty: the version then
// binds every employee type of its companies. CategoryIDs may be empty while the version is a draft; the submit
// needs one (BR6).
type CreateVersionInput struct {
	Title           string
	Body            string
	CompanyIDs      []string
	EmployeeTypeIDs []string
	CategoryIDs     []string
}

// UpdateVersionInput is a patch (api.md endpoint 4). A nil field stays as it is. A non-nil slice replaces the
// audience or the categories; an empty non-nil slice clears employee types or categories. Companies cannot be empty.
type UpdateVersionInput struct {
	Title           *string
	Body            *string
	CompanyIDs      []string
	EmployeeTypeIDs []string
	CategoryIDs     []string
}

// ListVersionsInput is the query of a list (api.md endpoint 1). Page and Take default to 1 and 25. WaitingMe is the
// `waiting_me` tab: only the versions whose current step the account may decide.
type ListVersionsInput struct {
	Search    string
	Status    *string
	CompanyID *string
	WaitingMe bool
	Page      int
	Take      int
}

// VersionList is one page of versions. WaitingMe is `counts.waiting_me`: the versions of the scope that wait for the
// account, whatever the filters.
type VersionList struct {
	Items     []VersionSummary
	Total     int
	Page      int
	Take      int
	WaitingMe int
}

// CreateVersion adds a DRAFT with its audience and categories (BR1, BR2, BR8). Every company of the audience must be
// in the access list of the actor, otherwise 404 and nothing is written (BR18, P-AC11). The version has no number and
// no hash until the first submit.
func (s *Service) CreateVersion(ctx context.Context, in CreateVersionInput) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	title, err := cleanTitle(in.Title)
	if err != nil {
		return Version{}, err
	}
	if err := checkBody(in.Body); err != nil {
		return Version{}, err
	}
	companies := unique(in.CompanyIDs)
	if len(companies) == 0 {
		return Version{}, httpx.Validation("Pilih paling sedikit satu perusahaan", nil)
	}
	types, categories := unique(in.EmployeeTypeIDs), unique(in.CategoryIDs)

	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Version{}, err
	}
	if err := allowCompanies(scope, companies); err != nil {
		return Version{}, err
	}

	var out Version
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := checkReferences(ctx, q, companies, types, categories); err != nil {
			return err
		}
		id, err := q.InsertVersion(ctx, store.InsertVersionParams{Title: title, Body: in.Body, AuthorAccountID: user.ID})
		if err != nil {
			return err
		}
		if err := writeAudience(ctx, q, id, companies, types, categories); err != nil {
			return err
		}
		if out, err = readVersion(ctx, q, id); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Create, fmt.Sprintf("Privacy notice draft %s created", id))
	})
	return out, err
}

// UpdateVersion edits a DRAFT (api.md endpoint 4). The write is a conditional update `WHERE status = 'DRAFT'` (D12,
// BR2): a version that is in review or published, or that a submit took first, answers 409 NOT_DRAFT and nothing
// changes. The update holds the row until the commit, so the audience rows change only while the version is a draft.
func (s *Service) UpdateVersion(ctx context.Context, id string, in UpdateVersionInput) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	var title, body *string
	if in.Title != nil {
		cleaned, err := cleanTitle(*in.Title)
		if err != nil {
			return Version{}, err
		}
		title = &cleaned
	}
	if in.Body != nil {
		if err := checkBody(*in.Body); err != nil {
			return Version{}, err
		}
		body = in.Body
	}
	var companies, types, categories []string
	if in.CompanyIDs != nil {
		if companies = unique(in.CompanyIDs); len(companies) == 0 {
			return Version{}, httpx.Validation("Pilih paling sedikit satu perusahaan", nil)
		}
	}
	if in.EmployeeTypeIDs != nil {
		types = unique(in.EmployeeTypeIDs)
	}
	if in.CategoryIDs != nil {
		categories = unique(in.CategoryIDs)
	}

	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Version{}, err
	}
	// A version outside the scope is a 404 before any status answer, so the status does not leak (BR18).
	if err := requireVisible(ctx, store.New(s.pool), scope, id); err != nil {
		return Version{}, err
	}
	if companies != nil {
		if err := allowCompanies(scope, companies); err != nil {
			return Version{}, err
		}
	}

	var out Version
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.UpdateDraftVersion(ctx, store.UpdateDraftVersionParams{ID: id, Title: db.TextFromPtr(title), Body: db.TextFromPtr(body)}); err != nil {
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			return s.notDraftOrMissing(ctx, q, id)
		}
		// The row is locked now. Check the scope again against the audience that holds under the lock.
		if err := requireVisible(ctx, q, scope, id); err != nil {
			return err
		}
		if err := checkReferences(ctx, q, companies, types, categories); err != nil {
			return err
		}
		if companies != nil {
			if err := q.DeleteVersionCompanies(ctx, id); err != nil {
				return err
			}
			if err := q.InsertVersionCompanies(ctx, store.InsertVersionCompaniesParams{VersionID: id, CompanyIds: companies}); err != nil {
				return err
			}
		}
		if types != nil {
			if err := q.DeleteVersionEmployeeTypes(ctx, id); err != nil {
				return err
			}
			if err := insertTypes(ctx, q, id, types); err != nil {
				return err
			}
		}
		if categories != nil {
			if err := q.DeleteVersionCategories(ctx, id); err != nil {
				return err
			}
			if err := insertCategories(ctx, q, id, categories); err != nil {
				return err
			}
		}
		// The new audience must stay inside the scope too: a patch cannot move the version out of it.
		if err := requireVisible(ctx, q, scope, id); err != nil {
			return err
		}
		var err error
		if out, err = readVersion(ctx, q, id); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update, fmt.Sprintf("Privacy notice draft %s updated (%s)", id, changedFields(in)))
	})
	return out, err
}

// DeleteVersion removes a draft that was never submitted, with its audience rows (api.md endpoint 5, D11). A version
// in review or published answers 409 NOT_DRAFT. A draft that has a number, or a step row, answers 409
// ALREADY_SUBMITTED: its history stays. This is the only delete of the module.
func (s *Service) DeleteVersion(ctx context.Context, id string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return err
	}
	if err := requireVisible(ctx, store.New(s.pool), scope, id); err != nil {
		return err
	}
	return db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		row, err := q.LockVersionForUpdate(ctx, id)
		if isNoRows(err) {
			return notFoundVersion()
		}
		if err != nil {
			return err
		}
		if err := requireVisible(ctx, q, scope, id); err != nil {
			return err
		}
		if row.Status != store.PrivacyNoticeStatusDRAFT {
			return notDraft()
		}
		if row.VersionNo.Valid {
			return alreadySubmitted()
		}
		if err := q.DeleteVersionCompanies(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteVersionEmployeeTypes(ctx, id); err != nil {
			return err
		}
		if err := q.DeleteVersionCategories(ctx, id); err != nil {
			return err
		}
		n, err := q.DeleteVersion(ctx, id)
		if code := db.ErrorCode(err); code == pgForeignKeyViolation || code == pgRestrictViolation {
			return alreadySubmitted() // a step row exists: the RESTRICT key refuses the delete (D11)
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return notDraft()
		}
		return s.activity.LogTx(ctx, tx, activity.Delete, fmt.Sprintf("Privacy notice draft %s deleted", id))
	})
}

// GetVersion returns one version with its audience and categories. A version whose audience holds a company outside
// the access list answers 404 (BR18, P-AC11).
func (s *Service) GetVersion(ctx context.Context, id string) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Version{}, err
	}
	q := store.New(s.pool)
	v, err := readVersion(ctx, q, id)
	if err != nil {
		return Version{}, err
	}
	if !allowsAll(scope, v.Companies) {
		return Version{}, notFoundVersion()
	}
	return v, nil
}

// ListVersions returns one page of the versions whose whole audience is in the actor's access list, newest first
// (api.md endpoint 1, BR18). A version with a company outside the list is left out, also when a filter names the company.
func (s *Service) ListVersions(ctx context.Context, in ListVersionsInput) (VersionList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return VersionList{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return VersionList{}, err
	}
	page, take := in.Page, in.Take
	if page < 1 {
		page = 1
	}
	if take < 1 {
		take = defaultTake
	}
	if take > maxTake {
		take = maxTake
	}
	scopeIDs := scope.IDs
	if scopeIDs == nil {
		scopeIDs = []string{}
	}
	var status store.NullPrivacyNoticeStatus
	if in.Status != nil {
		status = store.NullPrivacyNoticeStatus{PrivacyNoticeStatus: store.PrivacyNoticeStatus(*in.Status), Valid: true}
	}
	search := db.SubstringSearchText(strings.TrimSpace(in.Search))
	q := store.New(s.pool)
	held := heldReviewKeys(user)

	total, err := q.CountVersions(ctx, store.CountVersionsParams{
		ScopeAll: scope.All, ScopeCompanyIds: scopeIDs, Status: status, CompanyID: db.TextFromPtr(in.CompanyID), Search: search,
		WaitingOnly: in.WaitingMe, AccountID: user.ID, HeldKeys: held,
	})
	if err != nil {
		return VersionList{}, err
	}
	waiting, err := q.CountWaitingForAccount(ctx, store.CountWaitingForAccountParams{
		AccountID: user.ID, ScopeAll: scope.All, ScopeCompanyIds: scopeIDs, HeldKeys: held,
	})
	if err != nil {
		return VersionList{}, err
	}
	rows, err := q.ListVersions(ctx, store.ListVersionsParams{
		ScopeAll: scope.All, ScopeCompanyIds: scopeIDs, Status: status, CompanyID: db.TextFromPtr(in.CompanyID), Search: search,
		WaitingOnly: in.WaitingMe, AccountID: user.ID, HeldKeys: held,
		PageOffset: int32((page - 1) * take), PageSize: int32(take), //nolint:gosec // the list window is capped by httpx.MaxListWindow
	})
	if err != nil {
		return VersionList{}, err
	}
	versionIDs := make([]string, len(rows))
	for i, r := range rows {
		versionIDs[i] = r.ID
	}
	companyRows, err := q.ListAudienceCompanies(ctx, versionIDs)
	if err != nil {
		return VersionList{}, err
	}
	companies := map[string][]Ref{}
	for _, c := range companyRows {
		companies[c.VersionID] = append(companies[c.VersionID], Ref{ID: c.CompanyID, Name: c.CompanyName})
	}
	items := make([]VersionSummary, len(rows))
	for i, r := range rows {
		items[i] = VersionSummary{
			ID: r.ID, VersionNo: intPtr(r.VersionNo), Title: r.Title, Status: string(r.Status), Material: boolPtr(r.Material),
			PublishedAt: timePtr(r.PublishedAt), CreatedAt: r.CreatedAt.Time.UTC(), Companies: companies[r.ID],
		}
		if items[i].Companies == nil {
			items[i].Companies = []Ref{}
		}
	}
	if err := s.addListFigures(ctx, q, items); err != nil {
		return VersionList{}, err
	}
	return VersionList{Items: items, Total: int(total), Page: page, Take: take, WaitingMe: int(waiting)}, nil
}

// notDraftOrMissing answers a conditional update that matched no row: 404 when the version does not exist, 409
// NOT_DRAFT when it exists in another status.
func (s *Service) notDraftOrMissing(ctx context.Context, q *store.Queries, id string) error {
	row, err := q.GetVersionRow(ctx, id)
	if isNoRows(err) {
		return notFoundVersion()
	}
	if err != nil {
		return err
	}
	if row.Status != store.PrivacyNoticeStatusDRAFT {
		return notDraft()
	}
	return fmt.Errorf("privacynotice: the conditional update of draft %s matched no row", id)
}

// readVersion reads one version with its audience and categories, on the pool or a transaction. It returns 404 when
// the version does not exist. It applies no scope: the caller does.
func readVersion(ctx context.Context, q *store.Queries, id string) (Version, error) {
	row, err := q.GetVersionRow(ctx, id)
	if isNoRows(err) {
		return Version{}, notFoundVersion()
	}
	if err != nil {
		return Version{}, err
	}
	v := Version{
		ID: row.ID, VersionNo: intPtr(row.VersionNo), Title: row.Title, Body: row.Body, Status: string(row.Status),
		SubmitRound: int(row.SubmitRound), Material: boolPtr(row.Material), ContentHash: db.PtrFromText(row.ContentHash),
		AuthorAccountID: row.AuthorAccountID, SubmittedAt: timePtr(row.SubmittedAt), PublishedAt: timePtr(row.PublishedAt),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		Companies: []Ref{}, EmployeeTypes: []Ref{}, Categories: []Ref{},
	}
	one := []string{id}
	companies, err := q.ListAudienceCompanies(ctx, one)
	if err != nil {
		return Version{}, err
	}
	for _, c := range companies {
		v.Companies = append(v.Companies, Ref{ID: c.CompanyID, Name: c.CompanyName})
	}
	types, err := q.ListAudienceEmployeeTypes(ctx, one)
	if err != nil {
		return Version{}, err
	}
	for _, t := range types {
		v.EmployeeTypes = append(v.EmployeeTypes, Ref{ID: t.EmployeeTypeID, Name: t.TypeName})
	}
	categories, err := q.ListVersionCategoryRows(ctx, one)
	if err != nil {
		return Version{}, err
	}
	for _, c := range categories {
		v.Categories = append(v.Categories, Ref{ID: c.CategoryID, Code: c.CategoryCode, Name: c.CategoryName})
	}
	return v, nil
}

// requireVisible answers 404 when the version does not exist or its audience holds a company outside the scope.
func requireVisible(ctx context.Context, q *store.Queries, scope rbac.Scope, id string) error {
	companies, err := q.ListAudienceCompanies(ctx, []string{id})
	if err != nil {
		return err
	}
	refs := make([]Ref, len(companies))
	for i, c := range companies {
		refs[i] = Ref{ID: c.CompanyID}
	}
	if len(refs) == 0 {
		// BR8: an audience has at least one company, so an empty list is not "all companies". A version with no
		// audience row belongs to no company, and no company access list covers it: only the all scope
		// (`company:access:all`) may see it. Any other actor gets 404 (BR18, S05).
		if _, err := q.GetVersionRow(ctx, id); err != nil {
			if isNoRows(err) {
				return notFoundVersion()
			}
			return err
		}
	}
	if !allowsAll(scope, refs) {
		return notFoundVersion()
	}
	return nil
}

// allowsAll reports whether every company of the audience is in the scope. BR8: an audience has at least one
// company, so an empty list is not "all companies"; no access list covers it, and only the all scope allows it.
func allowsAll(scope rbac.Scope, companies []Ref) bool {
	if len(companies) == 0 {
		return scope.All
	}
	for _, c := range companies {
		if !scope.Allows(c.ID) {
			return false
		}
	}
	return true
}

// allowCompanies answers 404 when a company is outside the scope (BR8, BR18).
func allowCompanies(scope rbac.Scope, companyIDs []string) error {
	for _, id := range companyIDs {
		if !scope.Allows(id) {
			return notFoundCompany()
		}
	}
	return nil
}

// checkReferences checks, in the transaction, that every company exists (404) and that every employee type and
// category is an active item of its list kind (422). A nil slice is not checked.
func checkReferences(ctx context.Context, q *store.Queries, companies, types, categories []string) error {
	if companies != nil {
		rows, err := q.ListCompaniesByIDs(ctx, companies)
		if err != nil {
			return err
		}
		if len(rows) != len(companies) {
			return notFoundCompany()
		}
	}
	for _, check := range []struct {
		kind    string
		ids     []string
		message string
	}{
		{kindEmployeeType, types, "Tipe karyawan tidak valid atau tidak aktif"},
		{kindCategory, categories, "Kategori perubahan tidak valid atau tidak aktif"},
	} {
		if len(check.ids) == 0 {
			continue
		}
		n, err := q.CountActiveListItems(ctx, store.CountActiveListItemsParams{Kind: check.kind, Ids: check.ids})
		if err != nil {
			return err
		}
		if int(n) != len(check.ids) {
			return httpx.Validation(check.message, nil)
		}
	}
	return nil
}

func writeAudience(ctx context.Context, q *store.Queries, id string, companies, types, categories []string) error {
	if err := q.InsertVersionCompanies(ctx, store.InsertVersionCompaniesParams{VersionID: id, CompanyIds: companies}); err != nil {
		return err
	}
	if err := insertTypes(ctx, q, id, types); err != nil {
		return err
	}
	return insertCategories(ctx, q, id, categories)
}

func insertTypes(ctx context.Context, q *store.Queries, id string, types []string) error {
	if len(types) == 0 {
		return nil
	}
	return q.InsertVersionEmployeeTypes(ctx, store.InsertVersionEmployeeTypesParams{VersionID: id, EmployeeTypeIds: types})
}

func insertCategories(ctx context.Context, q *store.Queries, id string, categories []string) error {
	if len(categories) == 0 {
		return nil
	}
	return q.InsertVersionCategories(ctx, store.InsertVersionCategoriesParams{VersionID: id, CategoryIds: categories})
}

// cleanTitle trims the title and checks its length (BR20). A title with a NUL byte is refused.
func cleanTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if n := utf8.RuneCountInString(title); n < 1 || n > maxTitleLength || !utf8.ValidString(title) || strings.ContainsRune(title, 0) {
		return "", httpx.Validation("Judul harus 1 sampai 200 karakter", nil)
	}
	return title, nil
}

// checkBody checks the body of a version (BR20). The body is plain text and is stored as sent: the check never
// changes it, so the stored text is the text that the hash covers at the submit.
func checkBody(body string) error {
	if !utf8.ValidString(body) || strings.ContainsRune(body, 0) {
		return httpx.Validation("Isi aviso tidak boleh memuat karakter kontrol NUL", nil)
	}
	if strings.TrimSpace(body) == "" {
		return httpx.Validation("Isi aviso wajib diisi", nil)
	}
	if utf8.RuneCountInString(body) > maxBodyLength {
		return httpx.Validation("Isi aviso paling banyak 20.000 karakter", nil)
	}
	return nil
}

// changedFields lists the fields of a patch for the activity line. It names no value: the text is not a log field.
func changedFields(in UpdateVersionInput) string {
	var fields []string
	if in.Title != nil {
		fields = append(fields, "title")
	}
	if in.Body != nil {
		fields = append(fields, "body")
	}
	if in.CompanyIDs != nil {
		fields = append(fields, "companies")
	}
	if in.EmployeeTypeIDs != nil {
		fields = append(fields, "employee types")
	}
	if in.CategoryIDs != nil {
		fields = append(fields, "categories")
	}
	if len(fields) == 0 {
		return "no field"
	}
	return "fields: " + strings.Join(fields, ", ")
}

// unique drops repeated ids and keeps the first order. It returns a non-nil slice for a non-nil input, so a caller
// can tell "not sent" (nil) from "sent empty".
func unique(ids []string) []string {
	if ids == nil {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// requestUser is the request user that authenticate named in the context.
func requestUser(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, httpx.Unauthorized("", "")
	}
	return user, nil
}

func notFoundVersion() *httpx.AppError { return httpx.NotFound("Versi aviso tidak ditemukan", "") }

func notFoundCompany() *httpx.AppError { return httpx.NotFound("Perusahaan tidak ditemukan", "") }

func notDraft() *httpx.AppError {
	return httpx.Conflict("Versi ini bukan draf dan tidak dapat diubah", codeNotDraft, nil)
}

func alreadySubmitted() *httpx.AppError {
	return httpx.Conflict("Versi yang sudah pernah diajukan tidak dapat dihapus", codeAlreadySubmitted, nil)
}

func isNoRows(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

func intPtr(v pgtype.Int4) *int {
	if !v.Valid {
		return nil
	}
	n := int(v.Int32)
	return &n
}

func boolPtr(v pgtype.Bool) *bool {
	if !v.Valid {
		return nil
	}
	return &v.Bool
}

func timePtr(v pgtype.Timestamptz) *time.Time {
	if !v.Valid {
		return nil
	}
	t := v.Time.UTC()
	return &t
}
