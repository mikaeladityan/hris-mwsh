package settings

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/referencelist"
)

const nameMax = 200

// listQuery is the validated paging and filter of a master data or lookup list.
type listQuery struct {
	Page, Take int32
	Search     *string
	Active     *bool
	CompanyID  *string
	Echo       contract.QueryEcho
}

// cleanName trims a name and refuses a blank or an over-long one with a 422 on `path` (the contract
// checks the length before the trim; the trim stays here).
func cleanName(raw, path string) (string, error) {
	name := strings.TrimSpace(raw)
	switch {
	case name == "":
		return "", invalid("too_small", "Nama wajib diisi", path)
	case utf8.RuneCountInString(name) > nameMax:
		return "", invalid("too_big", "Nama maksimal 200 karakter", path)
	}
	return name, nil
}

// maxSortOrder is the upper bound of `sort_order` (the contract and the CHECK of the table).
const maxSortOrder = 9999

// sortOrderArg checks the order against the bound that the contract states and returns it as an int32.
func sortOrderArg(n int) (int32, error) {
	if n < 0 || n > maxSortOrder {
		return 0, invalid("too_big", "Urutan harus antara 0 dan 9999", "sort_order")
	}
	return int32(n), nil
}

// checkTimeZone refuses a name that the IANA database does not know (BR29). The contract checked the
// shape; `Local` and the empty name cannot pass the shape, because it needs one slash.
func checkTimeZone(name string) error {
	if _, err := time.LoadLocation(name); err != nil {
		return invalid("invalid_value", "Zona waktu tidak dikenal", "time_zone")
	}
	return nil
}

func toCompany(c store.Company) contract.ResponseSettingsCompany {
	return contract.ResponseSettingsCompany{
		Active: c.Active, Code: c.Code, CreatedAt: jsontime.Time(c.CreatedAt.Time), Id: c.ID,
		LegalName: c.LegalName, UpdatedAt: jsontime.Time(c.UpdatedAt.Time), UpdatedBy: textPtr(c.UpdatedBy),
	}
}

func toLocation(l store.ListLocationsRow) contract.ResponseSettingsLocation {
	return contract.ResponseSettingsLocation{
		Active: l.Active, Code: l.Code,
		Company:   contract.SettingsCompanyRef{Id: l.CompanyID, Code: l.CompanyCode, Name: l.CompanyName},
		CreatedAt: jsontime.Time(l.CreatedAt.Time), Id: l.ID,
		LocationType: contract.SettingsListItemRef{Id: l.TypeID, Code: l.TypeCode, Name: l.TypeName},
		Name:         l.Name, TimeZone: l.TimeZone, UpdatedAt: jsontime.Time(l.UpdatedAt.Time), UpdatedBy: textPtr(l.UpdatedBy),
	}
}

func toReferenceItem(i store.ReferenceListItem) contract.ResponseSettingsReferenceItem {
	return contract.ResponseSettingsReferenceItem{
		Active: i.Active, Code: i.Code, CreatedAt: jsontime.Time(i.CreatedAt.Time), Id: i.ID, Kind: i.Kind,
		Name: i.Name, SortOrder: int(i.SortOrder), UpdatedAt: jsontime.Time(i.UpdatedAt.Time), UpdatedBy: textPtr(i.UpdatedBy),
	}
}

// ---- Companies ------------------------------------------------------------------------------------

// ListCompanies lists the companies in the company scope of the actor (BR26).
func (s *Service) ListCompanies(ctx context.Context, q listQuery) (contract.ResponseSettingsCompanyList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsCompanyList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsCompanyList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.ListCompanies(ctx, store.ListCompaniesParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, Active: boolArg(q.Active), Search: textArg(q.Search),
		RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsCompanyList{}, fmt.Errorf("list companies: %w", err)
	}
	total, err := queries.CountCompanies(ctx, store.CountCompaniesParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, Active: boolArg(q.Active), Search: textArg(q.Search),
	})
	if err != nil {
		return contract.ResponseSettingsCompanyList{}, fmt.Errorf("count companies: %w", err)
	}
	items := make([]contract.ResponseSettingsCompany, len(rows))
	for i, row := range rows {
		items[i] = toCompany(row)
	}
	return contract.ResponseSettingsCompanyList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}, nil
}

