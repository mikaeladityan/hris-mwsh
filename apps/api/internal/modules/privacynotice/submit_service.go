package privacynotice

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/privacynotice/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approval"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/hrsettings"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Lock namespaces of the registry in backend-database → queries.md → Lock namespace registry. The code only points
// there; the registry owns the numbers.
const (
	// counterLockNamespace is the version counter lock (second key 0). Only the first submit of a version takes it.
	counterLockNamespace int32 = 7_308_003
	// requestLockNamespace is the idempotency lock; the second key is the hash of "<account id>:<key>" (D14).
	requestLockNamespace int32 = 7_308_004
)

// Error codes of api.md → Error codes that a submit raises. NO_APPROVAL_FLOW is not listed there: no workflow
// version of the process applies today, which is a deployment defect, so the code names it.
const (
	codeKeyReused      = "IDEMPOTENCY_KEY_REUSED"
	codeNoApprover     = "WORKFLOW_STEP_NO_APPROVER"
	codeNoApprovalFlow = "NO_APPROVAL_FLOW"

	maxKeyLength      = 64
	pgUniqueViolation = "23505"

	// KindStepEscalation is the River kind of the escalation job (plan N8, J01). T28 adds the worker; a submit and a
	// decision insert the job with InsertTx. A kind name is stored in river_job: never rename it.
	KindStepEscalation = "privacy_notice_step_escalation"
	escalationAttempts = 3
)

// liveStates are the states in which a unique job blocks a second insert.
var liveStates = []rivertype.JobState{
	rivertype.JobStateAvailable, rivertype.JobStatePending, rivertype.JobStateRunning,
	rivertype.JobStateRetryable, rivertype.JobStateScheduled,
}

// StepEscalationArgs is the payload of the escalation job: ids and numbers only (J04).
type StepEscalationArgs struct {
	VersionID string `json:"version_id"`
	Round     int32  `json:"round"`
	StepOrder int32  `json:"step_order"`
}

// Kind is the job kind name.
func (StepEscalationArgs) Kind() string { return KindStepEscalation }

// InsertOpts makes one job for each step of a round.
func (StepEscalationArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{MaxAttempts: escalationAttempts, UniqueOpts: river.UniqueOpts{ByArgs: true, ByState: liveStates}}
}

// SubmitInput is the body of a submit (api.md endpoint 6).
type SubmitInput struct {
	IdempotencyKey string
}

