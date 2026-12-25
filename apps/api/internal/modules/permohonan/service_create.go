package permohonan

// The submit transaction of a request (plan T84; docs/modules/permohonan/flow.md → Main flow, Approver resolution).
// One db.InTx holds: the employee lock, the replay check, the shared validation, the pinned workflow with its steps,
// the header and its detail, the day claims, the hold, the attachments, the notice, and the activity line (D03, S02).
//
// Lock order: the employee lock of permohonan (7_312_003) first. The hold then takes the employee lock of leave
// (7_312_001) inside the port. No path takes them the other way round.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/storage"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/timeoffports"
)

const maxCreateKeyLength = 64

// createInput is a create request after the handler read it. The handler takes the creator account from the token and
// the requester from the token (own request) or from the body (HR on behalf). It never takes a status, units,
// approver, or step from the client (AB7, S10).
type createInput struct {
	Form             formInput
	CreatorAccountID string
	IdempotencyKey   string
}

// createdRequest is the result of a submit. Replayed is true when the key had a request already (200, not 201).
type createdRequest struct {
	Request  store.PermohonanRequest
	Steps    []store.PermohonanStep
	Replayed bool
}

// Create files a request. The same key and the same form return the first request. The same key with another form is
// 409 IDEMPOTENCY_CONFLICT (S11).
func (s *service) Create(ctx context.Context, in createInput) (createdRequest, error) {
	key := strings.TrimSpace(in.IdempotencyKey)
	if key == "" || len(key) > maxCreateKeyLength {
		return createdRequest{}, errValidation("IDEMPOTENCY_KEY", "Kunci permintaan wajib diisi dan paling panjang 64 karakter", "idempotency_key")
	}
	if in.CreatorAccountID == "" {
		return createdRequest{}, errors.New("permohonan: create without a creator account")
	}
	if _, ok := processKey(in.Form.Kind); !ok {
		return createdRequest{}, errValidation("KIND", "Jenis pengajuan tidak dikenal", "kind")
	}
	in.IdempotencyKey = key

	hash := requestHash(in.Form)
	var (
		out    createdRequest
		stored []string
		// bodyDone is true once createTx returned without an error. From then on InTx sends COMMIT, and an error
		// means the commit result is unknown: PostgreSQL can still finish it after the connection broke (D03).
		bodyDone bool
	)
	err := db.InTx(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		out, err = s.createTx(ctx, tx, in, hash, &stored)
		bodyDone = err == nil
		return err
	})
	if err != nil {
		// An object put before the failure has no row. Delete it only when the transaction surely rolled back
		// (file-upload skill: no object without a row). A private object without a row is harmless; a row without
		// an object is not, so an uncertain commit keeps the objects (tobp2-r2-r2-s9-F1). An error that
		// PostgreSQL sent for COMMIT is certain: the transaction aborted (tobp2-r3-r3-s1-F1).
		if transactionSurelyRolledBack(err, bodyDone) {
			s.deleteUnreferencedObjects(ctx, stored)
		}
		return createdRequest{}, err
	}
	return out, nil
}

// transactionSurelyRolledBack reports that no row of the submit was committed. It is true when the body failed, and when
// COMMIT got an answer from PostgreSQL that is an error or a ROLLBACK tag. A broken connection gives neither: the result
// is unknown, and the caller keeps the objects.
func transactionSurelyRolledBack(err error, bodyDone bool) bool {
	if !bodyDone {
		return true
	}
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		return true
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return false
	}
	return !commitOutcomeUnknownCode(pgErr.Code)
}

// commitOutcomeUnknownCode reports an SQLSTATE that does not prove a rollback. The server may have committed before it
// reported one of them (tobp2-r4-r4-s0-F1, tobp2-r5-r5-s0-F1). The explicit code is 40003 (statement_completion_unknown,
// class 40 transaction rollback). The classes are 08 (connection exception, with 08007 transaction_resolution_unknown),
// 57 (operator intervention), 58 (system error), and XX (internal error).
func commitOutcomeUnknownCode(code string) bool {
	if code == "40003" {
		return true
	}
	return strings.HasPrefix(code, "08") || strings.HasPrefix(code, "57") || strings.HasPrefix(code, "58") || strings.HasPrefix(code, "XX")
}

