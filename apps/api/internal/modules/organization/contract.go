package organization

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/organization/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// Error codes of api.md → Errors for the contract write rules.
const (
	codeContractOverlap   = "CONTRACT_OVERLAP"
	codeEmployeeFinal     = "EMPLOYEE_FINAL"
	codeFixedTermLimit    = "FIXED_TERM_LIMIT"
	codeEndDateRule       = "END_DATE_RULE"
	codeBackdateLimit     = "BACKDATE_LIMIT"
	codeInactiveReference = "INACTIVE_REFERENCE"
)

// pgExclusionViolation is the Postgres code of the no-overlap constraint of employee_contracts.
const pgExclusionViolation = "23P01"

// maxContractNumberLength is the width of employee_contracts.contract_number, in characters.
const maxContractNumberLength = 100

// ContractInput is the body of a contract add (BR17 to BR20). Dates are business dates. LastDay is the last day
// that the contract applies, that day included. A FIXED_TERM type without LastDay takes default_months (BR18).
type ContractInput struct {
	IdempotencyKey string
	ContractTypeID string
	ContractNumber string
	StartDate      time.Time
	LastDay        *time.Time
}

// AddContract adds one contract row to the employee. It is the only writer of contract rows that adds or
// closes a period, so it holds the FIXED_TERM cap of BR19 without a database constraint (N6).
//
// One transaction holds the whole write. Lock order (D14, N2): the request lock (step 1), then the employee row
// (step 3, no manager so no company lock at step 2), then the sum of the FIXED_TERM days. Two writers of one
// employee run one after the other, so each sum sees the rows of the writer before it. The key row and the
// activity log line commit with the effect, so a failed request leaves neither (S11, S02).
func (s *Service) AddContract(ctx context.Context, employeeID string, in ContractInput) (contract.ResponseContract, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseContract{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseContract{}, err
	}
	number := strings.TrimSpace(in.ContractNumber)
	in.ContractNumber = number
	req, err := newRequest(user.ID, in.IdempotencyKey, "contract.create:"+employeeID, in.hashFields())
	if err != nil {
		return contract.ResponseContract{}, err
	}

	var out contract.ResponseContract
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := req.lock(ctx, q); err != nil {
			return err
		}
		if _, err := employeeInScope(ctx, q, scope, employeeID); err != nil {
			return err
		}
		// A replay answers the first result before any rule of this request runs (L232).
		prior, err := req.peek(ctx, q)
		if err != nil {
			return err
		}
		if prior != nil {
			out, err = readContract(ctx, q, prior.resultID)
			if isNoRows(err) || (err == nil && out.EmployeeId != employeeID) {
				return errReplayGone()
			}
			return err
		}

		// Lock step 3: the employee row. The state it holds decides BR14.
		emp, err := q.LockEmployeeForContract(ctx, employeeID)
		if isNoRows(err) {
			return notFoundEmployee()
		}
		if err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}
		if emp.Status == "INACTIVE" || emp.Status == "CANCELLED" {
			return httpx.Conflict("Karyawan sudah berstatus final", codeEmployeeFinal, nil)
		}

		id, closed, err := s.writeContract(ctx, tx, q, employeeID, in)
		if err != nil {
			return err
		}
		if err := req.finish(ctx, q, resultContract, id); err != nil {
			return err
		}
		desc := fmt.Sprintf("Kontrak %s karyawan %s dibuat (kolom: jenis, nomor, tanggal mulai, tanggal selesai)", id, emp.EmployeeNumber)
		if closed != "" {
			desc += fmt.Sprintf("; kontrak %s ditutup (kolom: tanggal selesai)", closed)
		}
		if err := s.activity.LogTxCompanies(ctx, tx, []string{emp.CompanyID}, activity.Create, desc); err != nil {
			return err
		}
		out, err = readContract(ctx, q, id)
		return err
	})
	return out, err
}

