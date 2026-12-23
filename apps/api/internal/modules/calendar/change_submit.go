package calendar

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/calendar/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// requestLockNamespace is the first key of the submit idempotency lock (data.md → Locks). The registry in
// backend-database → queries.md → Lock namespace registry owns the number. The second key is the account id, a
// colon, and the lower-case key.
//
// Lock order of a submit (D14): the account row `FOR KEY SHARE`, then this lock, then the calendar lock
// (7_308_001). No other path takes this lock, and no path takes the calendar lock and then this one, so the two
// advisory locks cannot close a cycle. The approval, the expiry, and the reconcile take the calendar lock first
// and never this one.
const requestLockNamespace int32 = 7_308_002

// Error codes of api.md → Error codes that a submit raises.
const (
	codeIdempotencyReused = "IDEMPOTENCY_KEY_REUSED"
	codeNoApprovalFlow    = "NO_APPROVAL_FLOW"
	codeConflict          = "CONFLICT"
	kindDayType           = "day_type"
	kindEmployeeType      = "employee_type"
)

// ChangeNotifier queues the notification that a request waits for its first step (BR17). The submit calls it with
// the transaction that holds the request, so the notification job and the request commit together or not at all
// (J02). An error from it rolls the submit back. T16 supplies the River-backed implementation.
type ChangeNotifier interface {
	ChangeSubmitted(ctx context.Context, tx pgx.Tx, event ChangeSubmittedEvent) error
}

// ChangeSubmittedEvent is what the notifier needs. FirstStep is the step that waits now.
type ChangeSubmittedEvent struct {
	ChangeID   string
	CalendarID string
	CompanyID  string
	MakerID    string
	FirstStep  ChangeStep
}

// WithNotifier sets the notifier of new requests and returns the service.
func (s *Service) WithNotifier(n ChangeNotifier) *Service {
	s.notifier = n
	return s
}

// ChangeStep is one copied step of a request.
type ChangeStep struct {
	Order                int
	ApproverPermission   string
	EscalationPermission *string
	TimeLimitHours       *int
	Status               string
	DueAt                *time.Time
}

// Change is a request as the submit returns it.
type Change struct {
	ID                string
	CalendarID        string
	Status            string
	Origin            string
	Reason            string
	WorkflowVersionID string
	SubmittedAt       time.Time
	ItemCount         int
	Steps             []ChangeStep
}

// SubmitChangeInput is the body of a submit (api.md endpoint 9).
type SubmitChangeInput struct {
	CalendarID     string
	Reason         string
	IdempotencyKey string
	Items          []ChangeItemInput
}