// deleteUnreferencedObjects deletes the objects of a failed submit that no attachment row points to. A commit whose
// result the client never saw (a lost connection) can leave the rows in place, and a delete would break them
// (D03, tobp2-r1-r1-s25-F1). When the read of the rows fails too, nothing is deleted: a private object without a row
// is harmless, a row without an object is not.
func (s *service) deleteUnreferencedObjects(ctx context.Context, keys []string) {
	if len(keys) == 0 {
		return
	}
	detached := context.WithoutCancel(ctx)
	referenced, err := store.New(s.Pool).ListReferencedAttachmentKeys(detached, keys)
	if err != nil {
		return
	}
	for _, key := range keys {
		if slices.Contains(referenced, key) {
			continue
		}
		// A failed delete leaves an unreferenced private object. Nothing points at it.
		_ = s.Storage.Delete(detached, key)
	}
}

func (s *service) createTx(ctx context.Context, tx pgx.Tx, in createInput, hash string, stored *[]string) (createdRequest, error) {
	f := in.Form
	q := store.New(tx)
	if err := q.LockEmployeeRequests(ctx, f.EmployeeID); err != nil {
		return createdRequest{}, fmt.Errorf("permohonan: lock employee: %w", err)
	}

	// The replay check runs under the lock, before any state guard: a parallel first attempt that finished while this
	// one waited is found here (S11).
	prior, err := q.GetRequestByCreateKey(ctx, store.GetRequestByCreateKeyParams{CreatedByAccountID: in.CreatorAccountID, IdempotencyKey: in.IdempotencyKey})
	switch {
	case err == nil:
		return s.replay(ctx, q, prior, hash)
	case !errors.Is(err, pgx.ErrNoRows):
		return createdRequest{}, fmt.Errorf("permohonan: read create key: %w", err)
	}

	requester, err := q.GetEmployeeAccount(ctx, f.EmployeeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return createdRequest{}, domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	if err != nil {
		return createdRequest{}, fmt.Errorf("permohonan: read requester account: %w", err)
	}
	if err := checkCreator(f, in.CreatorAccountID, requester.AccountID.String); err != nil {
		return createdRequest{}, err
	}
	if f.Kind != store.PermohonanKindTIMEOFF && len(f.Attachments) > 0 {
		return createdRequest{}, domainError(CodeAttachmentInvalid, "Jenis pengajuan ini tidak menerima lampiran")
	}

	if err := checkResubmitParent(ctx, q, f); err != nil {
		return createdRequest{}, err
	}
	checked, err := s.validate(ctx, tx, f)
	if err != nil {
		return createdRequest{}, err
	}

	process, _ := processKey(f.Kind)
	wf, err := approval.EffectiveWorkflow(ctx, tx, process, &checked.Employee.CompanyID, checked.Today)
	if errors.Is(err, approval.ErrNoWorkflow) {
		return createdRequest{}, domainError(CodeNoWorkflow, "Alur persetujuan untuk jenis pengajuan ini belum diatur")
	}
	if err != nil {
		return createdRequest{}, fmt.Errorf("permohonan: read workflow: %w", err)
	}
	creatorEmployee, err := q.GetEmployeeIDByAccount(ctx, db.TextOrNull(in.CreatorAccountID))
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return createdRequest{}, fmt.Errorf("permohonan: read creator employee: %w", err)
	}
	plan, err := s.planSteps(ctx, tx, wf, checked, creatorEmployee)
	if err != nil {
		return createdRequest{}, err
	}
	current, ok := firstWaiting(plan)
	if !ok {
		// PlanSteps always leaves one waiting step. Fail closed if that ever changes.
		return createdRequest{}, errors.New("permohonan: the plan has no waiting step")
	}

	header, err := s.insertHeader(ctx, q, in, hash, checked, wf.VersionID, current.Order)
	if err != nil {
		return createdRequest{}, err
	}
	if err := insertDetail(ctx, q, header, checked); err != nil {
		return createdRequest{}, err
	}
	if err := insertSteps(ctx, q, header.ID, plan, current, s.Now()); err != nil {
		return createdRequest{}, err
	}
	if err := insertClaims(ctx, q, header, checked.Days); err != nil {
		return createdRequest{}, err
	}
	if err := s.hold(ctx, tx, header, checked); err != nil {
		return createdRequest{}, err
	}
	if err := s.storeAttachments(ctx, q, header.ID, f.Attachments, stored); err != nil {
		return createdRequest{}, err
	}

	creatorAccounts := []string{in.CreatorAccountID, requester.AccountID.String}
	if err := s.notifyFirstApprover(ctx, tx, header, current, requester.FullName, creatorAccounts); err != nil {
		return createdRequest{}, err
	}
	if err := s.Activity.LogTx(ctx, tx, activity.Create, submitDescription(header, requester.FullName, f.OnBehalf)); err != nil {
		return createdRequest{}, err
	}

	steps, err := q.ListSteps(ctx, header.ID)
	if err != nil {
		return createdRequest{}, fmt.Errorf("permohonan: list steps: %w", err)
	}
	return createdRequest{Request: header, Steps: steps}, nil
}

