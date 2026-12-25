package permohonan

// The reads of the own routes (plan T50; api.md → /me/form-options, /me/requests, /me/requests/{id}, and the attachment
// URL). Nothing here writes. The detail builder requestView also answers the write routes, which return the request
// that they changed, and it is the one builder that the HR and approver reads of T51 use.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/attendanceports"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const (
	defaultListTake = 25
	maxListTake     = 100
	// attachmentURLTTL is the life of a presigned attachment URL (api.md: 60 s).
	attachmentURLTTL = 60 * time.Second
)

// typeOption maps a leave type to the option of the form. The document rule comes from the three attachment fields:
// "always" wins over a day number (leave BR11).
func typeOption(t timeoffports.LeaveType) contract.PermohonanTypeOption {
	out := contract.PermohonanTypeOption{
		Id: t.ID, Code: t.Code, Name: t.Name, Paid: t.Paid,
		AllowsHalfDay: t.AllowsHalfDay, Deducts: contract.LeaveDeducts(t.Deducts),
		MaxDaysPerRequest: t.MaxDaysPerRequest, BackdateLimitWorkDays: t.BackdateMaxWorkDays,
		DocumentRule: contract.NEVER,
	}
	switch {
	case t.AttachmentRequired:
		out.DocumentRule = contract.ALWAYS
	case t.AttachmentFromDay > 0:
		out.DocumentRule = contract.FROMNTHDAY
		from := t.AttachmentFromDay
		out.AttachmentFromDay = &from
	}
	return out
}

// formAttendanceKinds are the kinds that a form may create. OUT_OF_ZONE_REVIEW is opened by the punch only.
func formAttendanceKinds() []contract.AttendanceRequestKind {
	out := []contract.AttendanceRequestKind{}
	for _, k := range attendanceports.RequestKinds() {
		if attendanceKindFromForm(k) {
			out = append(out, contract.AttendanceRequestKind(k))
		}
	}
	return out
}

// clockText renders a local clock time as "HH:MM". A null time is nil.
func clockText(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	minutes := int(t.Microseconds / 60_000_000)
	text := fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
	return &text
}

// listWindow turns the optional page and take of a list into the page, the take, and the row offset. The offset goes to
// a 32-bit SQL parameter. When the page lies beyond that range, beyond is true and the caller answers an empty page with
// the page metadata and runs no list query: the clamped offset would show the last row of a list that is that long
// (tobp2-r2-r2-s12-F1). The multiplication cannot overflow or wrap into the first page.
func listWindow(page, take *int) (pageNo, pageTake, offset int, beyond bool) {
	p, n := 1, defaultListTake
	if page != nil && *page > 1 {
		p = *page
	}
	if take != nil && *take > 0 {
		n = min(*take, maxListTake)
	}
	if p-1 > math.MaxInt32/n {
		return p, n, math.MaxInt32, true
	}
	return p, n, (p - 1) * n, false
}

// cancellableDay is true for a day after today: a day of today or of the past cannot be cancelled (BR17).
func cancellableDay(day, today time.Time) bool { return day.After(today) }

func instant(ts pgtype.Timestamptz) *contract.PermohonanInstant {
	if !ts.Valid {
		return nil
	}
	v := jsontime.Time(ts.Time)
	return &v
}

func requiredInstant(ts pgtype.Timestamptz) contract.PermohonanInstant {
	return jsontime.Time(ts.Time)
}

func wireDate(d pgtype.Date) contract.PermohonanDate { return contract.PermohonanDate{Time: d.Time} }

func optionalDate(d pgtype.Date) *contract.PermohonanDate {
	if !d.Valid {
		return nil
	}
	v := wireDate(d)
	return &v
}

