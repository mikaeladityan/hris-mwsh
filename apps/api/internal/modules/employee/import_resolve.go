package employee

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// matchIndex finds one id by a code or a name, both without case. A key that two rows share is ambiguous and finds
// nothing, so a name that two items hold never picks one by chance. The code is tried first.
type matchIndex struct{ code, name map[string][]string }

func newMatchIndex() *matchIndex {
	return &matchIndex{code: map[string][]string{}, name: map[string][]string{}}
}

func (m *matchIndex) add(code, name, id string) {
	m.code[normalizeImportText(code)] = append(m.code[normalizeImportText(code)], id)
	m.name[normalizeImportText(name)] = append(m.name[normalizeImportText(name)], id)
}

// find returns the id that the key names, or "" when the key matches nothing or more than one item.
func (m *matchIndex) find(key string) string {
	key = normalizeImportText(key)
	if ids := m.code[key]; len(ids) == 1 {
		return ids[0]
	}
	if ids := m.name[key]; len(ids) == 1 && len(m.code[key]) == 0 {
		return ids[0]
	}
	return ""
}

// importPosition is a position that a row names, with its Jabatan by division (BR50).
type importPosition struct {
	id       string
	isSystem bool
	roles    map[string]importRole // by division id
}

// importRole is the data of a Jabatan that the assignable check of the preview needs (organization BR13, S2-F2).
type importRole struct {
	slug        string
	permissions []string
}

// importManager is an employee that a manager cell can name (BR51).
type importManager struct{ id, companyID string }

// importLookups is everything that the validation of the rows reads from the database: one batched read for each
// list, never one read for each row (D09, AC57).
type importLookups struct {
	companyCodes []string // every company code, for the generated-number shape (BR42)

	companies        map[string]store.ResolveImportMasterDataRow // by upper-case code
	divisions        *matchIndex                                 // by name
	divisionNames    map[string]string                           // id -> name
	locations        map[string]*matchIndex                      // by company id, then code or name
	employeeTypes    *matchIndex
	workArrangements *matchIndex

	positions map[string]importPosition // by normalized name

	takenNumbers map[string]bool // file numbers that an employee holds
	takenEmails  map[string]bool // login emails that an account holds
	nameBirth    map[string]bool // company id | name | birth date of an existing employee

	managersByNumber map[string]importManager   // upper-case employee number
	managersByName   map[string][]importManager // normalized full name
}

// importKeys is the set of values that the rows ask the database about.
type importKeys struct {
	companyCodes, divisionNames, locationKeys, typeKeys, arrangementKeys, positionNames []string
	numbers, emails, managerNumbers, managerNames                                       []string
	nameBirthNames                                                                      []string
}

func addKey(set map[string]struct{}, list *[]string, value string) {
	if value == "" {
		return
	}
	if _, ok := set[value]; !ok {
		set[value] = struct{}{}
		*list = append(*list, value)
	}
}

// collectImportKeys reads the lookup keys of the rows. It reads cells only; it decides nothing about a row.
func collectImportKeys(rows []ImportRow, talenta bool, rules nametidy.Rules) importKeys {
	var k importKeys
	sets := map[*[]string]map[string]struct{}{}
	put := func(list *[]string, value string) {
		set, ok := sets[list]
		if !ok {
			set = map[string]struct{}{}
			sets[list] = set
		}
		addKey(set, list, value)
	}
	for _, row := range rows {
		tidy := TidyImportRow(row, rules)
		put(&k.companyCodes, strings.ToUpper(strings.TrimSpace(row.Value(contract.EmployeeImportColumnCompanyCode))))
		put(&k.divisionNames, normalizeImportText(row.Value(contract.EmployeeImportColumnDivision)))
		put(&k.locationKeys, normalizeImportText(row.Value(contract.EmployeeImportColumnLocationCode)))
		put(&k.typeKeys, normalizeImportText(row.Value(contract.EmployeeImportColumnEmployeeType)))
		put(&k.arrangementKeys, normalizeImportText(row.Value(contract.EmployeeImportColumnWorkArrangement)))
		put(&k.positionNames, normalizeImportText(tidy.Position))
		put(&k.numbers, tidy.EmployeeNumber)
		put(&k.emails, strings.ToLower(strings.TrimSpace(row.Value(contract.EmployeeImportColumnEmail))))
		manager := strings.TrimSpace(row.Value(contract.EmployeeImportColumnManagerNumber))
		put(&k.managerNumbers, normalizeFileNumber(manager))
		if talenta {
			put(&k.managerNames, normalizeImportText(manager))
		}
		put(&k.nameBirthNames, normalizeImportText(tidy.FullName))
	}
	return k
}