// replay returns the stored request of a key. Another form on the same key is 409 (S11).
func (s *service) replay(ctx context.Context, q *store.Queries, prior store.PermohonanRequest, hash string) (createdRequest, error) {
	if prior.RequestHash != hash {
		return createdRequest{}, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk pengajuan lain")
	}
	steps, err := q.ListSteps(ctx, prior.ID)
	if err != nil {
		return createdRequest{}, fmt.Errorf("permohonan: list steps: %w", err)
	}
	return createdRequest{Request: prior, Steps: steps, Replayed: true}, nil
}

// checkCreator keeps the own-row rule (BR11, S05). The handler already took the employee from the token, and the
// service checks it again. HR never files for the own account.
func checkCreator(f formInput, creatorAccount, requesterAccount string) error {
	if f.OnBehalf {
		if requesterAccount == creatorAccount {
			return httpx.Forbidden("HR tidak dapat mengajukan atas nama akun sendiri", "")
		}
		return nil
	}
	if requesterAccount != creatorAccount {
		return domainError(CodeNotFound, "Karyawan tidak ditemukan")
	}
	return nil
}

func firstWaiting(plan []approval.PlannedStep) (approval.PlannedStep, bool) {
	for _, p := range plan {
		if p.Status == approval.StepWaiting {
			return p, true
		}
	}
	return approval.PlannedStep{}, false
}

// planSteps copies the steps of the pinned version for the requester (BR3, BR4, BR5). The Atasan is the Atasan of
// the requester, never of the creator (S05). An Atasan who is the creator is hidden from PlanSteps, so the step is
// SKIPPED and the HR fallback runs; the skipped step still keeps that Atasan (AC35).
func (s *service) planSteps(ctx context.Context, d dbtx, wf approval.Workflow, c checkedRequest, creatorEmployeeID string) ([]approval.PlannedStep, error) {
	managers := approval.PlacementManagers(d)
	if s.Managers != nil {
		managers = s.Managers(d)
	}
	var seen string
	resubmit := c.Form.PreviousRequestID != ""
	reader := func(ctx context.Context, employeeID string, date time.Time) (string, bool, error) {
		if resubmit {
			// BR9: a resubmit drops the ATASAN steps. A skipped step with no Atasan sends it to the key steps, and
			// PlanSteps adds the HR step when none is left.
			return "", false, nil
		}
		manager, found, err := managers(ctx, employeeID, date)
		if err != nil || !found {
			return "", false, err
		}
		seen = manager
		if creatorEmployeeID != "" && manager == creatorEmployeeID {
			return "", false, nil
		}
		return manager, true, nil
	}
	plan, err := approval.PlanSteps(ctx, reader, approval.PlanInput{
		Workflow: wf, SubjectEmployeeID: c.Employee.ID, OnDate: c.Today, HRStepKey: approval.HRStepPermohonan,
	})
	if errors.Is(err, approval.ErrNoSteps) {
		return nil, domainError(CodeNoWorkflow, "Alur persetujuan untuk jenis pengajuan ini belum memiliki langkah")
	}
	if err != nil {
		return nil, fmt.Errorf("permohonan: plan steps: %w", err)
	}
	if resubmit {
		// BR9, flow.md rule 4: a resubmit keeps no ATASAN step, not even a skipped one. PlanSteps already added the
		// HR step when no key step was left (tobp2-r1-r1-s25-F2).
		plan = slices.DeleteFunc(plan, func(p approval.PlannedStep) bool { return p.ApproverKind == approval.KindAtasan })
	}
	for i := range plan {
		p := &plan[i]
		if p.ApproverKind == approval.KindAtasan && p.Status == approval.StepSkipped && p.ApproverEmployeeID == "" {
			p.ApproverEmployeeID = seen
		}
	}
	return plan, nil
}