// SubmitVersion sends a DRAFT into the review chain (api.md endpoint 6, BR2, BR3, BR5, BR6, BR23). In one
// transaction it: takes the account row, the idempotency lock, and reads the request row (a replay returns the first
// result, L232); locks the version row and checks it is a DRAFT with a category; resolves the effective workflow
// version and checks every step for an active holder in the audience scope (422 WORKFLOW_STEP_NO_APPROVER names the
// step); at the first submit takes the counter lock and assigns the number; computes `material` and the hash; moves
// the version with a conditional update; copies the steps of the round; inserts the escalation job of step 1 with
// InsertTx; and notifies the holders of step 1. A refusal at any point leaves the draft, the counter, and the
// request key as they were.
//
// The author is never a holder of a step: BR4 refuses the author's own decision, so a step that only the author
// could decide has no approver.
func (s *Service) SubmitVersion(ctx context.Context, id string, in SubmitInput) (Version, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return Version{}, err
	}
	key, err := cleanKey(in.IdempotencyKey)
	if err != nil {
		return Version{}, err
	}
	scope, err := rbac.CompanyScope(ctx, s.pool, user)
	if err != nil {
		return Version{}, err
	}
	if err := requireVisible(ctx, store.New(s.pool), scope, id); err != nil {
		return Version{}, err
	}
	req, err := newRequest(user.ID, key, "privacy_notice.submit:"+id, struct{}{})
	if err != nil {
		return Version{}, err
	}

	var out Version
	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		replay, err := req.begin(ctx, q)
		if err != nil {
			return err
		}
		if replay != "" {
			out, err = readVersion(ctx, q, replay)
			if err == nil && !allowsAll(scope, out.Companies) {
				err = notFoundVersion()
			}
			return err
		}

		locked, err := q.LockVersionForUpdate(ctx, id)
		if isNoRows(err) {
			return notFoundVersion()
		}
		if err != nil {
			return err
		}
		if err := requireVisible(ctx, q, scope, id); err != nil {
			return err
		}
		if locked.Status != store.PrivacyNoticeStatusDRAFT {
			return notDraft()
		}
		v, err := readVersion(ctx, q, id)
		if err != nil {
			return err
		}
		if len(v.Categories) == 0 {
			return httpx.Validation("Pilih paling sedikit satu kategori perubahan sebelum mengajukan", nil)
		}

		today := s.businessToday()
		companies := make([]string, len(v.Companies))
		for i, c := range v.Companies {
			companies[i] = c.ID
		}
		wf, firstHolders, err := s.resolveFlow(ctx, tx, companies, user.ID, today)
		if err != nil {
			return err
		}
		material, err := s.isMaterial(ctx, tx, q, v, companies, today)
		if err != nil {
			return err
		}

		versionNo := pgtype.Int4{}
		if v.VersionNo == nil {
			// The first submit only (BR1). The lock orders the submits, and the update of the one counter row
			// is atomic (D08), so the numbers grow by one with no gap.
			if err := q.TakeCounterLock(ctx, counterLockNamespace); err != nil {
				return fmt.Errorf("take counter lock: %w", err)
			}
			next, err := q.NextVersionNumber(ctx)
			if err != nil {
				return fmt.Errorf("next version number: %w", err)
			}
			versionNo = pgtype.Int4{Int32: next, Valid: true}
		}
		submitted, err := q.SubmitDraftVersion(ctx, store.SubmitDraftVersionParams{
			ID: id, VersionNo: versionNo, Material: pgtype.Bool{Bool: material, Valid: true},
			ContentHash:       pgtype.Text{String: contentHash(v.Title, v.Body), Valid: true},
			WorkflowVersionID: pgtype.Text{String: wf.VersionID, Valid: true},
		})
		if err != nil {
			if isNoRows(err) {
				return notDraft() // cannot happen under the row lock; the guard stays (D12)
			}
			return err
		}

		if err := insertStepRows(ctx, q, id, submitted.SubmitRound, wf.Steps, user.ID); err != nil {
			return err
		}
		if err := s.insertEscalationJob(ctx, tx, q, id, submitted.SubmitRound, wf.Steps[0]); err != nil {
			return err
		}
		if err := req.finish(ctx, q, id); err != nil {
			return err
		}
		authorName, err := q.GetAccountName(ctx, user.ID)
		if err != nil {
			return fmt.Errorf("get author name: %w", err)
		}
		if err := s.notifyTemplate(ctx, tx, q, hrsettings.TemplatePrivacySubmitted, firstHolders,
			map[string]string{"maker_name": authorName, "subject": v.Title, "step_order": fmt.Sprint(wf.Steps[0].Order)},
			versionLink(id), today); err != nil {
			return err
		}
		if out, err = readVersion(ctx, q, id); err != nil {
			return err
		}
		return s.activity.LogTx(ctx, tx, activity.Update,
			fmt.Sprintf("Privacy notice %s submitted for review (number %d, round %d)", id, submitted.VersionNo.Int32, submitted.SubmitRound))
	})
	return out, err
}

// resolveFlow reads the effective workflow version for the date and checks that every step has an active holder
// of its key who has the whole audience in scope (BR5). It returns the holders of the first step for the
// notification. The process has no per-company version in this job (BR3), so the company is nil.
func (s *Service) resolveFlow(ctx context.Context, tx pgx.Tx, companies []string, authorID string, today time.Time) (approval.Workflow, []string, error) {
	wf, err := approval.EffectiveWorkflow(ctx, tx, hrsettings.ProcessPrivacyNoticePublication, nil, today)
	if errors.Is(err, approval.ErrNoWorkflow) || (err == nil && len(wf.Steps) == 0) {
		return approval.Workflow{}, nil, &httpx.AppError{
			Status: 422, Class: "ValidationError", Code: codeNoApprovalFlow, Message: "Alur peninjauan aviso privasi belum diatur",
		}
	}
	if err != nil {
		return approval.Workflow{}, nil, err
	}
	var first []string
	for i, step := range wf.Steps {
		holders, err := approval.Holders(ctx, tx, step.ApproverPermission, companies, authorID)
		if err != nil {
			return approval.Workflow{}, nil, err
		}
		if len(holders) == 0 {
			return approval.Workflow{}, nil, noApprover(step.Order)
		}
		if i == 0 {
			first = holders
		}
	}
	return wf, first, nil
}