func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// ownEmployeeID reads the employee of the token account. An account with no employee reads and writes nothing (S05).
func ownEmployeeID(ctx context.Context, q *store.Queries, accountID string) (string, error) {
	id, err := q.GetEmployeeIDByAccount(ctx, pgtype.Text{String: accountID, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", httpx.Forbidden("Akun ini tidak terhubung dengan karyawan", "FORBIDDEN")
	}
	if err != nil {
		return "", fmt.Errorf("permohonan: read own employee: %w", err)
	}
	return id, nil
}

// formOptionsInput selects the employee and the date of the zone. A zero WorkDate means today.
type formOptionsInput struct {
	EmployeeID string
	WorkDate   time.Time
	ForHR      bool
}

// FormOptions lists what an employee may use in the request form: the types with their limits in force today, the
// attendance kinds, whether DAY_CHANGE is allowed, and the zone of the work location on the work date (amendment A2).
func (s *service) FormOptions(ctx context.Context, d dbtx, in formOptionsInput) (contract.ResponsePermohonanFormOptions, error) {
	reads := s.reads(d)
	emp, err := reads.Employee(ctx, in.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponsePermohonanFormOptions{}, domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	if err != nil {
		return contract.ResponsePermohonanFormOptions{}, fmt.Errorf("permohonan: read employee: %w", err)
	}
	if !emp.Active {
		return contract.ResponsePermohonanFormOptions{}, domainError(CodeEmployeeInactive, "Karyawan tidak aktif")
	}
	today, err := s.localToday(ctx, d, emp.ID)
	if err != nil {
		return contract.ResponsePermohonanFormOptions{}, err
	}
	zoneDate := today
	if !in.WorkDate.IsZero() {
		zoneDate = dateOnly(in.WorkDate)
	}
	zone, err := reads.WorkZone(ctx, emp.ID, zoneDate)
	if err != nil {
		return contract.ResponsePermohonanFormOptions{}, fmt.Errorf("permohonan: read work zone: %w", err)
	}
	types, err := s.Types.FormOptions(ctx, d, timeoffports.FormOptionsInput{EmployeeID: emp.ID, AsOf: today, ForHR: in.ForHR})
	if err != nil {
		return contract.ResponsePermohonanFormOptions{}, fmt.Errorf("permohonan: read leave types: %w", err)
	}
	answer, err := s.Work.ResolveWork(ctx, d, emp.ID, today)
	if err != nil {
		return contract.ResponsePermohonanFormOptions{}, s.workError(err)
	}
	zoneName := zone.String()
	out := contract.ResponsePermohonanFormOptions{
		AttendanceKinds:  formAttendanceKinds(),
		DayChangeAllowed: answer.Kind == plannedwork.KindFixed || answer.Kind == plannedwork.KindFlexible,
		TimeZone:         &zoneName,
		Types:            make([]contract.PermohonanTypeOption, len(types)),
	}
	for i, t := range types {
		out.Types[i] = typeOption(t)
	}
	return out, nil
}

// ListOwn lists the requests of the employee of the token, newest first.
func (s *service) ListOwn(ctx context.Context, d dbtx, accountID string, status *contract.PermohonanStatus, page, take *int) (contract.ResponsePermohonanRequestList, error) {
	q := store.New(d)
	employeeID, err := ownEmployeeID(ctx, q, accountID)
	if err != nil {
		return contract.ResponsePermohonanRequestList{}, err
	}
	pageNo, pageTake, offset, beyond := listWindow(page, take)
	var filter store.NullPermohonanStatus
	if status != nil {
		filter = store.NullPermohonanStatus{PermohonanStatus: store.PermohonanStatus(*status), Valid: true}
	}
	var rows []store.ListOwnRequestsRow
	if !beyond {
		rows, err = q.ListOwnRequests(ctx, store.ListOwnRequestsParams{
			EmployeeID: employeeID, Status: filter,
			RowLimit: int32(pageTake), RowOffset: int32(offset), //nolint:gosec // both are capped at 100 and at a page count
		})
		if err != nil {
			return contract.ResponsePermohonanRequestList{}, fmt.Errorf("permohonan: list own requests: %w", err)
		}
	}
	total, err := q.CountOwnRequests(ctx, store.CountOwnRequestsParams{EmployeeID: employeeID, Status: filter})
	if err != nil {
		return contract.ResponsePermohonanRequestList{}, fmt.Errorf("permohonan: count own requests: %w", err)
	}
	out := contract.ResponsePermohonanRequestList{
		Items: make([]contract.PermohonanRequestRow, len(rows)), Page: pageNo, Take: pageTake, Total: int(total),
	}
	for i, r := range rows {
		out.Items[i] = requestRowFields(r).view()
	}
	return out, nil
}

// requestRowFields is the row of a request list, shared by the own list and the HR list: both statements select the
// same columns, so a row converts into it directly.
type requestRowFields struct {
	ID, Reference, EmployeeID, EmployeeName string
	Kind                                    store.PermohonanKind
	Status                                  store.PermohonanStatus
	SubmittedAt                             pgtype.Timestamptz
	TypeName                                string
	StartDate, EndDate                      pgtype.Date
	Units, StepOrder                        pgtype.Int4
	StepKind                                store.NullPermohonanApproverKind
	StepApproverName                        pgtype.Text
}

// view maps a list row to the wire row.
func (r requestRowFields) view() contract.PermohonanRequestRow {
	row := contract.PermohonanRequestRow{
		Id: r.ID, Reference: r.Reference, EmployeeId: r.EmployeeID, EmployeeName: r.EmployeeName,
		Kind: contract.PermohonanKind(r.Kind), Status: contract.PermohonanStatus(r.Status),
		SubmittedAt: requiredInstant(r.SubmittedAt), StartDate: optionalDate(r.StartDate), EndDate: optionalDate(r.EndDate),
	}
	if r.TypeName != "" {
		name := r.TypeName
		row.TypeName = &name
	}
	if r.Units.Valid {
		units := int(r.Units.Int32)
		row.Units = &units
	}
	if r.StepOrder.Valid && r.StepKind.Valid {
		row.CurrentStep = &contract.PermohonanCurrentStep{
			ApproverKind: contract.PermohonanApproverKind(r.StepKind.PermohonanApproverKind),
			ApproverName: textPtr(r.StepApproverName), StepOrder: int(r.StepOrder.Int32),
		}
	}
	return row
}

// OwnDetail reads one own request. A request of another employee and a missing one give the same 404 (S05).
func (s *service) OwnDetail(ctx context.Context, d dbtx, accountID, requestID string) (contract.ResponsePermohonanRequest, error) {
	q := store.New(d)
	header, _, err := readOwnRequest(ctx, q, accountID, requestID)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	return s.requestView(ctx, d, header, viewerRequester)
}

// AttachmentURL signs a 60 second URL of an attachment of an own request. A foreign request, a missing request, and an
// attachment of another request give the same 404. The own read writes no activity line (BR22).
func (s *service) AttachmentURL(ctx context.Context, d dbtx, accountID, requestID, attachmentID string) (contract.ResponsePermohonanAttachmentUrl, error) {
	q := store.New(d)
	header, _, err := readOwnRequest(ctx, q, accountID, requestID)
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, err
	}
	return s.signAttachment(ctx, q, header.ID, attachmentID)
}

// signAttachment signs the URL of one attachment of the request. Both readers use it.
func (s *service) signAttachment(ctx context.Context, q *store.Queries, requestID, attachmentID string) (contract.ResponsePermohonanAttachmentUrl, error) {
	file, err := q.GetAttachmentOfRequest(ctx, store.GetAttachmentOfRequestParams{ID: attachmentID, RequestID: requestID})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponsePermohonanAttachmentUrl{}, domainError(CodeNotFound, "Lampiran tidak ditemukan")
	}
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, fmt.Errorf("permohonan: read attachment: %w", err)
	}
	url, err := s.Storage.PresignGet(ctx, file.StorageKey, attachmentURLTTL)
	if err != nil {
		return contract.ResponsePermohonanAttachmentUrl{}, httpx.Storage("Tautan lampiran tidak dapat dibuat", "STORAGE_ERROR")
	}
	return contract.ResponsePermohonanAttachmentUrl{Url: url, ExpiresAt: jsontime.Time(s.Now().Add(attachmentURLTTL))}, nil
}