func (s *service) insertHeader(ctx context.Context, q *store.Queries, in createInput, hash string, c checkedRequest, versionID string, currentStep int) (store.PermohonanRequest, error) {
	params := store.InsertRequestParams{
		EmployeeID:         c.Employee.ID,
		CompanyID:          c.Employee.CompanyID,
		Kind:               in.Form.Kind,
		CurrentStepOrder:   pgtype.Int4{Int32: int32(currentStep), Valid: true}, //nolint:gosec // a step order is at most 11
		WorkflowVersionID:  versionID,
		SubmitDate:         pgDate(c.Today),
		Reason:             db.TextOrNull(in.Form.Reason),
		PreviousRequestID:  db.TextOrNull(in.Form.PreviousRequestID),
		CreatedByAccountID: in.CreatorAccountID,
		IdempotencyKey:     in.IdempotencyKey,
		RequestHash:        hash,
	}
	if in.Form.OnBehalf {
		params.CreatedOnBehalfBy = db.TextOrNull(in.CreatorAccountID)
		params.OnBehalfReason = db.TextOrNull(in.Form.OnBehalfReason)
	}
	row, err := insertRequest(ctx, q, params, randomReference)
	if isUniqueViolation(err, constraintCreateKey) {
		// The key of another employee of the same creator: the form differs, so the key is a reuse.
		return store.PermohonanRequest{}, domainError(CodeIdempotencyConflict, "Kunci permintaan sudah dipakai untuk pengajuan lain")
	}
	if isUniqueViolation(err, constraintResubmitOnce) {
		// The employee lock makes this rare. The index still guards a second resubmit of one parent (BR9, D03).
		return store.PermohonanRequest{}, domainError(CodeResubmitLimit, "Pengajuan ini sudah pernah diajukan ulang satu kali")
	}
	if err != nil {
		return store.PermohonanRequest{}, fmt.Errorf("permohonan: insert request: %w", err)
	}
	return row, nil
}

// typeSnapshot is the leave type as the approver saw it (BR12). A later change of the type does not change a request.
type typeSnapshot struct {
	Code                string `json:"code"`
	Name                string `json:"name"`
	Deducts             string `json:"deducts"`
	CountBasis          string `json:"count_basis"`
	AllowsHalfDay       bool   `json:"allows_half_day"`
	ExcusesAttendance   bool   `json:"excuses_attendance"`
	AttachmentRequired  bool   `json:"attachment_required"`
	AttachmentAllowed   bool   `json:"attachment_allowed"`
	MaxDaysPerRequest   int    `json:"max_days_per_request"`
	BackdateMaxWorkDays int    `json:"backdate_max_work_days"`
	AttachmentFromDay   int    `json:"attachment_from_day"`
}

