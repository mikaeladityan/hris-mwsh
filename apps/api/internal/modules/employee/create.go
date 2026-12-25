package employee

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/nametidy"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Reference list kinds and system items that the create reads. EMPLOYEE_CREATED is the status change reason that
// migration 00010 seeds: the first history row (DRAFT to the first state) names it because the table needs a
// reason and the form has none.
const (
	kindStatusChangeReason = "status_change_reason"
	reasonEmployeeCreated  = "EMPLOYEE_CREATED"
	kindAssignmentType     = "assignment_type"
)

// Create is the one create function (BR8). The form and a later import call it. One transaction holds every
// write: the number from the per-company counter, the account, the profile, the company access row, the
// employee, the first status history row, the first primary assignment, the activity line, and the key row last.
// Any error rolls the whole transaction back, so no row of any of them stays.
//
// Lock order (D14, employee/flow.md): 1 request lock, 2 company lock when a manager is chosen, 5 RBAC_GRANT,
// 6 the counter row. Step 3 is the insert of the new employee row and step 4 is skipped: the account is new in
// this transaction, so no other transaction can hold its session lock.
func (s *Service) Create(ctx context.Context, in contract.RequestEmployeeCreate) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	// The create always sends full_name, so it always reads the tidy rules, before the transaction (BR74, BR75).
	// A missing value answers 500 and stores nothing (BR79, AC168). The error waits until the replay check under the
	// idempotency lock: a replay of a finished create returns the first answer even when the rules are gone now (S11, AC13).
	rules, rulesErr := s.nameTidyRules(ctx, s.businessDate())
	// The idempotency hash below stays on the raw payload, so a replay of the same raw request matches (BR74).
	raw := in
	var fullName string
	if rulesErr == nil {
		in.PreferredName = tidyOptional(in.PreferredName, rules)
		in.BirthPlace = tidyOptional(in.BirthPlace, rules)
		fullName = nametidy.Tidy(in.FullName, rules)
		if fullName == "" {
			return contract.ResponseEmployee{}, invalid(codeRequiredFieldEmpty, "Nama lengkap wajib diisi", "full_name")
		}
	}
	payload := raw
	payload.IdempotencyKey = ""
	req, err := newRequest(user.ID, in.IdempotencyKey, "employee.create", payload)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	// The account waits for activation: it holds a hash that no value opens, and HR issues a link (AA-BR1, AA-BR16).
	// The hash is slow, so it runs before the transaction and holds no lock (accountadmin.CreateInput).
	passwordHash, err := auth.UnusableHash()
	if err != nil {
		return contract.ResponseEmployee{}, fmt.Errorf("employee: make the unusable hash: %w", err)
	}

	var out contract.ResponseEmployee
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		replayID, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if replayID != "" {
			out, err = s.view(ctx, q, replayID)
			return err
		}
		if rulesErr != nil {
			return rulesErr
		}
		// Lock step 2 before steps 5 and 6: a manager makes placement take the company lock.
		if in.ManagerId != nil {
			if err := placement.LockCompany(ctx, tx, in.CompanyId); err != nil {
				return err
			}
		}
		id, err := s.createRecords(ctx, tx, q, user, in, createExtras{}, fullName, passwordHash)
		if err != nil {
			return err
		}
		if err := req.finish(ctx, q, id); err != nil {
			return err
		}
		out, err = s.view(ctx, q, id)
		return err
	})
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	return out, nil
}

// createExtras holds what only the import path of the create function sets (BR42, BR46, BR49). The form passes
// the zero value: its body has no number (AC3), no resign date, and none of these columns. The values arrive
// already tidied and checked by the import validator; the create checks the number and the resign date again.
type createExtras struct {
	// Number is a file number (BR42). Empty means a generated number from the counter of the company.
	Number string
	// ResignDate makes the employee INACTIVE at once, for history (BR46).
	ResignDate *time.Time

	NIK, AddressIDCard, AddressResidential string
	Grade, EmployeeClass, JobLevel         string
}