// isMaterial applies BR6: a version is material when a selected category is in the Settings list of material
// categories, or when no published version has any company of its audience. A date with no stored list means no
// listed category (the code holds none, BR21).
func (s *Service) isMaterial(ctx context.Context, tx pgx.Tx, q *store.Queries, v Version, companies []string, today time.Time) (bool, error) {
	codes, err := s.materialCodes(ctx, tx, today)
	if err != nil {
		return false, err
	}
	for _, c := range v.Categories {
		if slices.Contains(codes, c.Code) {
			return true, nil
		}
	}
	earlier, err := q.HasPublishedVersionForCompanies(ctx, store.HasPublishedVersionForCompaniesParams{VersionID: v.ID, CompanyIds: companies})
	if err != nil {
		return false, fmt.Errorf("check earlier published versions: %w", err)
	}
	return !earlier, nil
}

func (s *Service) materialCodes(ctx context.Context, tx pgx.Tx, today time.Time) ([]string, error) {
	resolved, err := s.settings.Resolve(ctx, tx, hrsettings.KeyPrivacyMaterialCategories, settings.Subject{}, today)
	if errors.Is(err, settings.ErrNoValue) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", hrsettings.KeyPrivacyMaterialCategories, err)
	}
	var value struct {
		Codes []string `json:"codes"`
	}
	if err := json.Unmarshal(resolved.Value, &value); err != nil {
		return nil, nil // the schema forbids this shape: fail closed, no category is material by the list
	}
	return value.Codes, nil
}

// insertStepRows copies the steps of the workflow version for one round in one statement (D09).
func insertStepRows(ctx context.Context, q *store.Queries, versionID string, round int32, steps []approval.Step, authorID string) error {
	arg := store.InsertStepsParams{VersionID: versionID, Round: round, FirstOrder: int16(steps[0].Order), AuthorAccountID: authorID} //nolint:gosec // a step order is 1 to 3
	for _, st := range steps {
		arg.StepOrders = append(arg.StepOrders, int16(st.Order)) //nolint:gosec // a step order is 1 to 3
		arg.ApproverPermissions = append(arg.ApproverPermissions, st.ApproverPermission)
		arg.EscalationPermissions = append(arg.EscalationPermissions, st.EscalationPermission)
		arg.TimeLimitHours = append(arg.TimeLimitHours, int32(st.TimeLimitHours)) //nolint:gosec // a time limit is a few hundred hours at most
	}
	if err := q.InsertSteps(ctx, arg); err != nil {
		return fmt.Errorf("insert steps: %w", err)
	}
	return nil
}

// insertEscalationJob commits the escalation job of a step with the step that starts its time limit (J02, BR17). A
// step with no time limit has no due time and no job; a service with no client inserts none.
func (s *Service) insertEscalationJob(ctx context.Context, tx pgx.Tx, q *store.Queries, versionID string, round int32, step approval.Step) error {
	if s.jobs == nil || step.TimeLimitHours <= 0 {
		return nil
	}
	due, err := q.GetStepDue(ctx, store.GetStepDueParams{VersionID: versionID, Round: round, StepOrder: int16(step.Order)}) //nolint:gosec // a step order is 1 to 3
	if err != nil {
		return fmt.Errorf("get step due time: %w", err)
	}
	if !due.Valid {
		return nil
	}
	_, err = s.jobs.InsertTx(ctx, tx, StepEscalationArgs{VersionID: versionID, Round: round, StepOrder: int32(step.Order)}, //nolint:gosec // a step order is 1 to 3
		&river.InsertOpts{ScheduledAt: due.Time})
	if err != nil {
		return fmt.Errorf("insert escalation job: %w", err)
	}
	return nil
}

// notifyTemplate writes one notification per account from the template version that is effective on the date
// (BR17). A missing template version is an error: the catalog sync seeds one per key.
func (s *Service) notifyTemplate(ctx context.Context, tx pgx.Tx, q *store.Queries, key string, accountIDs []string,
	vars map[string]string, link string, today time.Time) error {
	if len(accountIDs) == 0 {
		return nil
	}
	tpl, err := q.GetEffectiveTemplateVersion(ctx, store.GetEffectiveTemplateVersionParams{TemplateKey: key, OnDate: pgtype.Date{Time: today, Valid: true}})
	if isNoRows(err) {
		return fmt.Errorf("notify: template %q has no effective version", key)
	}
	if err != nil {
		return fmt.Errorf("notify: get template %q: %w", key, err)
	}
	return s.pusher.InsertAndPush(ctx, tx, today, accountIDs, truncateRunes(renderTemplate(tpl.Title, vars), 200), renderTemplate(tpl.Body, vars), link)
}