type companyCreate struct {
	Code           string `json:"code"`
	LegalName      string `json:"legal_name"`
	IdempotencyKey string `json:"-"`
}

// CreateCompany creates a company. Only a holder of `company:access:all` may (BR27, AC33).
func (s *Service) CreateCompany(ctx context.Context, in companyCreate) (contract.ResponseSettingsCompany, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsCompany{}, err
	}
	if err := requireAllCompanies(user, "Hanya pemegang akses semua perusahaan yang dapat menambah perusahaan"); err != nil {
		return contract.ResponseSettingsCompany{}, err
	}
	name, err := cleanName(in.LegalName, "legal_name")
	if err != nil {
		return contract.ResponseSettingsCompany{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "company.create", in)
	if err != nil {
		return contract.ResponseSettingsCompany{}, err
	}

	var out contract.ResponseSettingsCompany
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		replay, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if replay != nil {
			row, err := q.GetCompany(ctx, store.GetCompanyParams{ID: replay.resultID, ScopeAll: true, CompanyIds: []string{}})
			if isNoRows(err) {
				return errReplayGone()
			}
			if err != nil {
				return fmt.Errorf("get company: %w", err)
			}
			out = toCompany(row)
			return nil
		}
		id, err := q.InsertCompany(ctx, store.InsertCompanyParams{Code: in.Code, LegalName: name, UpdatedBy: text(actorEmail(user))})
		if isUniqueViolation(err, companyCodeKey) {
			return conflict("Kode perusahaan sudah digunakan")
		}
		if err != nil {
			return fmt.Errorf("insert company: %w", err)
		}
		if err := req.finish(ctx, q, resultCompany, id); err != nil {
			return err
		}
		row, err := q.GetCompany(ctx, store.GetCompanyParams{ID: id, ScopeAll: true, CompanyIds: []string{}})
		if err != nil {
			return fmt.Errorf("get company: %w", err)
		}
		out = toCompany(row)
		return s.logActivityFor(ctx, tx, row.ID, activity.Create, `Perusahaan "`+row.Code+`" dibuat`)
	})
	return out, err
}

type companyUpdate struct {
	LegalName *string
	Active    *bool
}

// UpdateCompany edits the legal name or the active flag of a company in the scope of the actor.
func (s *Service) UpdateCompany(ctx context.Context, id string, in companyUpdate) (contract.ResponseSettingsCompany, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsCompany{}, err
	}
	var name *string
	if in.LegalName != nil {
		cleaned, err := cleanName(*in.LegalName, "legal_name")
		if err != nil {
			return contract.ResponseSettingsCompany{}, err
		}
		name = &cleaned
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsCompany{}, err
	}

	var out contract.ResponseSettingsCompany
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		n, err := q.UpdateCompany(ctx, store.UpdateCompanyParams{
			ID: id, ScopeAll: scope.all, CompanyIds: scope.ids,
			LegalName: textArg(name), Active: boolArg(in.Active), UpdatedBy: text(actorEmail(user)),
		})
		if err != nil {
			return fmt.Errorf("update company: %w", err)
		}
		if n == 0 {
			return notFound("Perusahaan tidak ditemukan")
		}
		row, err := q.GetCompany(ctx, store.GetCompanyParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
		if err != nil {
			return fmt.Errorf("get company: %w", err)
		}
		out = toCompany(row)
		return s.logActivityFor(ctx, tx, row.ID, activity.Update, `Perusahaan "`+row.Code+`" diubah`)
	})
	return out, err
}