// createRecords writes every record of a new employee and returns the employee id. The caller holds step 1.
func (s *Service) createRecords(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User,
	in contract.RequestEmployeeCreate, x createExtras, fullName, passwordHash string) (string, error) {

	typedEmail := strings.ToLower(strings.TrimSpace(loginEmail(in)))
	if accountadmin.IsPlaceholderEmail(typedEmail) {
		return "", invalid("invalid_value", "Domain email ini tidak dapat dipakai", "email")
	}
	if accountadmin.IsPlaceholderEmail(string(deref(in.PersonalEmail))) {
		return "", invalid("invalid_value", "Domain email ini tidak dapat dipakai", "personal_email")
	}
	company, err := s.checkCompany(ctx, tx, q, user, in.CompanyId)
	if err != nil {
		return "", err
	}
	loc, err := q.GetLocationForCreate(ctx, in.LocationId)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", invalid("invalid_value", "Lokasi tidak ditemukan", "location_id")
	}
	if err != nil {
		return "", fmt.Errorf("employee: read location: %w", err)
	}
	if loc.CompanyID != company.ID {
		return "", invalid("invalid_value", "Lokasi bukan milik perusahaan karyawan", "location_id")
	}
	zone, err := time.LoadLocation(loc.TimeZone)
	if err != nil {
		return "", fmt.Errorf("employee: location time zone %q: %w", loc.TimeZone, err)
	}
	today := dateOf(s.now().In(zone))
	joinDate := dateOf(in.JoinDate.Time)

	resigned := x.ResignDate != nil
	if resigned && dateOf(*x.ResignDate).Before(joinDate) {
		return "", invalid("invalid_value", "Tanggal berhenti tidak boleh sebelum tanggal masuk", "resign_date")
	}
	// A resign row needs only the always-required fields (BR46), not the Settings list.
	if !resigned {
		if err := s.checkRequiredFields(ctx, tx, in, today); err != nil {
			return "", err
		}
	}

	// Lock step 5, then the Jabatan of the pair and the rules of the User menu (organization BR13).
	if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
		return "", err
	}
	roleID, err := placement.ResolveJabatan(ctx, tx, in.DivisionId, in.PositionId)
	if err != nil {
		return "", err
	}
	if err := accountadmin.AssertRoleAssignable(ctx, tx, user.ID, "", roleID); err != nil {
		return "", err
	}

	// Lock step 6, the last: the counter row stays locked until COMMIT. A file number takes no value from it (BR42).
	var number string
	if x.Number != "" {
		number = normalizeFileNumber(x.Number)
		if err := checkFileNumber(ctx, q, number); err != nil {
			return "", err
		}
	} else if number, err = s.nextNumber(ctx, tx, q, company, joinDate, today); err != nil {
		return "", err
	}

	employeeStatus, accountStatus := store.EmployeeStatusACTIVE, accountadmin.StatusActive
	switch {
	case resigned:
		// BR46: DRAFT to INACTIVE at once; the account is SUSPENDED, with the flag and no period (BR37).
		employeeStatus, accountStatus = store.EmployeeStatusINACTIVE, accountadmin.StatusSuspended
	case joinDate.After(today):
		employeeStatus, accountStatus = store.EmployeeStatusPREONBOARDING, accountadmin.StatusPending
	}
	// Placement refuses a final employee, so a resign row is inserted ACTIVE and moved to INACTIVE below, after
	// its first assignment. One statement sets the status and the resign date together (employees_resign_date_check).
	insertStatus := employeeStatus
	if resigned {
		insertStatus = store.EmployeeStatusACTIVE
	}
	// An employee with no email gets the placeholder of the number (BR43).
	accountEmail := typedEmail
	if accountEmail == "" {
		accountEmail = accountadmin.PlaceholderEmail(number)
	}
	accountID, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{
		Email: accountEmail, PasswordHash: passwordHash, RoleID: roleID,
		Status: accountStatus, MustChangePassword: true, FullName: fullName, EmployeeNumber: number,
	})
	if err != nil {
		return "", err
	}
	first, last := splitName(fullName)
	if err := q.InsertUserProfile(ctx, store.InsertUserProfileParams{
		AccountID: accountID, FirstName: first, LastName: optionalText(last), Phone: optionalText(deref(in.Phone)),
	}); err != nil {
		return "", fmt.Errorf("employee: insert profile: %w", err)
	}
	if err := q.InsertAccountCompany(ctx, store.InsertAccountCompanyParams{AccountID: accountID, CompanyID: company.ID}); err != nil {
		return "", fmt.Errorf("employee: insert company access: %w", err)
	}

	employeeID, err := q.InsertEmployee(ctx, store.InsertEmployeeParams{
		EmployeeNumber: number, CompanyID: company.ID, AccountID: pgtype.Text{String: accountID, Valid: true},
		Status: insertStatus, FullName: fullName, PreferredName: optionalText(deref(in.PreferredName)),
		BirthDate: optionalDate(in.BirthDate), Gender: optionalGender(in.Gender), Phone: optionalText(deref(in.Phone)),
		PersonalEmail: optionalText(strings.TrimSpace(string(deref(in.PersonalEmail)))), JoinDate: pgDate(joinDate),
		BirthPlace: optionalText(deref(in.BirthPlace)), Religion: optionalReligion(in.Religion),
		MaritalStatus: optionalMaritalStatus(in.MaritalStatus), BloodType: optionalBloodType(in.BloodType),
		Nik: optionalText(x.NIK), AddressIDCard: optionalText(x.AddressIDCard), AddressResidential: optionalText(x.AddressResidential),
		Grade: optionalText(x.Grade), EmployeeClass: optionalText(x.EmployeeClass), JobLevel: optionalText(x.JobLevel),
	})
	if db.ErrorCode(err) == pgUniqueViolation {
		// A parallel create took the number between the identifier row and this insert (D03, L381).
		return "", httpx.Conflict("Nomor karyawan sudah digunakan", "NUMBER_TAKEN", nil)
	}
	if err != nil {
		return "", fmt.Errorf("employee: insert employee: %w", err)
	}

	reason, err := q.GetReferenceItemByCode(ctx, store.GetReferenceItemByCodeParams{Kind: kindStatusChangeReason, Code: reasonEmployeeCreated})
	if err != nil {
		return "", fmt.Errorf("employee: read the create reason: %w", err)
	}
	if err := q.InsertStatusHistory(ctx, store.InsertStatusHistoryParams{
		EmployeeID: employeeID, FromStatus: store.EmployeeStatusDRAFT, ToStatus: employeeStatus, ReasonID: reason.ID,
		ActorAccountID: pgtype.Text{String: user.ID, Valid: true}, ActorName: user.Email,
	}); err != nil {
		return "", fmt.Errorf("employee: insert status history: %w", err)
	}

	// The account got the Jabatan of the pair above, so the first row needs no ApplyJabatan.
	primary, err := q.GetReferenceItemByCode(ctx, store.GetReferenceItemByCodeParams{Kind: kindAssignmentType, Code: placement.PrimaryTypeCode})
	if err != nil {
		return "", fmt.Errorf("employee: read the primary assignment type: %w", err)
	}
	assignment := placement.AddInput{
		EmployeeID: employeeID, AssignmentTypeID: primary.ID, DivisionID: in.DivisionId, PositionID: in.PositionId,
		LocationID: in.LocationId, EmployeeTypeID: in.EmployeeTypeId, WorkArrangementID: in.WorkArrangementId,
		ManagerID: in.ManagerId, StartsOn: joinDate, DecidedByAccountID: user.ID, DecidedByName: user.Email,
	}
	if resigned {
		// The first assignment ends on the resign date (BR46).
		end := dateOf(*x.ResignDate)
		assignment.EndsOn = &end
	}
	if _, err := s.placement.Add(ctx, tx, assignment); err != nil {
		return "", err
	}
	if resigned {
		n, err := q.FinishResignedEmployee(ctx, store.FinishResignedEmployeeParams{ID: employeeID, ResignDate: pgDate(dateOf(*x.ResignDate))})
		if err != nil {
			return "", fmt.Errorf("employee: finish the resign row: %w", err)
		}
		if n != 1 {
			return "", fmt.Errorf("employee: finish the resign row: %d rows changed, want 1", n)
		}
	}

	// BR17: the number and the id only; no personal value and no email.
	description := fmt.Sprintf("Karyawan baru %s (%s) dibuat dengan akun login dan penugasan utama", number, employeeID)
	if err := s.activity.LogTxCompanies(ctx, tx, []string{company.ID}, activity.Create, description); err != nil {
		return "", err
	}
	return employeeID, nil
}