// viewer says who reads a request detail. A named type keeps the call site readable (G09).
type viewer int

const (
	// viewerRequester is the own `/me/` read and the answer of an own write.
	viewerRequester viewer = iota
	// viewerOther is an approver or HR read.
	viewerOther
)

// OwnEmployeeID is the employee of an account. An account with no employee gets 403.
func (s *service) OwnEmployeeID(ctx context.Context, accountID string) (string, error) {
	return ownEmployeeID(ctx, store.New(s.Pool), accountID)
}

// requestView builds the detail of a request. For viewerRequester (the own `/me/` read and the answer of an own write)
// the flags can_cancel and can_resubmit and the list cancellable_days are set (S10). can_decide stays false
// here: the requester never decides the own request (BR5).
func (s *service) requestView(ctx context.Context, d dbtx, header store.PermohonanRequest, who viewer) (contract.ResponsePermohonanRequest, error) {
	q := store.New(d)
	card, err := q.GetEmployeeCard(ctx, header.EmployeeID)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, fmt.Errorf("permohonan: read employee card: %w", err)
	}
	out := contract.ResponsePermohonanRequest{
		Id: header.ID, Reference: header.Reference, Kind: contract.PermohonanKind(header.Kind), Status: contract.PermohonanStatus(header.Status),
		EmployeeId: header.EmployeeID, EmployeeName: card.FullName, EmployeeNumber: card.EmployeeNumber,
		SubmittedAt: requiredInstant(header.SubmittedAt), DecidedAt: instant(header.DecidedAt), CancelledAt: instant(header.CancelledAt),
		ExpiredAt: instant(header.ExpiredAt), Reason: textPtr(header.Reason), OnBehalfReason: textPtr(header.OnBehalfReason),
		PreviousRequestId: textPtr(header.PreviousRequestID), CancelsRequestId: textPtr(header.CancelsRequestID),
		Attachments: []contract.PermohonanAttachment{}, Steps: []contract.PermohonanStep{}, CancellableDays: []contract.PermohonanCancellationClaim{},
	}
	if header.CurrentStepOrder.Valid {
		current := int(header.CurrentStepOrder.Int32)
		out.CurrentStepOrder = &current
	}
	if header.CreatedOnBehalfBy.Valid {
		name, err := q.GetAccountEmployeeName(ctx, header.CreatedOnBehalfBy)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return contract.ResponsePermohonanRequest{}, fmt.Errorf("permohonan: read on-behalf name: %w", err)
		}
		if err == nil {
			out.CreatedOnBehalfByName = &name
		}
	}
	if out.Steps, err = s.stepViews(ctx, q, header); err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	files, err := q.ListAttachments(ctx, header.ID)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, fmt.Errorf("permohonan: list attachments: %w", err)
	}
	for _, f := range files {
		out.Attachments = append(out.Attachments, contract.PermohonanAttachment{
			Id: f.ID, Name: f.Name, Mime: contract.PermohonanAttachmentMime(f.Mime), SizeBytes: int(f.SizeBytes),
		})
	}
	today, err := s.localToday(ctx, d, header.EmployeeID)
	if err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	if err := s.fillDetail(ctx, d, q, header, today, &out); err != nil {
		return contract.ResponsePermohonanRequest{}, err
	}
	if who == viewerRequester {
		if err := s.fillOwnFlags(ctx, q, header, today, &out); err != nil {
			return contract.ResponsePermohonanRequest{}, err
		}
	}
	return out, nil
}

