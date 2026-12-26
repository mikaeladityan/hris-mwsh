package leave

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/leave/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

// The reference list kind of the leave types, and the operations of leave_commands (the CHECK of migration 00047).
const (
	leaveTypeKind = "leave_type"

	cmdTypeCreate     = "TYPE_CREATE"
	cmdTypeUpdate     = "TYPE_UPDATE"
	cmdTypeActivate   = "TYPE_ACTIVATE"
	cmdTypeDeactivate = "TYPE_DEACTIVATE"

	genderFemale = "FEMALE"

	// maxTypePage bounds the page number, so the offset fits the int32 of the query.
	maxTypePage = 100_000
)

// errCommandRaced reports that another transaction stored the same idempotency key first. The caller reads the stored
// result again (D03).
var errCommandRaced = errors.New("leave: the idempotency key was stored by another transaction")

// TypeView is one leave type: the list item and its attributes, with the numbers in force today (BR11). EligibleGender is
// empty for every gender.
type TypeView struct {
	ID                string
	Code              string
	Name              string
	SortOrder         int
	Active            bool
	Deducts           string
	Paid              bool
	DocumentRule      string
	CountBasis        string
	AllowsHalfDay     bool
	ExcusesAttendance bool
	EligibleGender    string
	Limits            TypeNumbers
}

// TypeResult is the answer of a type write. Replayed is true when the key had a stored result (200, not 201).
type TypeResult struct {
	Type     TypeView
	Replayed bool
}

// TypePage is one page of the type list.
type TypePage struct {
	Items []TypeView
	Total int
}

// ListTypesInput is the page of the type list. Active filters when it is set.
type ListTypesInput struct {
	Page   int
	Take   int
	Active *bool
}

// TypeAdmin writes and reads the leave types of Data Master (BR11, BR12). A type is the item of the list `leave_type`
// plus its row in leave_types, written together in one transaction. It owns no request: a request keeps its own copy.
type TypeAdmin struct {
	pool     *pgxpool.Pool
	settings Settings
	activity *activity.Writer
	now      func() time.Time
	loc      *time.Location
}

// NewTypeAdmin returns the type service. A nil clock reads the system time, a nil location is UTC, and a nil log uses
// the default logger.
func NewTypeAdmin(pool *pgxpool.Pool, settings Settings, log *slog.Logger, now func() time.Time, loc *time.Location) *TypeAdmin {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.UTC
	}
	return &TypeAdmin{pool: pool, settings: settings, activity: activity.New(pool, log), now: now, loc: loc}
}