// checkCompany answers 404 for a company outside the access list of the actor or an unknown one (BR14), and 422
// for an inactive company.
func (s *Service) checkCompany(ctx context.Context, tx pgx.Tx, q *store.Queries, user auth.User, companyID string) (store.GetCompanyForCreateRow, error) {
	scope, err := rbac.CompanyScope(ctx, tx, user)
	if err != nil {
		return store.GetCompanyForCreateRow{}, err
	}
	if !scope.All && !slices.Contains(scope.IDs, companyID) {
		return store.GetCompanyForCreateRow{}, notFound("Perusahaan tidak ditemukan")
	}
	company, err := q.GetCompanyForCreate(ctx, companyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetCompanyForCreateRow{}, notFound("Perusahaan tidak ditemukan")
	}
	if err != nil {
		return store.GetCompanyForCreateRow{}, fmt.Errorf("employee: read company: %w", err)
	}
	if !company.Active {
		return store.GetCompanyForCreateRow{}, invalid("invalid_value", "Perusahaan tidak aktif", "company_id")
	}
	return company, nil
}

// loginEmail reads the optional login email of a create request. An empty value gets the placeholder (BR43).
func loginEmail(in contract.RequestEmployeeCreate) string {
	if in.Email == nil {
		return ""
	}
	return string(*in.Email)
}