// writeContract checks the rules of BR17 to BR20, closes the open contract, and inserts the row. It returns the
// new id and the id of the contract that it closed (empty when none). The caller holds the request lock and the
// employee row.
func (s *Service) writeContract(ctx context.Context, tx pgx.Tx, q *store.Queries, employeeID string, in ContractInput) (id, closed string, err error) {
	if n := utf8.RuneCountInString(in.ContractNumber); n == 0 || n > maxContractNumberLength {
		return "", "", httpx.Validation("Nomor kontrak wajib diisi (1 sampai 100 karakter)", nil)
	}
	ctype, err := q.GetContractType(ctx, in.ContractTypeID)
	if isNoRows(err) {
		return "", "", unprocessable(codeInactiveReference, "Jenis kontrak tidak ditemukan")
	}
	if err != nil {
		return "", "", fmt.Errorf("read contract type: %w", err)
	}
	if !ctype.Active {
		return "", "", unprocessable(codeInactiveReference, "Jenis kontrak tidak aktif")
	}

	starts := dayOf(in.StartDate)
	last, err := contractLastDay(ctype, starts, in.LastDay)
	if err != nil {
		return "", "", err
	}
	today := s.today()

	// BR9: the first contract starts on any past date. A later one starts at most N days back.
	live, err := q.CountLiveContracts(ctx, employeeID)
	if err != nil {
		return "", "", fmt.Errorf("count contracts: %w", err)
	}
	if live > 0 {
		days, err := s.policy.BackdateMaxDays(ctx, tx, today)
		if err != nil {
			return "", "", fmt.Errorf("read backdate limit: %w", err)
		}
		if starts.Before(today.AddDate(0, 0, -days)) {
			return "", "", unprocessable(codeBackdateLimit, fmt.Sprintf("Tanggal mulai melewati batas mundur %d hari", days))
		}
	}

	// BR20: a new row after the live contract with no end closes it the day before. A new row that starts on or
	// before that contract does not close it; the no-overlap constraint decides.
	open, err := q.FindOpenContract(ctx, employeeID)
	switch {
	case err == nil && starts.After(open.StartsOn.Time):
		if _, err := q.CloseLiveContract(ctx, store.CloseLiveContractParams{EndsOn: pgDate(starts), ID: open.ID}); err != nil {
			return "", "", fmt.Errorf("close contract: %w", err)
		}
		closed = open.ID
	case err != nil && !isNoRows(err):
		return "", "", fmt.Errorf("find open contract: %w", err)
	}

	arg := store.InsertContractParams{
		EmployeeID: employeeID, ContractTypeID: ctype.ID, Category: ctype.Category,
		ContractNumber: in.ContractNumber, StartsOn: pgDate(starts),
	}
	if last != nil {
		arg.LastDay = pgDate(*last)
	}
	id, err = q.InsertContract(ctx, arg)
	if err != nil {
		return "", "", mapContractWriteError(err)
	}

	// BR19 (N6): the sum includes the new row. An error here rolls the whole transaction back.
	if ctype.Category == string(contract.FIXEDTERM) {
		if err := s.checkFixedTermCap(ctx, tx, q, employeeID, today); err != nil {
			return "", "", err
		}
	}
	return id, closed, nil
}

// contractLastDay applies BR17 and BR18 and returns the last day to store, or nil for an open end.
func contractLastDay(ctype store.GetContractTypeRow, starts time.Time, given *time.Time) (*time.Time, error) {
	var last *time.Time
	if given != nil {
		d := dayOf(*given)
		last = &d
	}
	switch ctype.Category {
	case string(contract.FIXEDTERM):
		if last == nil && ctype.DefaultMonths.Valid {
			d := addMonths(starts, int(ctype.DefaultMonths.Int32)).AddDate(0, 0, -1)
			last = &d
		}
		if last == nil {
			return nil, unprocessable(codeEndDateRule, "Kontrak berbatas waktu wajib punya tanggal selesai")
		}
	case string(contract.PERMANENT):
		if last != nil {
			return nil, unprocessable(codeEndDateRule, "Kontrak tetap tidak punya tanggal selesai")
		}
	}
	if last != nil && last.Before(starts) {
		return nil, unprocessable(codeEndDateRule, "Tanggal selesai tidak boleh sebelum tanggal mulai")
	}
	return last, nil
}