// renderTemplate replaces each `{name}` by its value. A name that the vars do not hold stays as it is.
func renderTemplate(text string, vars map[string]string) string {
	pairs := make([]string, 0, len(vars)*2)
	for k, v := range vars {
		pairs = append(pairs, "{"+k+"}", v)
	}
	return strings.NewReplacer(pairs...).Replace(text)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max])
}

// versionLink is the screen of a version in the web app (ui.md).
func versionLink(id string) string { return "/privacy-notice/" + id }

// contentHash is the SHA-256 of the title and the body, joined by a NUL byte that neither field can hold (BR1, BR20).
// The hex text is the proof of the exact text (UU 27/2022).
func contentHash(title, body string) string {
	sum := sha256.Sum256([]byte(title + "\x00" + body))
	return hex.EncodeToString(sum[:])
}

// cleanKey accepts a canonical UUID and returns it in lower case (L469).
func cleanKey(raw string) (string, error) {
	parsed, err := uuid.Parse(raw)
	if err != nil || len(raw) != 36 || len(raw) > maxKeyLength {
		return "", httpx.Validation("Kunci permintaan harus berupa UUID", nil)
	}
	return parsed.String(), nil
}

func noApprover(stepOrder int) *httpx.AppError {
	return &httpx.AppError{
		Status: 422, Class: "ValidationError", Code: codeNoApprover, Details: map[string]any{"step_order": stepOrder},
		Message: fmt.Sprintf("Langkah %d tidak punya pemegang izin yang aktif untuk perusahaan dalam audiens", stepOrder),
	}
}

// request is one write that carries an idempotency key (S11, BR23). The key is lower case in the lock, the lookup,
// the stored row, and the hash. The hash covers the operation and its path values, so the same key for another
// version is a reuse.
type request struct {
	accountID string
	key       string
	hash      []byte
}

func newRequest(accountID, key, operation string, payload any) (request, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return request{}, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte(operation+"\x00"), raw...))
	return request{accountID: accountID, key: strings.ToLower(key), hash: sum[:]}, nil
}

// begin takes the account row, then the request lock, then reads the stored request. It is the first statement of
// the transaction that holds the effect, so two parallel requests with one key run one after the other and the second
// one replays the first (D13, D14). It returns the version id of an earlier run, or "" when the key is new, and 409
// IDEMPOTENCY_KEY_REUSED when the key was used for another operation. The order is the one of Settings: the account
// row first, because the insert into privacy_notice_requests needs the same lock for its foreign key.
func (r request) begin(ctx context.Context, q *store.Queries) (string, error) {
	if err := q.LockRequestAccount(ctx, r.accountID); err != nil {
		return "", fmt.Errorf("lock request account: %w", err)
	}
	if err := q.TakeRequestLock(ctx, store.TakeRequestLockParams{Namespace: requestLockNamespace, RequestKey: r.accountID + ":" + r.key}); err != nil {
		return "", fmt.Errorf("take request lock: %w", err)
	}
	row, err := q.GetRequest(ctx, store.GetRequestParams{AccountID: r.accountID, IdempotencyKey: r.key})
	if isNoRows(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get request: %w", err)
	}
	if !bytes.Equal(row.RequestHash, r.hash) {
		return "", keyReused()
	}
	return row.VersionID, nil
}

// finish stores the request in the transaction of the effect, so a rollback leaves the key free.
func (r request) finish(ctx context.Context, q *store.Queries, versionID string) error {
	err := q.InsertRequest(ctx, store.InsertRequestParams{AccountID: r.accountID, IdempotencyKey: r.key, RequestHash: r.hash, VersionID: versionID})
	if err != nil {
		if db.ErrorCode(err) == pgUniqueViolation {
			return keyReused()
		}
		return fmt.Errorf("insert request: %w", err)
	}
	return nil
}

func keyReused() *httpx.AppError {
	return httpx.Conflict("Kunci permintaan sudah dipakai untuk permintaan lain", codeKeyReused, nil)
}