// requiredFieldValues maps the names of the Settings list `employee.required_fields` to the request fields.
func requiredFieldValues(in contract.RequestEmployeeCreate) map[string]bool {
	return map[string]bool{
		"birth_date":     in.BirthDate != nil,
		"gender":         in.Gender != nil,
		"phone":          strings.TrimSpace(deref(in.Phone)) != "",
		"personal_email": strings.TrimSpace(string(deref(in.PersonalEmail))) != "",
	}
}

// checkRequiredFields answers 422 with the missing field names (BR9, AC14). The list comes from Settings.
func (s *Service) checkRequiredFields(ctx context.Context, tx pgx.Tx, in contract.RequestEmployeeCreate, today time.Time) error {
	fields, err := s.hr.RequiredFields(ctx, tx, today)
	if err != nil {
		return fmt.Errorf("employee: read required fields: %w", err)
	}
	have := requiredFieldValues(in)
	var issues []httpx.Issue
	for _, field := range fields {
		if present, known := have[field]; known && !present {
			issues = append(issues, httpx.Issue{Code: codeRequiredFieldEmpty, Path: []any{field}, Message: "Kolom ini wajib diisi"})
		}
	}
	if len(issues) > 0 {
		return httpx.Validation("Validasi gagal", issues)
	}
	return nil
}

// view reads the employee, its account summary, and its first primary assignment as the create response.
func (s *Service) view(ctx context.Context, q *store.Queries, id string) (contract.ResponseEmployee, error) {
	out, err := s.viewOn(ctx, q, id, pgtype.Date{})
	if errors.Is(err, errEmployeeGone) {
		return contract.ResponseEmployee{}, httpx.Conflict("Hasil permintaan sebelumnya tidak lagi tersedia", "", nil)
	}
	return out, err
}

// errEmployeeGone means that the employee row is not there. A replay maps it to 409; a read maps it to 404.
var errEmployeeGone = errors.New("employee: the employee row is gone")