// stepViews maps the decision trail. due_at is set for the current waiting step only.
func (s *service) stepViews(ctx context.Context, q *store.Queries, header store.PermohonanRequest) ([]contract.PermohonanStep, error) {
	rows, err := q.ListStepViews(ctx, header.ID)
	if err != nil {
		return nil, fmt.Errorf("permohonan: list steps: %w", err)
	}
	steps := make([]contract.PermohonanStep, len(rows))
	for i, r := range rows {
		step := contract.PermohonanStep{
			StepOrder: int(r.StepOrder), ApproverKind: contract.PermohonanApproverKind(r.ApproverKind),
			Status: contract.PermohonanStepStatus(r.Status), DecidedAt: instant(r.DecidedAt), Note: textPtr(r.Note),
		}
		if r.ApproverKind == store.PermohonanApproverKindATASAN {
			step.ApproverName = textPtr(r.AtasanName)
		} else {
			step.ApproverName = textPtr(r.DeciderName)
		}
		if r.Status == store.PermohonanStepStatusWAITING && header.CurrentStepOrder.Valid && header.CurrentStepOrder.Int32 == r.StepOrder {
			step.DueAt = instant(r.DueAt)
		}
		steps[i] = step
	}
	return steps, nil
}

// fillDetail sets the one detail object of the request kind and the balance snapshot.
func (s *service) fillDetail(ctx context.Context, d dbtx, q *store.Queries, header store.PermohonanRequest, today time.Time, out *contract.ResponsePermohonanRequest) error {
	switch header.Kind {
	case store.PermohonanKindTIMEOFF:
		row, err := q.GetTimeOff(ctx, header.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read time off: %w", err)
		}
		var snap typeSnapshot
		if err := json.Unmarshal(row.TypeSnapshot, &snap); err != nil {
			return fmt.Errorf("permohonan: read type snapshot: %w", err)
		}
		out.TimeOff = &contract.PermohonanTimeOffDetail{
			LeaveTypeId: row.LeaveTypeID, TypeName: snap.Name, Deducts: contract.LeaveDeducts(snap.Deducts),
			StartDate: wireDate(row.StartDate), EndDate: wireDate(row.EndDate), DayPart: contract.PermohonanDayPart(row.DayPart), Units: int(row.Units),
		}
		if snap.Deducts != string(timeoffports.DeductsNone) {
			return s.fillBalance(ctx, d, header.EmployeeID, snap.Deducts, today, out)
		}
	case store.PermohonanKindDAYCHANGE:
		row, err := q.GetDayChange(ctx, header.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read day change: %w", err)
		}
		out.DayChange = &contract.PermohonanDayChangeDetail{
			WorkDate: wireDate(row.WorkDate), ChangeKind: contract.PermohonanDayChangeKind(row.ChangeKind),
			CustomStart: clockText(row.CustomStart), CustomEnd: clockText(row.CustomEnd),
		}
	case store.PermohonanKindATTENDANCE:
		row, err := q.GetAttendance(ctx, header.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read attendance request: %w", err)
		}
		zone, err := s.reads(d).WorkZone(ctx, header.EmployeeID, dateOnly(row.WorkDate.Time))
		if err != nil {
			return fmt.Errorf("permohonan: read work zone: %w", err)
		}
		zoneName := zone.String()
		out.Attendance = &contract.PermohonanAttendanceDetail{
			WorkDate: wireDate(row.WorkDate), OccurrenceNo: int(row.OccurrenceNo), AttendanceKind: contract.AttendanceRequestKind(row.AttendanceKind),
			ProposedIn: instant(row.ProposedIn), ProposedOut: instant(row.ProposedOut), TimeZone: &zoneName,
		}
	case store.PermohonanKindCANCELLATION:
		target, err := q.GetCancellationTarget(ctx, header.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read cancellation target: %w", err)
		}
		claims, err := q.ListCancellationClaims(ctx, header.ID)
		if err != nil {
			return fmt.Errorf("permohonan: read cancellation claims: %w", err)
		}
		detail := &contract.PermohonanCancellationDetail{
			TargetRequestId: target.TargetRequestID, TargetReference: target.TargetReference, Days: make([]contract.PermohonanCancellationClaim, len(claims)),
		}
		for i, c := range claims {
			detail.Days[i] = contract.PermohonanCancellationClaim{
				WorkDate: wireDate(c.WorkDate), DayPart: contract.PermohonanDayPart(claimPart(c.Slot)),
				Active: !c.ReleasedAt.Valid && cancellableDay(c.WorkDate.Time, today),
			}
		}
		out.Cancellation = detail
	}
	return nil
}