// DeleteCompany deletes a company that nothing uses. A used company answers 409 (BR31, BR27).
func (s *Service) DeleteCompany(ctx context.Context, id string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	if err := requireAllCompanies(user, "Hanya pemegang akses semua perusahaan yang dapat menghapus perusahaan"); err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		row, err := q.GetCompany(ctx, store.GetCompanyParams{ID: id, ScopeAll: true, CompanyIds: []string{}})
		if isNoRows(err) {
			return notFound("Perusahaan tidak ditemukan")
		}
		if err != nil {
			return fmt.Errorf("get company: %w", err)
		}
		n, err := q.DeleteCompany(ctx, id)
		if isReferencedViolation(err) {
			return conflict("Perusahaan sedang digunakan dan tidak dapat dihapus; nonaktifkan perusahaan ini")
		}
		if err != nil {
			return fmt.Errorf("delete company: %w", err)
		}
		if n == 0 {
			return notFound("Perusahaan tidak ditemukan")
		}
		return s.logActivityFor(ctx, tx, row.ID, activity.Delete, `Perusahaan "`+row.Code+`" dihapus`)
	})
}

// ---- Locations ------------------------------------------------------------------------------------

// ListLocations lists the locations of the companies in the scope of the actor (BR26).
func (s *Service) ListLocations(ctx context.Context, q listQuery) (contract.ResponseSettingsLocationList, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsLocationList{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsLocationList{}, err
	}
	queries := store.New(s.pool)
	rows, err := queries.ListLocations(ctx, store.ListLocationsParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, CompanyID: textArg(q.CompanyID), Active: boolArg(q.Active),
		Search: textArg(q.Search), RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsLocationList{}, fmt.Errorf("list locations: %w", err)
	}
	total, err := queries.CountLocations(ctx, store.CountLocationsParams{
		ScopeAll: scope.all, CompanyIds: scope.ids, CompanyID: textArg(q.CompanyID), Active: boolArg(q.Active), Search: textArg(q.Search),
	})
	if err != nil {
		return contract.ResponseSettingsLocationList{}, fmt.Errorf("count locations: %w", err)
	}
	items := make([]contract.ResponseSettingsLocation, len(rows))
	for i, row := range rows {
		items[i] = toLocation(row)
	}
	return contract.ResponseSettingsLocationList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}, nil
}