// SubmitChange files a change request for a calendar of the actor's access list (BR4). Nothing applies before the
// final approval. In one transaction it writes the request, its items, the copied steps of the effective workflow
// (frozen here, BR6), the idempotency row, the activity log line (BR20), and the notification job (J02).
//
// The same key with the same body returns the first request, also when a date has begun since or the flow has
// changed (the replay check runs before every state guard, L232). The same key with another body answers 409
// IDEMPOTENCY_KEY_REUSED (S11). An item that touches a date that has begun at a location of the company answers
// 422 (BR8), and an item that puts a second live entry on a date for one employee type answers 409 CONFLICT
// (BR10). A flow with no step answers 422 NO_APPROVAL_FLOW.
func (s *Service) SubmitChange(ctx context.Context, in SubmitChangeInput) (Change, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Change{}, err
	}
	key := strings.ToLower(strings.TrimSpace(in.IdempotencyKey))
	if key == "" || len(key) > maxKeyLength {
		return Change{}, fieldIssue("idempotency_key", "Kunci permintaan wajib diisi dan paling panjang 64 karakter")
	}
	reason := strings.TrimSpace(in.Reason)
	if n := utf8.RuneCountInString(reason); n < 1 || n > maxReasonRunes {
		return Change{}, fieldIssue("reason", fmt.Sprintf("Alasan harus 1 sampai %d karakter", maxReasonRunes))
	}
	items, err := validateItems(in.Items)
	if err != nil {
		return Change{}, err
	}

	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Change{}, err
	}
	cal, err := store.New(s.pool).GetCalendarRow(ctx, in.CalendarID)
	if isNoRows(err) || (err == nil && !scope.Allows(cal.CompanyID)) {
		return Change{}, notFoundCalendar()
	}
	if err != nil {
		return Change{}, err
	}

	hash, err := requestHash(in.CalendarID, reason, items)
	if err != nil {
		return Change{}, err
	}
	req := submitRequest{accountID: user.ID, key: key, hash: hash}
	if first, err := req.replay(ctx, store.New(s.pool)); err != nil || first != nil {
		return derefChange(first), err
	}

	var out Change
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if _, err := q.LockAccountForRequest(ctx, user.ID); err != nil {
			if isNoRows(err) {
				return httpx.Unauthorized("", "")
			}
			return fmt.Errorf("lock request account: %w", err)
		}
		if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{Namespace: requestLockNamespace, RequestKey: user.ID + ":" + key}); err != nil {
			return fmt.Errorf("take request lock: %w", err)
		}
		// A parallel submit with the same key finished while this one waited for the lock: replay it.
		if first, err := req.replay(ctx, q); err != nil || first != nil {
			out = derefChange(first)
			return err
		}
		// The calendar lock comes before any read that the BR8 and BR10 checks use (data.md → Locks), so an
		// approval that applies entries cannot change the state between the check and the insert.
		if err := q.TakeCalendarLock(ctx, store.TakeCalendarLockParams{Namespace: calendarLockNamespace, CalendarID: in.CalendarID}); err != nil {
			return fmt.Errorf("take calendar lock: %w", err)
		}
		if err := s.checkItemsAgainstState(ctx, q, cal.CompanyID, in.CalendarID, items); err != nil {
			return err
		}
		wf, err := approval.EffectiveWorkflow(ctx, tx, hrsettings.ProcessCalendarChangeApproval, &cal.CompanyID, s.businessToday())
		noFlow := errors.Is(err, approval.ErrNoWorkflow)
		if err != nil && !noFlow {
			return err
		}
		if noFlow || len(wf.Steps) == 0 {
			return &httpx.AppError{
				Status: 422, Class: "ValidationError", Code: codeNoApprovalFlow,
				Message: "Alur persetujuan perubahan kalender belum diatur untuk perusahaan ini",
			}
		}

		out, err = s.insertChange(ctx, tx, newChange{
			UserID: user.ID, CalendarID: in.CalendarID, CalendarName: cal.Name, CompanyID: cal.CompanyID, Reason: reason,
			Key: key, Hash: hash, Items: items, Workflow: wf,
		})
		return err
	})
	return out, err
}

// newChange is what insertChange writes: one request with its items, its copied steps, and its idempotency row.
type newChange struct {
	UserID, CalendarID, CalendarName, CompanyID, Reason, Key string
	Hash                                                     []byte
	Items                                                    []changeItem
	Workflow                                                 approval.Workflow
	// ActorEmail names the maker in the activity log when the context has no request user (the import job). Empty
	// means that the context holds the request user.
	ActorEmail string
	// Via is added to the activity line, for example "import" (BR52). Empty adds nothing.
	Via string
}

// insertChange writes a request in the caller's transaction: the request, its items, the copied steps of the
// workflow (frozen here, BR6), the idempotency row, the notification job (J02), and the activity line (BR20). The
// manual submit and the import job both call it, so a request of either way is the same (BR40).
func (s *Service) insertChange(ctx context.Context, tx pgx.Tx, p newChange) (Change, error) {
	q := store.New(tx)
	now := s.now()
	change, err := q.InsertChange(ctx, store.InsertChangeParams{
		CalendarID: p.CalendarID, MakerAccountID: pgtype.Text{String: p.UserID, Valid: true}, Reason: p.Reason,
		WorkflowVersionID: p.Workflow.VersionID, SubmittedAt: pgtype.Timestamptz{Time: now, Valid: true},
	})
	if err != nil {
		return Change{}, fmt.Errorf("insert change: %w", err)
	}
	// At most 100 items and 10 steps, in the one transaction (D03); each row is a plain insert.
	for i, it := range p.Items {
		if err := q.InsertChangeItem(ctx, itemParams(change.ID, i+1, it)); err != nil {
			return Change{}, fmt.Errorf("insert change item %d: %w", i+1, err)
		}
	}
	for i, step := range p.Workflow.Steps {
		if err := q.InsertChangeStep(ctx, stepParams(change.ID, p.UserID, step, i == 0, now)); err != nil {
			return Change{}, fmt.Errorf("insert change step %d: %w", step.Order, err)
		}
	}
	if err := q.InsertCalendarRequest(ctx, store.InsertCalendarRequestParams{
		AccountID: p.UserID, IdempotencyKey: p.Key, RequestHash: p.Hash, ChangeID: change.ID,
	}); err != nil {
		return Change{}, fmt.Errorf("insert calendar request: %w", err)
	}
	out, err := readChange(ctx, q, change.ID)
	if err != nil {
		return Change{}, err
	}
	if s.notifier != nil {
		event := ChangeSubmittedEvent{ChangeID: change.ID, CalendarID: p.CalendarID, CompanyID: p.CompanyID, MakerID: p.UserID, FirstStep: out.Steps[0]}
		if err := s.notifier.ChangeSubmitted(ctx, tx, event); err != nil {
			return Change{}, fmt.Errorf("queue the submit notification: %w", err)
		}
	}
	description := submitDescription(p.CalendarName, p.Items)
	if p.Via != "" {
		description += " via " + p.Via
	}
	if p.ActorEmail != "" {
		return out, s.activity.LogAsTx(ctx, tx, p.ActorEmail, "", activity.Create, description)
	}
	return out, s.activity.LogTx(ctx, tx, activity.Create, description)
}