func insertDetail(ctx context.Context, q *store.Queries, header store.PermohonanRequest, c checkedRequest) error {
	f := c.Form
	switch f.Kind {
	case store.PermohonanKindTIMEOFF:
		t := c.Type
		raw, err := json.Marshal(typeSnapshot{
			Code: t.Code, Name: t.Name, Deducts: string(t.Deducts), CountBasis: string(t.CountBasis), AllowsHalfDay: t.AllowsHalfDay,
			ExcusesAttendance: t.ExcusesAttendance, AttachmentRequired: t.AttachmentRequired, AttachmentAllowed: t.AttachmentAllowed, MaxDaysPerRequest: t.MaxDaysPerRequest,
			BackdateMaxWorkDays: t.BackdateMaxWorkDays, AttachmentFromDay: t.AttachmentFromDay,
		})
		if err != nil {
			return fmt.Errorf("permohonan: type snapshot: %w", err)
		}
		start := dateOnly(f.StartDate)
		end := start
		if !f.EndDate.IsZero() {
			end = dateOnly(f.EndDate)
		}
		part := f.DayPart
		if part == "" {
			part = store.PermohonanDayPartFULL
		}
		_, err = q.InsertTimeOff(ctx, store.InsertTimeOffParams{
			RequestID: header.ID, LeaveTypeID: t.ID, TypeSnapshot: raw, StartDate: pgDate(start), EndDate: pgDate(end),
			DayPart: part, Units: int32(c.Units), //nolint:gosec // units are bounded by maxRequestDates
		})
		return wrapDetail(err)
	case store.PermohonanKindDAYCHANGE:
		params := store.InsertDayChangeParams{RequestID: header.ID, WorkDate: pgDate(f.WorkDate), ChangeKind: f.ChangeKind}
		if f.ChangeKind == dayChangeCustom {
			start, _ := parseClock(f.CustomStart) // checked by inspectDayChange
			end, _ := parseClock(f.CustomEnd)
			params.CustomStart, params.CustomEnd = clockValue(start), clockValue(end)
		}
		_, err := q.InsertDayChange(ctx, params)
		return wrapDetail(err)
	case store.PermohonanKindATTENDANCE:
		_, err := q.InsertAttendance(ctx, store.InsertAttendanceParams{
			RequestID: header.ID, EmployeeID: header.EmployeeID, WorkDate: pgDate(f.WorkDate),
			// The partial unique index of BR10 allows one open request per employee, date, and sub-kind, so a
			// first submit is always occurrence 1. A later sub-kind rule would change this value.
			OccurrenceNo:   1,
			AttendanceKind: store.AttendanceRequestKind(f.AttendanceKind),
			ProposedIn:     instantValue(f.ProposedIn), ProposedOut: instantValue(f.ProposedOut),
		})
		if isUniqueViolation(err, constraintAttendanceOpen) {
			return domainError(CodeDuplicateRequest, "Sudah ada pengajuan terbuka untuk tanggal dan jenis ini")
		}
		return wrapDetail(err)
	default:
		return fmt.Errorf("permohonan: no detail for kind %q", f.Kind)
	}
}

func wrapDetail(err error) error {
	if err != nil {
		return fmt.Errorf("permohonan: insert detail: %w", err)
	}
	return nil
}

func clockValue(minutes int) pgtype.Time {
	return pgtype.Time{Microseconds: int64(minutes) * 60 * 1_000_000, Valid: true}
}