type locationCreate struct {
	CompanyID      string `json:"company_id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	LocationTypeID string `json:"location_type_id"`
	TimeZone       string `json:"time_zone"`
	IdempotencyKey string `json:"-"`
}

// kindLocationType is the reference list kind that a location type names (BR29).
const kindLocationType = "location_type"

// requireActiveItem answers 422 on `path` unless the item exists in its kind and is active.
func requireActiveItem(ctx context.Context, q *store.Queries, kind, id, path string) error {
	found, err := q.ActiveReferenceItemExists(ctx, store.ActiveReferenceItemExistsParams{Kind: kind, ID: id})
	if err != nil {
		return fmt.Errorf("check reference item: %w", err)
	}
	if !found {
		return invalid("invalid_value", "Pilihan tidak ditemukan atau tidak aktif", path)
	}
	return nil
}

func getLocation(ctx context.Context, q *store.Queries, id string, scope companyScope) (store.ListLocationsRow, error) {
	row, err := q.GetLocation(ctx, store.GetLocationParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
	if isNoRows(err) {
		return store.ListLocationsRow{}, notFound("Lokasi tidak ditemukan")
	}
	if err != nil {
		return store.ListLocationsRow{}, fmt.Errorf("get location: %w", err)
	}
	return store.ListLocationsRow(row), nil
}

// CreateLocation creates a location of a company in the scope of the actor (BR29, BR26).
func (s *Service) CreateLocation(ctx context.Context, in locationCreate) (contract.ResponseSettingsLocation, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}
	name, err := cleanName(in.Name, "name")
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}
	if err := checkTimeZone(in.TimeZone); err != nil {
		return contract.ResponseSettingsLocation{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "location.create", in)
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}

	var out contract.ResponseSettingsLocation
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		replay, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if replay != nil {
			row, err := getLocation(ctx, q, replay.resultID, scope)
			if err != nil {
				return errReplayGone()
			}
			out = toLocation(row)
			return nil
		}
		if _, err := q.GetCompany(ctx, store.GetCompanyParams{ID: in.CompanyID, ScopeAll: scope.all, CompanyIds: scope.ids}); isNoRows(err) {
			return notFound("Perusahaan tidak ditemukan")
		} else if err != nil {
			return fmt.Errorf("get company: %w", err)
		}
		if err := requireActiveItem(ctx, q, kindLocationType, in.LocationTypeID, "location_type_id"); err != nil {
			return err
		}
		id, err := q.InsertLocation(ctx, store.InsertLocationParams{
			CompanyID: in.CompanyID, Code: in.Code, Name: name, LocationTypeID: in.LocationTypeID,
			TimeZone: in.TimeZone, UpdatedBy: text(actorEmail(user)),
		})
		if isUniqueViolation(err, locationCodeKey) {
			return conflict("Kode lokasi sudah digunakan di perusahaan ini")
		}
		if err != nil {
			return fmt.Errorf("insert location: %w", err)
		}
		if err := req.finish(ctx, q, resultLocation, id); err != nil {
			return err
		}
		row, err := getLocation(ctx, q, id, scope)
		if err != nil {
			return err
		}
		out = toLocation(row)
		return s.logActivityFor(ctx, tx, row.CompanyID, activity.Create, `Lokasi "`+row.Code+`" dibuat`)
	})
	return out, err
}

type locationUpdate struct {
	Name           *string
	LocationTypeID *string
	TimeZone       *string
	Active         *bool
}

// UpdateLocation edits a location of a company in the scope of the actor. The code never changes.
func (s *Service) UpdateLocation(ctx context.Context, id string, in locationUpdate) (contract.ResponseSettingsLocation, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}
	var name *string
	if in.Name != nil {
		cleaned, err := cleanName(*in.Name, "name")
		if err != nil {
			return contract.ResponseSettingsLocation{}, err
		}
		name = &cleaned
	}
	if in.TimeZone != nil {
		if err := checkTimeZone(*in.TimeZone); err != nil {
			return contract.ResponseSettingsLocation{}, err
		}
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseSettingsLocation{}, err
	}

	var out contract.ResponseSettingsLocation
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		// The row must be visible before the type check, so an outside location answers 404 first.
		if _, err := getLocation(ctx, q, id, scope); err != nil {
			return err
		}
		if in.LocationTypeID != nil {
			if err := requireActiveItem(ctx, q, kindLocationType, *in.LocationTypeID, "location_type_id"); err != nil {
				return err
			}
		}
		n, err := q.UpdateLocation(ctx, store.UpdateLocationParams{
			ID: id, ScopeAll: scope.all, CompanyIds: scope.ids, Name: textArg(name), LocationTypeID: textArg(in.LocationTypeID),
			TimeZone: textArg(in.TimeZone), Active: boolArg(in.Active), UpdatedBy: text(actorEmail(user)),
		})
		if err != nil {
			return fmt.Errorf("update location: %w", err)
		}
		if n == 0 {
			return notFound("Lokasi tidak ditemukan")
		}
		row, err := getLocation(ctx, q, id, scope)
		if err != nil {
			return err
		}
		out = toLocation(row)
		return s.logActivityFor(ctx, tx, row.CompanyID, activity.Update, `Lokasi "`+row.Code+`" diubah`)
	})
	return out, err
}

// DeleteLocation deletes a location that nothing uses. A used location answers 409 (BR31).
func (s *Service) DeleteLocation(ctx context.Context, id string) error {
	user, err := requestUser(ctx)
	if err != nil {
		return err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return err
	}
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		row, err := getLocation(ctx, q, id, scope)
		if err != nil {
			return err
		}
		n, err := q.DeleteLocation(ctx, store.DeleteLocationParams{ID: id, ScopeAll: scope.all, CompanyIds: scope.ids})
		if isReferencedViolation(err) {
			return conflict("Lokasi sedang digunakan dan tidak dapat dihapus; nonaktifkan lokasi ini")
		}
		if err != nil {
			return fmt.Errorf("delete location: %w", err)
		}
		if n == 0 {
			return notFound("Lokasi tidak ditemukan")
		}
		return s.logActivityFor(ctx, tx, row.CompanyID, activity.Delete, `Lokasi "`+row.Code+`" dihapus`)
	})
}

// ---- Reference lists ------------------------------------------------------------------------------

// requireKind answers 404 for a list kind that no module registered.
func requireKind(ctx context.Context, q *store.Queries, kind string) error {
	found, err := q.ReferenceKindExists(ctx, kind)
	if err != nil {
		return fmt.Errorf("check reference kind: %w", err)
	}
	if !found {
		return notFound("Daftar referensi tidak ditemukan")
	}
	return nil
}

// ListReferenceItems lists the items of one list kind. A reference list is global: it has no company.
func (s *Service) ListReferenceItems(ctx context.Context, kind string, q listQuery) (contract.ResponseSettingsReferenceItemList, error) {
	queries := store.New(s.pool)
	if err := requireKind(ctx, queries, kind); err != nil {
		return contract.ResponseSettingsReferenceItemList{}, err
	}
	rows, err := queries.ListReferenceItems(ctx, store.ListReferenceItemsParams{
		Kind: kind, Active: boolArg(q.Active), Search: textArg(q.Search), RowLimit: q.Take, RowOffset: offsetOf(q.Page, q.Take),
	})
	if err != nil {
		return contract.ResponseSettingsReferenceItemList{}, fmt.Errorf("list reference items: %w", err)
	}
	total, err := queries.CountReferenceItems(ctx, store.CountReferenceItemsParams{Kind: kind, Active: boolArg(q.Active), Search: textArg(q.Search)})
	if err != nil {
		return contract.ResponseSettingsReferenceItemList{}, fmt.Errorf("count reference items: %w", err)
	}
	items := make([]contract.ResponseSettingsReferenceItem, len(rows))
	for i, row := range rows {
		items[i] = toReferenceItem(row)
	}
	return contract.ResponseSettingsReferenceItemList{Items: items, Page: int(q.Page), Take: int(q.Take), Total: int(total), Query: q.Echo}, nil
}

type referenceItemCreate struct {
	Code           string `json:"code"`
	Name           string `json:"name"`
	SortOrder      int    `json:"sort_order"`
	IdempotencyKey string `json:"-"`
}

func getReferenceItem(ctx context.Context, q *store.Queries, kind, id string) (store.ReferenceListItem, error) {
	row, err := q.GetReferenceItem(ctx, store.GetReferenceItemParams{Kind: kind, ID: id})
	if isNoRows(err) {
		return store.ReferenceListItem{}, notFound("Item daftar referensi tidak ditemukan")
	}
	if err != nil {
		return store.ReferenceListItem{}, fmt.Errorf("get reference item: %w", err)
	}
	return row, nil
}

// CreateReferenceItem creates an item of a list kind. The code is unique in the kind (BR30).
func (s *Service) CreateReferenceItem(ctx context.Context, kind string, in referenceItemCreate) (contract.ResponseSettingsReferenceItem, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsReferenceItem{}, err
	}
	name, err := cleanName(in.Name, "name")
	if err != nil {
		return contract.ResponseSettingsReferenceItem{}, err
	}
	order, err := sortOrderArg(in.SortOrder)
	if err != nil {
		return contract.ResponseSettingsReferenceItem{}, err
	}
	req, err := newRequest(user.ID, in.IdempotencyKey, "reference_item.create:"+kind, in)
	if err != nil {
		return contract.ResponseSettingsReferenceItem{}, err
	}

	var out contract.ResponseSettingsReferenceItem
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		replay, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if replay != nil {
			row, err := getReferenceItem(ctx, q, kind, replay.resultID)
			if err != nil {
				return errReplayGone()
			}
			out = toReferenceItem(row)
			return nil
		}
		if err := requireWritableKind(ctx, q, kind); err != nil {
			return err
		}
		item, err := referencelist.Create(ctx, tx, referencelist.NewItem{
			Kind: kind, Code: in.Code, Name: name, SortOrder: int(order),
		}, actorEmail(user))
		if err != nil {
			return referenceListError(err)
		}
		if err := req.finish(ctx, q, resultReferenceItem, item.ID); err != nil {
			return err
		}
		row, err := getReferenceItem(ctx, q, kind, item.ID)
		if err != nil {
			return err
		}
		out = toReferenceItem(row)
		return s.logActivity(ctx, tx, activity.Create, `Item daftar referensi `+kind+` "`+row.Code+`" dibuat`)
	})
	return out, err
}

type referenceItemUpdate struct {
	Name      *string
	SortOrder *int
	Active    *bool
}

// UpdateReferenceItem edits the name, the order, or the active flag of an item. The code never changes.
func (s *Service) UpdateReferenceItem(ctx context.Context, kind, id string, in referenceItemUpdate) (contract.ResponseSettingsReferenceItem, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseSettingsReferenceItem{}, err
	}
	var name *string
	if in.Name != nil {
		cleaned, err := cleanName(*in.Name, "name")
		if err != nil {
			return contract.ResponseSettingsReferenceItem{}, err
		}
		name = &cleaned
	}
	if in.SortOrder != nil {
		if _, err := sortOrderArg(*in.SortOrder); err != nil {
			return contract.ResponseSettingsReferenceItem{}, err
		}
	}

	var out contract.ResponseSettingsReferenceItem
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if err := requireWritableKind(ctx, q, kind); err != nil {
			return err
		}
		actor := actorEmail(user)
		// The change comes first: an empty change still answers 404 for a missing item.
		if _, err := referencelist.Update(ctx, tx, kind, id, referencelist.Change{Name: name, SortOrder: in.SortOrder}, actor); err != nil {
			return referenceListError(err)
		}
		if in.Active != nil {
			if err := setReferenceItemActive(ctx, tx, kind, id, *in.Active, actor); err != nil {
				return referenceListError(err)
			}
		}
		row, err := getReferenceItem(ctx, q, kind, id)
		if err != nil {
			return err
		}
		out = toReferenceItem(row)
		return s.logActivity(ctx, tx, activity.Update, `Item daftar referensi `+kind+` "`+row.Code+`" diubah`)
	})
	return out, err
}

// setReferenceItemActive activates or deactivates an item through the shared writer.
func setReferenceItemActive(ctx context.Context, tx pgx.Tx, kind, id string, active bool, actor string) error {
	var err error
	if active {
		_, err = referencelist.Activate(ctx, tx, kind, id, actor)
	} else {
		_, err = referencelist.Deactivate(ctx, tx, kind, id, actor)
	}
	return err
}

// DeleteReferenceItem deletes an item that nothing uses. A used item answers 409 (BR31). A managed kind answers 409.
func (s *Service) DeleteReferenceItem(ctx context.Context, kind, id string) error {
	return s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		if err := requireWritableKind(ctx, q, kind); err != nil {
			return err
		}
		row, err := getReferenceItem(ctx, q, kind, id)
		if err != nil {
			return err
		}
		n, err := q.DeleteReferenceItem(ctx, store.DeleteReferenceItemParams{Kind: kind, ID: id})
		if isReferencedViolation(err) {
			return conflict("Item sedang digunakan dan tidak dapat dihapus; nonaktifkan item ini")
		}
		if err != nil {
			return fmt.Errorf("delete reference item: %w", err)
		}
		if n == 0 {
			return notFound("Item daftar referensi tidak ditemukan")
		}
		return s.logActivity(ctx, tx, activity.Delete, `Item daftar referensi `+kind+` "`+row.Code+`" dihapus`)
	})
}