// viewOn is view with the primary assignment in force on a date. An invalid date picks the first primary row.
func (s *Service) viewOn(ctx context.Context, q *store.Queries, id string, on pgtype.Date) (contract.ResponseEmployee, error) {
	row, err := q.GetEmployeeView(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseEmployee{}, errEmployeeGone
	}
	if err != nil {
		return contract.ResponseEmployee{}, fmt.Errorf("employee: read employee: %w", err)
	}
	out := contract.ResponseEmployee{
		Id: row.ID, EmployeeNumber: row.EmployeeNumber, Status: contract.EmployeeStatus(row.Status), FullName: row.FullName,
		PreferredName: textPtr(row.PreferredName), Phone: textPtr(row.Phone), PersonalEmail: textPtr(row.PersonalEmail),
		JoinDate:  openapi_types.Date{Time: dateOf(row.JoinDate.Time)},
		Company:   contract.EmployeeCompanyRef{Id: row.CompanyID, Code: row.CompanyCode, Name: row.CompanyName},
		CreatedAt: jsontime.Time(row.CreatedAt.Time), UpdatedAt: jsontime.Time(row.UpdatedAt.Time),
	}
	if row.BirthDate.Valid {
		out.BirthDate = &openapi_types.Date{Time: dateOf(row.BirthDate.Time)}
	}
	if row.Gender.Valid {
		g := contract.Gender(row.Gender.Gender)
		out.Gender = &g
	}
	// The personal columns show with employee:read; the NIK only masked, and no address (BR44, BR49).
	out.BirthPlace, out.Grade, out.EmployeeClass, out.JobLevel =
		textPtr(row.BirthPlace), textPtr(row.Grade), textPtr(row.EmployeeClass), textPtr(row.JobLevel)
	if row.Religion.Valid {
		v := contract.Religion(row.Religion.Religion)
		out.Religion = &v
	}
	if row.MaritalStatus.Valid {
		v := contract.MaritalStatus(row.MaritalStatus.MaritalStatus)
		out.MaritalStatus = &v
	}
	if row.BloodType.Valid {
		v := contract.BloodType(row.BloodType.BloodType)
		out.BloodType = &v
	}
	if row.Nik.Valid {
		masked := maskNIK(row.Nik.String)
		out.NikMasked = &masked
	}
	if row.ResignDate.Valid {
		out.ResignDate = &openapi_types.Date{Time: dateOf(row.ResignDate.Time)}
	}
	if row.AccountID != "" {
		summary := &contract.EmployeeAccountSummary{Id: row.AccountID, Status: contract.Status(row.AccountStatus)}
		// A placeholder email is not shown (BR43).
		if !accountadmin.IsPlaceholderEmail(row.AccountEmail) {
			summary.Email = &row.AccountEmail
		}
		locked := row.AccountLockedForDefaultPassword
		summary.LockedForDefaultPassword = &locked
		if err := s.fillLinkFields(ctx, summary, row.AccountActivatedAt); err != nil {
			return contract.ResponseEmployee{}, err
		}
		// The due date is the business-zone day of the period start plus the Settings days (BR37). Without a period
		// the field stays null.
		if row.AccountPasswordSince.Valid {
			days, err := s.hr.PasswordDeadlineDays(ctx, s.pool, s.businessDate())
			if err != nil {
				return contract.ResponseEmployee{}, fmt.Errorf("employee: read the password deadline: %w", err)
			}
			due := openapi_types.Date{Time: dateOf(row.AccountPasswordSince.Time.In(s.zone).AddDate(0, 0, days))}
			summary.PasswordChangeDueAt = &due
		}
		out.Account = summary
	}
	a, err := q.GetPrimaryAssignment(ctx, store.GetPrimaryAssignmentParams{EmployeeID: id, TypeCode: placement.PrimaryTypeCode, OnDate: on})
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return contract.ResponseEmployee{}, fmt.Errorf("employee: read primary assignment: %w", err)
	}
	pa := &contract.EmployeePrimaryAssignment{
		Id: a.ID, StartDate: openapi_types.Date{Time: dateOf(a.StartsOn.Time)},
		Division:        contract.EmployeeNamedRef{Id: a.DivisionID, Name: a.DivisionName},
		Position:        contract.EmployeeNamedRef{Id: a.PositionID, Name: a.PositionName},
		Location:        contract.EmployeeNamedRef{Id: a.LocationID, Name: a.LocationName},
		EmployeeType:    contract.EmployeeNamedRef{Id: a.EmployeeTypeID, Name: a.EmployeeTypeName},
		WorkArrangement: contract.EmployeeNamedRef{Id: a.WorkArrangementID, Name: a.WorkArrangementName},
	}
	if a.EndsOn.Valid {
		pa.EndDate = &openapi_types.Date{Time: dateOf(a.EndsOn.Time)}
	}
	if a.ManagerID != "" {
		pa.Manager = &contract.EmployeeManagerRef{Id: a.ManagerID, EmployeeNumber: a.ManagerNumber, FullName: a.ManagerName}
	}
	out.PrimaryAssignment = pa
	return out, nil
}