// submitRequest is the identity of one submit for the replay (S11). The key is lower case in the lock, the lookup,
// the stored row, and the hash (L469).
type submitRequest struct {
	accountID string
	key       string
	hash      []byte
}

// replay returns the first request of the key when it exists, nil when the key is new, and 409
// IDEMPOTENCY_KEY_REUSED when the key was used with another body.
func (r submitRequest) replay(ctx context.Context, q *store.Queries) (*Change, error) {
	row, err := q.GetCalendarRequest(ctx, store.GetCalendarRequestParams{AccountID: r.accountID, IdempotencyKey: r.key})
	if isNoRows(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get calendar request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return nil, httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", codeIdempotencyReused, nil)
	}
	first, err := readChange(ctx, q, row.ChangeID)
	if err != nil {
		return nil, err
	}
	return &first, nil
}

func derefChange(c *Change) Change {
	if c == nil {
		return Change{}
	}
	return *c
}

// requestHash is the SHA-256 of the canonical body: the calendar, the trimmed reason, and the normalized items. It
// does not hold the key, so the same key on another body is a reuse. Two bodies that differ only in the spaces
// around a text, or in the order of the employee types, are the same body.
func requestHash(calendarID, reason string, items []changeItem) ([]byte, error) {
	raw, err := json.Marshal(struct {
		CalendarID string       `json:"calendar_id"`
		Reason     string       `json:"reason"`
		Items      []changeItem `json:"items"`
	}{calendarID, reason, items})
	if err != nil {
		return nil, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(raw)
	return sum[:], nil
}

// checkItemsAgainstState reads the calendar under the calendar lock and checks the items on the current state:
// the entries that CHANGE, MOVE, and REMOVE name are live entries of this calendar (422), no touched date has
// begun at an active location of the company (BR8, 422), the day types and employee types exist and are active
// (BR3, 422), and no live entries of one employee type share a date after the request (BR10, 409).
func (s *Service) checkItemsAgainstState(ctx context.Context, q *store.Queries, companyID, calendarID string, items []changeItem) error {
	var entryIDs []string
	var newDates []pgtype.Date
	dayTypes, employeeTypes := map[string]bool{}, map[string]bool{}
	for _, it := range items {
		if it.EntryID != "" {
			entryIDs = append(entryIDs, it.EntryID)
		}
		if it.Action == ActionAdd || it.Action == ActionMove {
			newDates = append(newDates, dateArg(it.date()))
		}
		if it.DayTypeID != "" {
			dayTypes[it.DayTypeID] = true
		}
		for _, id := range it.EmployeeTypes {
			employeeTypes[id] = true
		}
	}

	// The entries that the items name give the dates that CHANGE, MOVE, and REMOVE touch.
	entryDates := map[string]time.Time{}
	if len(entryIDs) > 0 {
		rows, err := q.ListLiveEntryScopes(ctx, store.ListLiveEntryScopesParams{CalendarID: calendarID, Dates: []pgtype.Date{}, EntryIds: entryIDs})
		if err != nil {
			return fmt.Errorf("list entries of the items: %w", err)
		}
		for _, r := range rows {
			entryDates[r.EntryID] = dayOf(r.EntryDate)
		}
	}
	dates := slices.Clone(newDates)
	for i, it := range items {
		if it.EntryID == "" {
			continue
		}
		date, live := entryDates[it.EntryID]
		if !live {
			return itemIssue(i, "entry_id", "Entri tidak ditemukan di kalender ini atau sudah dibatalkan")
		}
		dates = append(dates, dateArg(date))
	}

	begun, err := s.mostAdvancedLocalDate(ctx, q, companyID)
	if err != nil {
		return err
	}
	for i, it := range items {
		if it.EntryDate != "" && !it.date().After(begun) {
			return itemIssue(i, "entry_date", fmt.Sprintf("Tanggal %s sudah dimulai di salah satu lokasi perusahaan", it.EntryDate))
		}
		if date, ok := entryDates[it.EntryID]; ok && it.EntryID != "" && !date.After(begun) {
			return itemIssue(i, "entry_id", fmt.Sprintf("Tanggal entri %s sudah dimulai di salah satu lokasi perusahaan", date.Format(time.DateOnly)))
		}
	}

	if err := s.checkListItems(ctx, q, items, kindDayType, dayTypes, "day_type_id", "Tipe hari tidak ditemukan atau tidak aktif"); err != nil {
		return err
	}
	if err := s.checkListItems(ctx, q, items, kindEmployeeType, employeeTypes, "employee_type_ids", "Tipe karyawan tidak ditemukan atau tidak aktif"); err != nil {
		return err
	}

	live, err := q.ListLiveEntryScopes(ctx, store.ListLiveEntryScopesParams{CalendarID: calendarID, Dates: dates, EntryIds: []string{}})
	if err != nil {
		return fmt.Errorf("list live entries of the dates: %w", err)
	}
	if item, date, found := findOverlap(items, groupEntries(live)); found {
		return httpx.Conflict(
			fmt.Sprintf("Item %d bertabrakan: tanggal %s sudah punya entri untuk tipe karyawan yang sama", item+1, date.Format(time.DateOnly)),
			codeConflict, nil)
	}
	return nil
}

// mostAdvancedLocalDate is the latest local date among the active locations of the company, each in its own time
// zone (BR8). A company with no active location uses the business zone.
func (s *Service) mostAdvancedLocalDate(ctx context.Context, q *store.Queries, companyID string) (time.Time, error) {
	zones, err := q.ListActiveLocationZones(ctx, companyID)
	if err != nil {
		return time.Time{}, fmt.Errorf("list location zones: %w", err)
	}
	latest := s.businessToday()
	if len(zones) > 0 {
		latest = time.Time{}
	}
	for _, name := range zones {
		zone, err := time.LoadLocation(name)
		if err != nil {
			return time.Time{}, fmt.Errorf("location of company %s has an unknown time zone %q: %w", companyID, name, err)
		}
		if today := civilDate(s.now().In(zone)); today.After(latest) {
			latest = today
		}
	}
	return latest, nil
}

// checkListItems refuses an id that is not an active item of the list kind. The field is the one of the first
// item that names the id.
func (s *Service) checkListItems(ctx context.Context, q *store.Queries, items []changeItem, kind string, wanted map[string]bool, field, message string) error {
	if len(wanted) == 0 {
		return nil
	}
	ids := make([]string, 0, len(wanted))
	for id := range wanted {
		ids = append(ids, id)
	}
	found, err := q.ListActiveListItemIDs(ctx, store.ListActiveListItemIDsParams{Kind: kind, Ids: ids})
	if err != nil {
		return fmt.Errorf("list %s items: %w", kind, err)
	}
	ok := map[string]bool{}
	for _, id := range found {
		ok[id] = true
	}
	for i, it := range items {
		var named []string
		if field == "day_type_id" {
			named = []string{it.DayTypeID}
		} else {
			named = it.EmployeeTypes
		}
		for _, id := range named {
			if id != "" && !ok[id] {
				return itemIssue(i, field, message)
			}
		}
	}
	return nil
}

// groupEntries turns the rows of ListLiveEntryScopes into one liveEntry per entry, in the order of the rows.
func groupEntries(rows []store.ListLiveEntryScopesRow) []liveEntry {
	var out []liveEntry
	index := map[string]int{}
	for _, r := range rows {
		i, ok := index[r.EntryID]
		if !ok {
			i = len(out)
			index[r.EntryID] = i
			out = append(out, liveEntry{ID: r.EntryID, Date: dayOf(r.EntryDate)})
		}
		out[i].Scopes = append(out[i].Scopes, r.ScopeKey)
	}
	return out
}

func itemParams(changeID string, seq int, it changeItem) store.InsertChangeItemParams {
	p := store.InsertChangeItemParams{ChangeID: changeID, Seq: int16(seq), Action: store.CalendarChangeAction(it.Action), EmployeeTypeIds: it.EmployeeTypes} //nolint:gosec // seq is 1 to 100 (BR22)
	if p.EmployeeTypeIds == nil {
		p.EmployeeTypeIds = []string{}
	}
	if it.EntryID != "" {
		p.EntryID = pgtype.Text{String: it.EntryID, Valid: true}
	}
	if it.EntryDate != "" {
		p.EntryDate = dateArg(it.date())
	}
	if it.Effect != "" {
		p.Effect = store.NullCalendarEffect{CalendarEffect: store.CalendarEffect(it.Effect), Valid: true}
	}
	p.WorkFrom, p.WorkUntil = timeArg(it.WorkFrom), timeArg(it.WorkUntil)
	if it.DayTypeID != "" {
		p.DayTypeID = pgtype.Text{String: it.DayTypeID, Valid: true}
	}
	if it.Name != "" {
		p.Name = pgtype.Text{String: it.Name, Valid: true}
	}
	return p
}

// timeArg turns "HH:MM" into a TIME value; an empty text is NULL.
func timeArg(clock string) pgtype.Time {
	if clock == "" {
		return pgtype.Time{}
	}
	t, _ := time.Parse("15:04", clock)
	return pgtype.Time{Microseconds: int64(t.Hour()*60+t.Minute()) * int64(time.Minute/time.Microsecond), Valid: true}
}

// stepParams copies one step of the workflow. Only the current step (the first) has a due time.
func stepParams(changeID, makerID string, step approval.Step, first bool, now time.Time) store.InsertChangeStepParams {
	p := store.InsertChangeStepParams{
		ChangeID: changeID, StepOrder: int16(step.Order), ApproverPermission: step.ApproverPermission, //nolint:gosec // a step order is a small count of steps
		MakerAccountID: pgtype.Text{String: makerID, Valid: makerID != ""}, // a SYNC request has no maker (BR36)
	}
	if step.EscalationPermission != "" {
		p.EscalationPermission = pgtype.Text{String: step.EscalationPermission, Valid: true}
	}
	if step.TimeLimitHours > 0 {
		p.TimeLimitHours = pgtype.Int4{Int32: int32(step.TimeLimitHours), Valid: true} //nolint:gosec // a time limit is a few hundred hours at most
		if first {
			p.DueAt = pgtype.Timestamptz{Time: now.Add(time.Duration(step.TimeLimitHours) * time.Hour), Valid: true}
		}
	}
	return p
}

// readChange reads a request with its steps.
func readChange(ctx context.Context, q *store.Queries, id string) (Change, error) {
	header, err := q.GetChangeHeader(ctx, id)
	if err != nil {
		return Change{}, fmt.Errorf("get change %s: %w", id, err)
	}
	rows, err := q.ListChangeSteps(ctx, id)
	if err != nil {
		return Change{}, fmt.Errorf("list steps of %s: %w", id, err)
	}
	out := Change{
		ID: header.ID, CalendarID: header.CalendarID, Status: string(header.Status), Origin: string(header.Origin), Reason: header.Reason,
		WorkflowVersionID: header.WorkflowVersionID, SubmittedAt: header.SubmittedAt.Time.UTC(), ItemCount: int(header.ItemCount),
	}
	for _, r := range rows {
		step := ChangeStep{Order: int(r.StepOrder), ApproverPermission: r.ApproverPermission, Status: string(r.Status)}
		if r.EscalationPermission.Valid {
			v := r.EscalationPermission.String
			step.EscalationPermission = &v
		}
		if r.TimeLimitHours.Valid {
			v := int(r.TimeLimitHours.Int32)
			step.TimeLimitHours = &v
		}
		if r.DueAt.Valid {
			v := r.DueAt.Time.UTC()
			step.DueAt = &v
		}
		out.Steps = append(out.Steps, step)
	}
	return out, nil
}

// submitDescription is the activity log line (BR20): the calendar name and the counts, no personal data.
func submitDescription(calendarName string, items []changeItem) string {
	counts := map[string]int{}
	for _, it := range items {
		counts[it.Action]++
	}
	return fmt.Sprintf("Calendar change submitted for %q (%d items: ADD %d, MOVE %d, REMOVE %d, CHANGE %d)",
		calendarName, len(items), counts[ActionAdd], counts[ActionMove], counts[ActionRemove], counts[ActionChange])
}