// checkFixedTermCap applies BR19. The total is the calendar days of the live FIXED_TERM rows, first and last day
// included. The limit is the days from the earliest start to the same date L years later. Gaps do not reset the
// total (ASSUMPTION A2).
func (s *Service) checkFixedTermCap(ctx context.Context, tx pgx.Tx, q *store.Queries, employeeID string, today time.Time) error {
	sum, err := q.SumFixedTermDays(ctx, employeeID)
	if err != nil {
		return fmt.Errorf("sum fixed-term days: %w", err)
	}
	years, err := s.policy.FixedTermMaxYears(ctx, tx, today)
	if err != nil {
		return fmt.Errorf("read fixed-term limit: %w", err)
	}
	if years < 1 {
		return fmt.Errorf("fixed-term limit of %d years is not valid", years)
	}
	earliest := sum.Earliest.Time
	limit := int(earliest.AddDate(years, 0, 0).Sub(earliest).Hours() / 24)
	if int(sum.Days) > limit {
		return unprocessable(codeFixedTermLimit, fmt.Sprintf("Total kontrak berbatas waktu %d hari melewati batas %d hari (%d tahun)", sum.Days, limit, years))
	}
	return nil
}

func mapContractWriteError(err error) error {
	switch db.ErrorCode(err) {
	case pgExclusionViolation:
		return httpx.Conflict("Kontrak bentrok dengan kontrak aktif lain", codeContractOverlap, nil)
	case pgUniqueViolation:
		return httpx.Conflict("Nomor kontrak sudah dipakai karyawan ini", "", nil)
	case pgForeignKeyViolation:
		return unprocessable(codeInactiveReference, "Jenis kontrak berubah, ulangi permintaan")
	}
	return fmt.Errorf("insert contract: %w", err)
}

// CancelContract cancels a wrong live row with a reason (BR10, BR20). The row never applies again and never
// blocks an overlap. The close of the previous row stays: HR adds the correct row next. A row that is cancelled
// already answers 409 (D12: the conditional update decides, so two parallel cancels give one success).
func (s *Service) CancelContract(ctx context.Context, id, reason string) (contract.ResponseContract, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseContract{}, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return contract.ResponseContract{}, err
	}

	var out contract.ResponseContract
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		owner, err := q.GetContractOwner(ctx, id)
		if isNoRows(err) || (err == nil && !scope.Allows(owner.CompanyID)) {
			return notFoundContract()
		}
		if err != nil {
			return fmt.Errorf("read contract owner: %w", err)
		}
		reason = strings.TrimSpace(reason)
		if n := utf8.RuneCountInString(reason); n == 0 || n > maxReasonLength {
			return httpx.Validation("Alasan pembatalan wajib diisi (1 sampai 500 karakter)", nil)
		}

		// Lock step 3: the employee row, as every write of an employee row does.
		if _, err := q.LockEmployeeForContract(ctx, owner.EmployeeID); err != nil {
			return fmt.Errorf("lock employee: %w", err)
		}
		n, err := q.CancelContract(ctx, store.CancelContractParams{Reason: reason, CancelledByAccountID: user.ID, ID: id})
		if err != nil {
			return fmt.Errorf("cancel contract: %w", err)
		}
		if n == 0 {
			return httpx.Conflict("Kontrak sudah dibatalkan", "", nil)
		}
		desc := fmt.Sprintf("Kontrak %s karyawan %s dibatalkan (kolom: status, alasan)", id, owner.EmployeeNumber)
		if err := s.activity.LogTxCompanies(ctx, tx, []string{owner.CompanyID}, activity.Update, desc); err != nil {
			return err
		}
		out, err = readContract(ctx, q, id)
		return err
	})
	return out, err
}