func instantValue(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

// insertSteps writes the planned steps and opens the current one: the limit of the step gives its due time (BR21).
func insertSteps(ctx context.Context, q *store.Queries, requestID string, plan []approval.PlannedStep, current approval.PlannedStep, now time.Time) error {
	// One statement for all steps (D09). An empty string is a null column in the query.
	params := store.InsertStepsParams{RequestID: requestID}
	for _, p := range plan {
		kind, permission := string(store.PermohonanApproverKindKEY), p.ApproverPermission
		if p.ApproverKind == approval.KindAtasan {
			kind, permission = string(store.PermohonanApproverKindATASAN), ""
		}
		status := store.PermohonanStepStatusWAITING
		if p.Status == approval.StepSkipped {
			status = store.PermohonanStepStatusSKIPPED
		}
		params.StepOrders = append(params.StepOrders, int32(p.Order)) //nolint:gosec // a step order is at most 11
		params.ApproverKinds = append(params.ApproverKinds, kind)
		params.ApproverPermissions = append(params.ApproverPermissions, permission)
		params.ResolvedApproverEmployeeIds = append(params.ResolvedApproverEmployeeIds, p.ApproverEmployeeID)
		params.Statuses = append(params.Statuses, string(status))
	}
	if err := q.InsertSteps(ctx, params); err != nil {
		return fmt.Errorf("permohonan: insert steps: %w", err)
	}
	due := now.UTC().Add(time.Duration(current.TimeLimitHours) * time.Hour)
	if _, err := q.ActivateStep(ctx, store.ActivateStepParams{
		RequestID: requestID, StepOrder: int32(current.Order), //nolint:gosec // a step order is at most 11
		Moment: pgtype.Timestamptz{Time: now.UTC(), Valid: true}, DueAt: pgtype.Timestamptz{Time: due, Valid: true},
	}); err != nil {
		return fmt.Errorf("permohonan: activate step %d: %w", current.Order, err)
	}
	return nil
}

// insertClaims writes one claim per day. The exclusion constraint is the authority on an overlap (BR15, D13): a race
// that the read of the validation did not see ends here with 422.
func insertClaims(ctx context.Context, q *store.Queries, header store.PermohonanRequest, days []claimDay) error {
	// One statement for all days (D09).
	params := store.InsertDayClaimsParams{RequestID: header.ID, EmployeeID: header.EmployeeID}
	for _, day := range days {
		lower, upper, err := daySlotBounds(day.Part)
		if err != nil {
			return err
		}
		params.WorkDates = append(params.WorkDates, pgDate(day.Date))
		params.SlotLowers = append(params.SlotLowers, lower)
		params.SlotUppers = append(params.SlotUppers, upper)
	}
	if err := q.InsertDayClaims(ctx, params); err != nil {
		if isDayOverlap(err) {
			return domainError(CodeOverlap, "Tanggal ini sudah dipakai pengajuan lain")
		}
		return fmt.Errorf("permohonan: insert day claims: %w", err)
	}
	return nil
}

// hold asks leave to protect the units (BR16). A type that deducts nothing makes no call. An *httpx.AppError of the
// port, such as 422 INSUFFICIENT_BALANCE, goes to the client unchanged; any other error is a failure (500).
func (s *service) hold(ctx context.Context, tx dbtx, header store.PermohonanRequest, c checkedRequest) error {
	if c.Form.Kind != store.PermohonanKindTIMEOFF || c.Type.Deducts == timeoffports.DeductsNone {
		return nil
	}
	_, err := s.Ledger.Hold(ctx, tx, timeoffports.HoldInput{
		RequestID: header.ID, EmployeeID: header.EmployeeID, Bucket: string(c.Type.Deducts), Units: c.Units, AsOf: c.Today,
		ActorAccountID: header.CreatedByAccountID,
	})
	var app *httpx.AppError
	if errors.As(err, &app) {
		return app
	}
	if err != nil {
		return fmt.Errorf("permohonan: hold units: %w", err)
	}
	return nil
}

// storeAttachments puts each object and then writes its row (file-upload skill). The key is random and holds the
// request id, never the file name. A key goes to stored at once, so Create deletes it when the transaction fails.
func (s *service) storeAttachments(ctx context.Context, q *store.Queries, requestID string, files []attachmentInput, stored *[]string) error {
	if len(files) == 0 {
		return nil
	}
	if s.Storage == nil {
		return errors.New("permohonan: no storage is wired for attachments")
	}
	// The objects go first, one put per file. The rows follow in one statement (D09).
	params := store.InsertAttachmentsParams{RequestID: requestID}
	for i, file := range files {
		key := storage.GenerateKey("permohonan", requestID, attachmentExt(file.ContentType))
		if err := s.Storage.Put(ctx, key, file.Data, file.ContentType); err != nil {
			return fmt.Errorf("permohonan: store attachment: %w", err)
		}
		*stored = append(*stored, key)
		params.Positions = append(params.Positions, int16(i+1)) //nolint:gosec // at most 3 files (checkAttachments)
		params.StorageKeys = append(params.StorageKeys, key)
		params.Names = append(params.Names, cleanAttachmentName(file.Name))
		params.Mimes = append(params.Mimes, file.ContentType)
		params.Sizes = append(params.Sizes, int32(len(file.Data))) //nolint:gosec // at most 5 MiB
	}
	if err := q.InsertAttachments(ctx, params); err != nil {
		return fmt.Errorf("permohonan: insert attachments: %w", err)
	}
	return nil
}
