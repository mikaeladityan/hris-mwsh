package permohonan

// The reads and the guards of the HR and approver routes (plan T51; docs/modules/permohonan/api.md → GET /requests,
// GET /requests/{id}, the attachment URL, /lookups/employees, and the on-behalf routes). Nothing here decides a request:
// the decision is service_decide.go. The read scope is one rule for the detail and the attachment (AC37, AB11, AB15).

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	defaultLookupTake = 20
	maxLookupTake     = 50
	// previewOnBehalfReason stands in for the reason of HR on a preview. The preview body has no reason, but the
	// inspection of an on-behalf form needs one, and the preview must give the answer of the submit (BR1, AC13).
	previewOnBehalfReason = "Pratinjau atas nama karyawan"
)

// Sort keys and orders of the HR list (the closed lists of the contract). The SQL picks a fixed ORDER BY branch (D05).
const (
	sortSubmittedAt = "submitted_at"
	sortStartDate   = "start_date"
	orderAsc        = "asc"
	orderDesc       = "desc"
)

func notFoundRequest() *httpx.AppError { return domainError(CodeNotFound, "Pengajuan tidak ditemukan") }

// employeeInScope checks that the employee is inside the company access list of the caller now. A missing employee and
// an employee outside the list give the same 404, so the route does not confirm that the id exists (S05, AB5).
func (s *service) employeeInScope(ctx context.Context, d dbtx, user auth.User, employeeID string) error {
	facts, err := store.New(d).ReadEmployeeFacts(ctx, employeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	if err != nil {
		return fmt.Errorf("permohonan: read employee: %w", err)
	}
	scope, err := rbac.CompanyScope(ctx, d, user)
	if err != nil {
		return err
	}
	if !scope.Allows(facts.CompanyID) {
		return domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	return nil
}

// snapshotOptions is one read-only snapshot: the scope check and the data read of an HR route see the same rows (S05).
var snapshotOptions = pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}

// inScopeSnapshot runs fn in one repeatable-read snapshot after the scope check of the employee. A move of the employee
// to another company between the check and the read cannot leak the data of the new company (BR11, S05).
func (s *service) inScopeSnapshot(ctx context.Context, user auth.User, employeeID string, fn func(d dbtx) error) error {
	tx, err := s.Pool.BeginTx(ctx, snapshotOptions)
	if err != nil {
		return fmt.Errorf("permohonan: begin snapshot: %w", err)
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if err := s.employeeInScope(ctx, tx, user, employeeID); err != nil {
		return err
	}
	return fn(tx)
}

// HRFormOptions answers GET /form-options for an employee inside the scope of the caller. The types are those of HR.
func (s *service) HRFormOptions(ctx context.Context, user auth.User, employeeID string, workDate time.Time) (contract.ResponsePermohonanFormOptions, error) {
	var out contract.ResponsePermohonanFormOptions
	err := s.inScopeSnapshot(ctx, user, employeeID, func(d dbtx) (err error) {
		out, err = s.FormOptions(ctx, d, formOptionsInput{EmployeeID: employeeID, WorkDate: workDate, ForHR: true})
		return err
	})
	return out, err
}

// HRPreview answers POST /requests/preview. It inspects the form as the on-behalf submit does.
func (s *service) HRPreview(ctx context.Context, user auth.User, f formInput) (contract.ResponsePermohonanPreview, error) {
	f.OnBehalf, f.OnBehalfReason = true, previewOnBehalfReason
	var out contract.ResponsePermohonanPreview
	err := s.inScopeSnapshot(ctx, user, f.EmployeeID, func(d dbtx) (err error) {
		out, err = s.Preview(ctx, d, f)
		return err
	})
	return out, err
}

// CreateOnBehalf files a request for an employee inside the scope of the caller (BR11). The account of the employee
// must not be the account of the caller: the service refuses it with 403.
func (s *service) CreateOnBehalf(ctx context.Context, user auth.User, in createInput) (createdRequest, error) {
	if err := s.employeeInScope(ctx, s.Pool, user, in.Form.EmployeeID); err != nil {
		return createdRequest{}, err
	}
	in.Form.OnBehalf = true
	in.CreatorAccountID = user.ID
	return s.Create(ctx, in)
}

// hrListInput is the query of GET /requests after the request validator. A zero value means "not sent".
type hrListInput struct {
	Status     *contract.PermohonanStatus
	Kind       *contract.PermohonanKind
	EmployeeID string
	From, To   *time.Time
	SortBy     string
	SortOrder  string
	Page, Take *int
}

// ListHR lists the requests inside the company access list of the caller.
func (s *service) ListHR(ctx context.Context, user auth.User, in hrListInput) (contract.ResponsePermohonanRequestList, error) {
	if err := checkDateRange(in.From, in.To); err != nil {
		return contract.ResponsePermohonanRequestList{}, err
	}
	sortBy, sortOrder := in.SortBy, in.SortOrder
	if sortBy == "" {
		sortBy = sortSubmittedAt
	}
	if sortOrder == "" {
		sortOrder = orderDesc
	}
	if (sortBy != sortSubmittedAt && sortBy != sortStartDate) || (sortOrder != orderAsc && sortOrder != orderDesc) {
		return contract.ResponsePermohonanRequestList{}, errValidation("SORT", "Urutan tidak dikenal", "sortBy")
	}
	scope, err := rbac.CompanyScope(ctx, s.Pool, user)
	if err != nil {
		return contract.ResponsePermohonanRequestList{}, err
	}
	pageNo, pageTake, offset, beyond := listWindow(in.Page, in.Take)

	q := store.New(s.Pool)
	filter := store.ListRequestsHRParams{
		AllCompanies: scope.All, CompanyIds: nonNil(scope.IDs), FilterEmployeeID: db.TextOrNull(in.EmployeeID),
	}
	if in.Status != nil {
		filter.Status = store.NullPermohonanStatus{PermohonanStatus: store.PermohonanStatus(*in.Status), Valid: true}
	}
	if in.Kind != nil {
		filter.Kind = store.NullPermohonanKind{PermohonanKind: store.PermohonanKind(*in.Kind), Valid: true}
	}
	if in.From != nil {
		filter.FromDate.Time, filter.FromDate.Valid = *in.From, true
	}
	if in.To != nil {
		filter.ToDate.Time, filter.ToDate.Valid = *in.To, true
	}
	total, err := q.CountRequestsHR(ctx, store.CountRequestsHRParams{
		AllCompanies: filter.AllCompanies, CompanyIds: filter.CompanyIds, Status: filter.Status, Kind: filter.Kind,
		FilterEmployeeID: filter.FilterEmployeeID, FromDate: filter.FromDate, ToDate: filter.ToDate,
	})
	if err != nil {
		return contract.ResponsePermohonanRequestList{}, fmt.Errorf("permohonan: count requests: %w", err)
	}
	filter.SortBy, filter.SortOrder = sortBy, sortOrder
	filter.RowLimit, filter.RowOffset = int32(pageTake), int32(offset) //nolint:gosec // both are capped at 100 and at a page count
	var rows []store.ListRequestsHRRow
	if !beyond {
		rows, err = q.ListRequestsHR(ctx, filter)
		if err != nil {
			return contract.ResponsePermohonanRequestList{}, fmt.Errorf("permohonan: list requests: %w", err)
		}
	}
	out := contract.ResponsePermohonanRequestList{
		Items: make([]contract.PermohonanRequestRow, len(rows)), Page: pageNo, Take: pageTake, Total: int(total),
	}
	for i, r := range rows {
		out.Items[i] = requestRowFields(r).view()
	}
	return out, nil
}

// readableRequest loads a request and applies the read scope of the caller. A request that is missing, outside the
// company access list, or outside the keys of the caller gives the same 404 (S05, AB5, AB11).
func (s *service) readableRequest(ctx context.Context, d dbtx, user auth.User, requestID string) (store.PermohonanRequest, error) {
	q := store.New(d)
	header, err := q.GetRequest(ctx, requestID)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.PermohonanRequest{}, notFoundRequest()
	}
	if err != nil {
		return store.PermohonanRequest{}, fmt.Errorf("permohonan: read request: %w", err)
	}
	ok, err := s.canRead(ctx, d, q, user, header)
	if err != nil {
		return store.PermohonanRequest{}, err
	}
	if !ok {
		return store.PermohonanRequest{}, notFoundRequest()
	}
	return header, nil
}

// canRead is the read scope of GET /requests/{id} (api.md): the company access list first; then a holder of
// permohonan:read; or a holder of permohonan:approve for a request of the subordinate tree or a request that has a
// step naming the caller; or a holder of permohonan:hr-step:approve for a request whose current HR step waits for a
// key of the caller (AC37).
func (s *service) canRead(ctx context.Context, d dbtx, q *store.Queries, user auth.User, header store.PermohonanRequest) (bool, error) {
	scope, err := rbac.CompanyScope(ctx, d, user)
	if err != nil {
		return false, err
	}
	if !scope.Allows(header.CompanyID) {
		return false, nil
	}
	if rbac.HasPerm(user, rbac.PermohonanRead) {
		return true, nil
	}
	steps, err := q.ListSteps(ctx, header.ID)
	if err != nil {
		return false, fmt.Errorf("permohonan: list steps: %w", err)
	}
	if rbac.HasPerm(user, rbac.PermohonanHrStepApprove) && header.Status == store.PermohonanStatusPENDING {
		for _, st := range steps {
			if st.ApproverKind == store.PermohonanApproverKindKEY && st.Status == store.PermohonanStepStatusWAITING &&
				header.CurrentStepOrder.Valid && header.CurrentStepOrder.Int32 == st.StepOrder &&
				rbac.HasPerm(user, st.ApproverPermission.String) {
				return true, nil
			}
		}
	}
	if !rbac.HasPerm(user, rbac.PermohonanApprove) {
		return false, nil
	}
	callerEmployee, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(user.ID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return false, fmt.Errorf("permohonan: read caller employee: %w", err)
	}
	if callerEmployee == "" {
		return false, nil
	}
	for _, st := range steps {
		if st.ResolvedApproverEmployeeID.Valid && st.ResolvedApproverEmployeeID.String == callerEmployee {
			return true, nil
		}
	}
	tree, err := s.teamDepth(ctx, true, callerEmployee)
	if err != nil {
		return false, err
	}
	_, inTree := tree[header.EmployeeID]
	return inTree, nil
}

// HRDetail reads one request for a reader inside the read scope. can_decide is computed for the caller (S10); the
// flags of the requester stay false on this read.
func (s *service) HRDetail(ctx context.Context, user auth.User, requestID string) (contract.ResponsePermohonanRequest, error) {
	header, err := s.readableRequest(ctx, s.Pool, user, requestID)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	return s.viewFor(ctx, user, header)
}

// viewFor builds the detail of a request for a reader who is not the requester. The answer of an HR write uses it too.
func (s *service) viewFor(ctx context.Context, user auth.User, header store.PermohonanRequest) (contract.ResponsePermohonanRequest, error) {
	out, err := s.requestView(ctx, s.Pool, header, viewerOther)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	out.CanDecide, err = s.canDecide(ctx, store.New(s.Pool), user, header)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	return out, nil
}

// canDecide is true when the caller may decide the current step now. It applies the rule of the decision itself
// (authorizeStep), so the flag and the route never disagree (BR3, BR5).
func (s *service) canDecide(ctx context.Context, q *store.Queries, user auth.User, header store.PermohonanRequest) (bool, error) {
	if header.Status != store.PermohonanStatusPENDING || !header.CurrentStepOrder.Valid {
		return false, nil
	}
	steps, err := q.ListSteps(ctx, header.ID)
	if err != nil {
		return false, fmt.Errorf("permohonan: list steps: %w", err)
	}
	for _, st := range steps {
		if st.StepOrder != header.CurrentStepOrder.Int32 || st.Status != store.PermohonanStepStatusWAITING {
			continue
		}
		requester, err := q.GetEmployeeAccount(ctx, header.EmployeeID)
		if err != nil {
			return false, fmt.Errorf("permohonan: read requester account: %w", err)
		}
		err = s.authorizeStep(ctx, q, user, header, st, requester.AccountID.String)
		var app *httpx.AppError
		if errors.As(err, &app) && app.Status == 403 {
			return false, nil
		}
		return err == nil, err
	}
	return false, nil
}

// HRAttachmentURL signs the URL of an attachment for a reader inside the read scope. It writes one activity line for
// every URL issued to a reader who is not the employee of the request (BR22, AB15).
func (s *service) HRAttachmentURL(ctx context.Context, user auth.User, requestID, attachmentID string) (contract.ResponsePermohonanAttachmentUrl, error) {
	header, err := s.readableRequest(ctx, s.Pool, user, requestID)
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, err
	}
	q := store.New(s.Pool)
	out, err := s.signAttachment(ctx, q, header.ID, attachmentID)
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, err
	}
	owner, err := q.GetEmployeeAccount(ctx, header.EmployeeID)
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, fmt.Errorf("permohonan: read requester account: %w", err)
	}
	if owner.AccountID.String != user.ID {
		s.Activity.Log(ctx, activity.Update, fmt.Sprintf("Membuka lampiran %s pengajuan %s milik %s", attachmentID, header.Reference, owner.FullName))
	}
	return out, nil
}