// ListContracts returns the rows of the employee, newest start first. Without asOf it returns every row, cancelled
// rows included. With asOf it returns only the live rows whose period holds that date (BR20).
func (s *Service) ListContracts(ctx context.Context, employeeID string, asOf *time.Time) ([]contract.ResponseContract, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return nil, err
	}
	scope, err := s.scopeOf(ctx, user)
	if err != nil {
		return nil, err
	}
	q := store.New(s.pool)
	if _, err := employeeInScope(ctx, q, scope, employeeID); err != nil {
		return nil, err
	}
	arg := store.SelectContractsParams{EmployeeID: pgtype.Text{String: employeeID, Valid: true}}
	if asOf != nil {
		arg.AsOf = pgDate(dayOf(*asOf))
	}
	rows, err := q.SelectContracts(ctx, arg)
	if err != nil {
		return nil, fmt.Errorf("list contracts: %w", err)
	}
	items := make([]contract.ResponseContract, 0, len(rows))
	for _, row := range rows {
		items = append(items, toContract(row))
	}
	return items, nil
}

// hashFields is the payload of the request hash: the body without the key, dates as text.
func (in ContractInput) hashFields() map[string]any {
	fields := map[string]any{
		"contract_type_id": in.ContractTypeID,
		"contract_number":  in.ContractNumber,
		"start_date":       in.StartDate.Format(time.DateOnly),
		"last_day":         nil,
	}
	if in.LastDay != nil {
		fields["last_day"] = in.LastDay.Format(time.DateOnly)
	}
	return fields
}

// readContract reads one row with the name of its type.
func readContract(ctx context.Context, q *store.Queries, id string) (contract.ResponseContract, error) {
	rows, err := q.SelectContracts(ctx, store.SelectContractsParams{ID: pgtype.Text{String: id, Valid: true}})
	if err != nil {
		return contract.ResponseContract{}, fmt.Errorf("read contract: %w", err)
	}
	if len(rows) == 0 {
		return contract.ResponseContract{}, pgx.ErrNoRows
	}
	return toContract(rows[0]), nil
}

func toContract(r store.SelectContractsRow) contract.ResponseContract {
	out := contract.ResponseContract{
		Id:             r.ID,
		EmployeeId:     r.EmployeeID,
		ContractType:   contract.OrganizationNamedRef{Id: r.ContractTypeID, Name: r.ContractTypeName},
		Category:       contract.ContractCategory(r.Category),
		ContractNumber: r.ContractNumber,
		StartDate:      openapi_types.Date{Time: r.StartsOn.Time},
		CreatedAt:      jsontime.Time(r.CreatedAt.Time),
	}
	if r.LastDay.Valid {
		out.LastDay = &openapi_types.Date{Time: r.LastDay.Time}
	}
	if r.CancelledAt.Valid {
		out.Cancelled = &contract.OrganizationCancelInfo{CancelledAt: jsontime.Time(r.CancelledAt.Time), Reason: r.CancelReason.String}
	}
	return out
}

// addMonths adds n months and keeps the day inside the target month: 31 January plus one month is 28 or 29 February.
func addMonths(t time.Time, n int) time.Time {
	first := time.Date(t.Year(), t.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	lastOfMonth := first.AddDate(0, 1, -1).Day()
	return first.AddDate(0, 0, min(t.Day(), lastOfMonth)-1)
}

// dayOf drops the time of day and the zone: only the calendar date counts.
func dayOf(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func pgDate(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

// unprocessable is a 422 that carries a stable machine code of api.md.
func unprocessable(code, message string) *httpx.AppError {
	e := httpx.Validation(message, nil)
	e.Code = code
	return e
}