// fillBalance sets the balance that an approver decides on. It reads the bucket of the type as of today.
func (s *service) fillBalance(ctx context.Context, d dbtx, employeeID, bucket string, today time.Time, out *contract.ResponsePermohonanRequest) error {
	balances, err := s.Ledger.Balances(ctx, d, employeeID, today)
	if err != nil {
		return fmt.Errorf("permohonan: read balances: %w", err)
	}
	for _, b := range balances {
		if b.Bucket == bucket {
			out.Balance = &contract.PermohonanBalanceSnapshot{BalanceUnits: b.Balance, AvailableUnits: b.Available}
		}
	}
	return nil
}

// fillOwnFlags computes the flags of the requester for the caller (S10).
func (s *service) fillOwnFlags(ctx context.Context, q *store.Queries, header store.PermohonanRequest, today time.Time, out *contract.ResponsePermohonanRequest) error {
	out.CanCancel = header.Status == store.PermohonanStatusPENDING
	if header.Status == store.PermohonanStatusREJECTED && !header.PreviousRequestID.Valid && header.Kind != store.PermohonanKindCANCELLATION {
		taken, err := q.HasResubmit(ctx, pgtype.Text{String: header.ID, Valid: true})
		if err != nil {
			return fmt.Errorf("permohonan: read resubmit: %w", err)
		}
		// OUT_OF_ZONE_REVIEW is opened by the punch only: the form and the resubmit rule both leave it out (BR9).
		zoneReview := out.Attendance != nil && string(out.Attendance.AttendanceKind) == string(attendanceports.RequestOutOfZoneReview)
		out.CanResubmit = !taken && !zoneReview
	}
	if header.Status != store.PermohonanStatusAPPROVED || (header.Kind != store.PermohonanKindTIMEOFF && header.Kind != store.PermohonanKindDAYCHANGE) {
		return nil
	}
	claims, err := q.ListDayClaims(ctx, header.ID)
	if err != nil {
		return fmt.Errorf("permohonan: list claims: %w", err)
	}
	for _, c := range claims {
		if c.ReleasedAt.Valid || !cancellableDay(c.WorkDate.Time, today) {
			continue
		}
		out.CancellableDays = append(out.CancellableDays, contract.PermohonanCancellationClaim{
			WorkDate: wireDate(c.WorkDate), DayPart: contract.PermohonanDayPart(claimPart(c.Slot)), Active: true,
		})
	}
	return nil
}