// readImportLookups runs the batched reads of one upload: about ten statements however many rows the file has. The
// caller holds the transaction. A key that the database cannot match is only absent from the maps; the row rules
// turn that into a row issue.
func (s *Service) readImportLookups(ctx context.Context, d store.DBTX, rows []ImportRow, talenta bool, rules nametidy.Rules) (*importLookups, error) {
	q := store.New(d)
	keys := collectImportKeys(rows, talenta, rules)
	lk := &importLookups{
		companies: map[string]store.ResolveImportMasterDataRow{}, divisions: newMatchIndex(), divisionNames: map[string]string{},
		locations: map[string]*matchIndex{}, employeeTypes: newMatchIndex(), workArrangements: newMatchIndex(),
		positions: map[string]importPosition{}, takenNumbers: map[string]bool{}, takenEmails: map[string]bool{},
		nameBirth: map[string]bool{}, managersByNumber: map[string]importManager{}, managersByName: map[string][]importManager{},
	}

	codes, err := q.ListCompanyCodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("employee import: read company codes: %w", err)
	}
	lk.companyCodes = codes

	master, err := q.ResolveImportMasterData(ctx, store.ResolveImportMasterDataParams{
		CompanyCodes: keys.companyCodes, DivisionNames: keys.divisionNames, LocationKeys: keys.locationKeys,
		EmployeeTypeKeys: keys.typeKeys, WorkArrangementKeys: keys.arrangementKeys,
	})
	if err != nil {
		return nil, fmt.Errorf("employee import: resolve master data: %w", err)
	}
	var divisionIDs, companyIDs []string
	for _, m := range master {
		switch m.Kind {
		case "COMPANY":
			lk.companies[strings.ToUpper(m.Code)] = m
			companyIDs = append(companyIDs, m.ID)
		case "DIVISION":
			lk.divisions.add("", m.Name, m.ID)
			lk.divisionNames[m.ID] = m.Name
			divisionIDs = append(divisionIDs, m.ID)
		case "LOCATION":
			index, ok := lk.locations[m.CompanyID]
			if !ok {
				index = newMatchIndex()
				lk.locations[m.CompanyID] = index
			}
			index.add(m.Code, m.Name, m.ID)
		case "EMPLOYEE_TYPE":
			lk.employeeTypes.add(m.Code, m.Name, m.ID)
		case "WORK_ARRANGEMENT":
			lk.workArrangements.add(m.Code, m.Name, m.ID)
		}
	}

	positions, err := q.ResolvePositionsAndJabatan(ctx, store.ResolvePositionsAndJabatanParams{
		DivisionIds: divisionIDs, Names: keys.positionNames,
	})
	if err != nil {
		return nil, fmt.Errorf("employee import: resolve positions: %w", err)
	}
	for _, p := range positions {
		key := normalizeImportText(p.PositionName)
		entry, ok := lk.positions[key]
		if !ok {
			entry = importPosition{id: p.PositionID, isSystem: p.IsSystem, roles: map[string]importRole{}}
		}
		if p.RoleID != "" {
			entry.roles[p.DivisionID] = importRole{slug: p.RoleSlug, permissions: p.Permissions}
		}
		lk.positions[key] = entry
	}

	taken, err := q.ListTakenEmployeeNumbers(ctx, keys.numbers)
	if err != nil {
		return nil, fmt.Errorf("employee import: read taken numbers: %w", err)
	}
	for _, n := range taken {
		lk.takenNumbers[strings.ToUpper(n)] = true
	}
	emails, err := q.ListTakenAccountEmails(ctx, keys.emails)
	if err != nil {
		return nil, fmt.Errorf("employee import: read taken emails: %w", err)
	}
	for _, e := range emails {
		lk.takenEmails[strings.ToLower(e)] = true
	}

	matches, err := q.FindNameBirthMatches(ctx, store.FindNameBirthMatchesParams{CompanyIds: companyIDs, Names: keys.nameBirthNames})
	if err != nil {
		return nil, fmt.Errorf("employee import: read name and birth date matches: %w", err)
	}
	for _, m := range matches {
		lk.nameBirth[nameBirthKey(m.CompanyID, m.Name, m.BirthDate)] = true
	}

	managers, err := q.FindImportManagers(ctx, store.FindImportManagersParams{Numbers: keys.managerNumbers, Names: keys.managerNames})
	if err != nil {
		return nil, fmt.Errorf("employee import: read managers: %w", err)
	}
	for _, m := range managers {
		entry := importManager{id: m.ID, companyID: m.CompanyID}
		lk.managersByNumber[managerKey(m.CompanyID, strings.ToUpper(m.EmployeeNumber))] = entry
		lk.managersByName[managerKey(m.CompanyID, m.Name)] = append(lk.managersByName[managerKey(m.CompanyID, m.Name)], entry)
	}
	return lk, nil
}

func nameBirthKey(companyID, name string, birth pgtype.Date) string {
	return companyID + "|" + normalizeImportText(name) + "|" + birth.Time.Format("2006-01-02")
}

func managerKey(companyID, value string) string { return companyID + "|" + value }

// roleAssignable applies the rules of the preview that createRecords applies at publish through
// accountadmin.AssertRoleAssignable: a protected Jabatan is never given by import, and a non-system uploader gives
// only keys that the uploader holds now (S2-F2, AB20).
func roleAssignable(uploaderPerms []string, uploaderIsSystem bool, role importRole, positionIsSystem bool) bool {
	if rbac.IsProtectedRole(role.slug, positionIsSystem) {
		return false
	}
	return uploaderIsSystem || len(rbac.MissingPermissions(uploaderPerms, role.permissions)) == 0
}