// lookupItem is the row of the employee picker. It repeats the anonymous struct of the generated response.
type lookupItem = struct {
	EmployeeNumber string        `json:"employee_number"`
	Id             contract.Guid `json:"id"`
	Name           string        `json:"name"`
}

// LookupEmployees lists the employees of the picker inside the company access list: id, number, and name only.
func (s *service) LookupEmployees(ctx context.Context, user auth.User, search string, take *int) (contract.ResponsePermohonanEmployeeLookup, error) {
	scope, err := rbac.CompanyScope(ctx, s.Pool, user)
	if err != nil {
		return contract.ResponsePermohonanEmployeeLookup{}, err
	}
	limit := defaultLookupTake
	if take != nil && *take > 0 {
		limit = min(*take, maxLookupTake)
	}
	rows, err := store.New(s.Pool).ListLookupEmployees(ctx, store.ListLookupEmployeesParams{
		AllCompanies: scope.All, CompanyIds: nonNil(scope.IDs), Search: db.TextOrNull(escapeLike(strings.TrimSpace(search))),
		RowLimit: int32(limit), //nolint:gosec // capped at 50
	})
	if err != nil {
		return contract.ResponsePermohonanEmployeeLookup{}, fmt.Errorf("permohonan: lookup employees: %w", err)
	}
	out := contract.ResponsePermohonanEmployeeLookup{Items: make([]lookupItem, len(rows))}
	for i, r := range rows {
		out.Items[i] = lookupItem{EmployeeNumber: r.EmployeeNumber, Id: r.ID, Name: r.FullName}
	}
	return out, nil
}

// escapeLike turns the text of a search into a pattern body that matches it literally: % and _ are no wildcards.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