func (a *TypeAdmin) businessDate() time.Time {
	y, m, d := a.now().In(a.loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func invalidType(message string) *httpx.AppError {
	return unprocessable("INVALID_TYPE", message)
}

// requireWriter checks the access to all companies (data rule 9). A type is one catalog for the deployment, so a
// manager of one company reads it and never writes it. In an act-as session the user is the target, so the scope is the
// scope of the target.
func requireWriter(ctx context.Context) (auth.User, error) {
	user, ok := auth.UserFrom(ctx)
	if !ok {
		return auth.User{}, errors.New("leave: no request user in the context of a type write")
	}
	if !rbac.HasPerm(user, rbac.CompanyAccessAll) {
		return auth.User{}, httpx.Forbidden("Perubahan jenis cuti memerlukan akses ke semua perusahaan", "")
	}
	return user, nil
}

func toTypeView(r store.GetLeaveTypeFullRow) TypeView {
	return TypeView{
		ID: r.ID, Code: r.Code, Name: r.Name, SortOrder: int(r.SortOrder), Active: r.Active, Deducts: r.Deducts, Paid: r.Paid,
		DocumentRule: r.DocumentRule, CountBasis: r.CountBasis, AllowsHalfDay: r.AllowsHalfDay,
		ExcusesAttendance: r.ExcusesAttendance, EligibleGender: r.EligibleGender.String,
	}
}

// view reads one type with the numbers in force today. A missing type is 404.
func (a *TypeAdmin) view(ctx context.Context, d store.DBTX, id string) (TypeView, error) {
	row, err := store.New(d).GetLeaveTypeFull(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return TypeView{}, typeNotFound()
	}
	if err != nil {
		return TypeView{}, fmt.Errorf("leave: get leave type: %w", err)
	}
	out := toTypeView(row)
	limits, err := a.settings.TypeNumbers(ctx, d, id, a.businessDate())
	if err != nil {
		return TypeView{}, fmt.Errorf("leave: read the numbers of type %s: %w", id, err)
	}
	out.Limits = limits
	return out, nil
}

// Get returns one type, active or not, with its attributes and the numbers in force today.
func (a *TypeAdmin) Get(ctx context.Context, id string) (TypeView, error) {
	return a.view(ctx, a.pool, id)
}

// List returns a page of types in list order. Take is 1 to 100.
func (a *TypeAdmin) List(ctx context.Context, in ListTypesInput) (TypePage, error) {
	if in.Page < 1 || in.Page > maxTypePage || in.Take < 1 || in.Take > 100 {
		return TypePage{}, invalidType("Halaman atau jumlah data tidak valid")
	}
	offset := (in.Page - 1) * in.Take // at most 100,000 * 100, which fits int32
	// The page, the total of an empty page, and the numbers read one snapshot, so a type made between two reads cannot give
	// an empty page with a total that counts it (s12-F2).
	tx, err := a.pool.BeginTx(ctx, readOnlyRepeatable)
	if err != nil {
		return TypePage{}, fmt.Errorf("leave: begin the type list read: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	rows, err := store.New(tx).ListLeaveTypes(ctx, store.ListLeaveTypesParams{
		Active: boolValue(in.Active), PageSize: int32(in.Take), PageOffset: int32(offset), //nolint:gosec // the page and the take are bounded above
	})
	if err != nil {
		return TypePage{}, fmt.Errorf("leave: list leave types: %w", err)
	}
	page := TypePage{Items: make([]TypeView, 0, len(rows))}
	if len(rows) == 0 {
		// A page after the last one has no row to carry the total (s35-F2).
		total, err := store.New(tx).CountLeaveTypes(ctx, boolValue(in.Active))
		if err != nil {
			return TypePage{}, fmt.Errorf("leave: count leave types: %w", err)
		}
		page.Total = int(total)
		return page, nil
	}
	ids := make([]string, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	// One batch reads the numbers of every type of the page (D09, s35-F1).
	limits, err := a.settings.TypeNumbersFor(ctx, tx, ids, a.businessDate())
	if err != nil {
		return TypePage{}, fmt.Errorf("leave: read the numbers of the types: %w", err)
	}
	for _, r := range rows {
		page.Total = int(r.Total)
		v := toTypeView(store.GetLeaveTypeFullRow{
			ID: r.ID, Code: r.Code, Name: r.Name, Active: r.Active, SortOrder: r.SortOrder, Deducts: r.Deducts, Paid: r.Paid,
			DocumentRule: r.DocumentRule, CountBasis: r.CountBasis, AllowsHalfDay: r.AllowsHalfDay,
			ExcusesAttendance: r.ExcusesAttendance, EligibleGender: r.EligibleGender,
		})
		v.Limits = limits[r.ID]
		page.Items = append(page.Items, v)
	}
	return page, nil
}

func boolValue(b *bool) pgtype.Bool {
	if b == nil {
		return pgtype.Bool{}
	}
	return pgtype.Bool{Bool: *b, Valid: true}
}

// The accepted values of the attribute columns. They match the CHECK lists of migration 00047 (data.md Enums).
func validDeducts(v string) bool { return v == "NONE" || v == "ANNUAL" || v == "COMPENSATORY" }

func validDocumentRule(v string) bool { return v == "NEVER" || v == "FROM_NTH_DAY" || v == "ALWAYS" }

func validCountBasis(v string) bool { return v == "WORK_DAYS" || v == "CALENDAR_DAYS" }

// referenceError maps a referencelist error to the client error of this module.
func referenceError(err error) error {
	switch {
	case errors.Is(err, referencelist.ErrDuplicateCode):
		return httpx.Conflict("Kode jenis cuti sudah dipakai", "TYPE_CODE_TAKEN", nil)
	case errors.Is(err, referencelist.ErrInvalidCode):
		return invalidType("Kode harus 1 sampai 20 karakter huruf besar, angka, garis bawah, atau tanda hubung")
	case errors.Is(err, referencelist.ErrInvalidName):
		return invalidType("Nama harus 1 sampai 200 karakter")
	case errors.Is(err, referencelist.ErrInvalidSortOrder):
		return invalidType("Urutan harus 0 sampai 9999")
	case errors.Is(err, referencelist.ErrNotFound):
		return typeNotFound()
	}
	return fmt.Errorf("leave: write the type item: %w", err)
}