// splitName splits the full name into the first name and the rest, for the profile (users.first_name, last_name).
// Both columns hold 100 characters at most; the full name stays whole in employees.full_name.
func splitName(full string) (first, last string) {
	first, last, _ = strings.Cut(full, " ")
	return truncate(first, 100), truncate(strings.TrimSpace(last), 100)
}

// nameTidyRules reads the tidy rules once, on the given business date, outside any write transaction (BR74, decision D2).
// The caller takes the date once, so one request never mixes two days. The error text names no name; the handler
// answers 500 with a fixed message (E04, AC168).
func (s *Service) nameTidyRules(ctx context.Context, on time.Time) (nametidy.Rules, error) {
	rules, err := s.hr.NameTidyRules(ctx, s.pool, on)
	if s.onNameTidyRules != nil {
		s.onNameTidyRules(on)
	}
	if err != nil {
		return nametidy.Rules{}, fmt.Errorf("employee: read name tidy rules: %w", err)
	}
	return rules, nil
}

// tidyOptional tidies a sent optional name. A nil pointer stays nil (the field was not sent or is cleared).
// A value that tidies to empty also gives nil, so the column stores null and never an empty string (AC161).
func tidyOptional(p *string, rules nametidy.Rules) *string {
	if p == nil {
		return nil
	}
	v := nametidy.Tidy(*p, rules)
	if v == "" {
		return nil
	}
	return &v
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// optionalText is a text column that is null for an empty string.
func optionalText(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func optionalDate(d *openapi_types.Date) pgtype.Date {
	if d == nil {
		return pgtype.Date{}
	}
	return pgDate(dateOf(d.Time))
}

func optionalGender(g *contract.Gender) store.NullGender {
	if g == nil {
		return store.NullGender{}
	}
	return store.NullGender{Gender: store.Gender(*g), Valid: true}
}

func optionalReligion(v *contract.Religion) store.NullReligion {
	if v == nil {
		return store.NullReligion{}
	}
	return store.NullReligion{Religion: store.Religion(*v), Valid: true}
}

func optionalMaritalStatus(v *contract.MaritalStatus) store.NullMaritalStatus {
	if v == nil {
		return store.NullMaritalStatus{}
	}
	return store.NullMaritalStatus{MaritalStatus: store.MaritalStatus(*v), Valid: true}
}

func optionalBloodType(v *contract.BloodType) store.NullBloodType {
	if v == nil {
		return store.NullBloodType{}
	}
	return store.NullBloodType{BloodType: store.BloodType(*v), Valid: true}
}

// maskNIK replaces every digit but the last 4 with `*` (BR44).
func maskNIK(nik string) string {
	if len(nik) <= 4 {
		return strings.Repeat("*", len(nik))
	}
	return strings.Repeat("*", len(nik)-4) + nik[len(nik)-4:]
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// dateOf drops the time of day and the zone: only the calendar date counts.
func dateOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}
