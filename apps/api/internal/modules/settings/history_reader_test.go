package settings_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// fullHistoryRow is one history row with every column that BR19 names.
type fullHistoryRow struct {
	TargetType, TargetKey, Action           string
	ScopeLevel, ScopeKey, ScopeLabel        string
	OldValue, NewValue                      *string
	From, To                                *string
	Reason, MakerID, MakerEmail             string
	CheckerID, CheckerEmail, VersionID, Chg *string
	CreatedAt                               time.Time
}

// fullHistory returns the history rows of a target, oldest first.
func (e *env) fullHistory(targetKey string) []fullHistoryRow {
	e.t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT target_type::text, target_key, action::text, scope_level::text, scope_key,
		scope_label, old_value::text, new_value::text, effective_from::text, effective_to::text, reason, maker_id, maker_email,
		checker_id, checker_email, version_id, change_id, created_at
		FROM settings_history WHERE target_key = $1 ORDER BY created_at, id`, targetKey)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []fullHistoryRow
	for rows.Next() {
		var r fullHistoryRow
		if err := rows.Scan(&r.TargetType, &r.TargetKey, &r.Action, &r.ScopeLevel, &r.ScopeKey, &r.ScopeLabel, &r.OldValue, &r.NewValue,
			&r.From, &r.To, &r.Reason, &r.MakerID, &r.MakerEmail, &r.CheckerID, &r.CheckerEmail, &r.VersionID, &r.Chg, &r.CreatedAt); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func wantText(t *testing.T, name string, got *string, want string) {
	t.Helper()
	if got == nil || *got != want {
		t.Fatalf("%s = %v, want %q", name, got, want)
	}
}

func wantNull(t *testing.T, name string, got *string) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s = %q, want NULL", name, *got)
	}
}

// historyStep is one workflow step inside the old or new value of a history row.
type historyStep struct {
	ApproverPermission   string  `json:"approver_permission"`
	EscalationPermission string  `json:"escalation_permission"`
	Condition            *string `json:"condition"`
	TimeLimitHours       int     `json:"time_limit_hours"`
}

func wantSteps(t *testing.T, name string, got *string, want []historyStep) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s = NULL, want %d steps", name, len(want))
	}
	var steps []historyStep
	if err := json.Unmarshal([]byte(*got), &steps); err != nil {
		t.Fatalf("%s = %s: %v", name, *got, err)
	}
	if len(steps) != len(want) {
		t.Fatalf("%s holds %d steps, want %d: %s", name, len(steps), len(want), *got)
	}
	for i := range want {
		if steps[i].Condition != nil || want[i].Condition != nil {
			if steps[i].Condition == nil || want[i].Condition == nil || *steps[i].Condition != *want[i].Condition {
				t.Fatalf("%s step %d condition = %v, want %v", name, i, steps[i].Condition, want[i].Condition)
			}
		}
		if steps[i].ApproverPermission != want[i].ApproverPermission || steps[i].EscalationPermission != want[i].EscalationPermission ||
			steps[i].TimeLimitHours != want[i].TimeLimitHours {
			t.Fatalf("%s step %d = %+v, want %+v", name, i, steps[i], want[i])
		}
	}
}

// ---- BR19: the content of a history row ---------------------------------------------------------------------

func TestTheHistoryRowOfANonSensitiveSubmitHoldsEveryBR19Field(t *testing.T) { // BR19
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	division := e.division("History Division", "")
	maker := e.maker()

	v := e.created(maker, key, e.versionBody("division", division, 7, "2027-04-01", "Plan divisi"))
	rows := e.fullHistory(key)
	if len(rows) != 1 {
		t.Fatalf("%d history rows, want 1", len(rows))
	}
	r := rows[0]
	if r.TargetType != "parameter" || r.TargetKey != key || r.Action != "create" {
		t.Fatalf("target = %s %s %s", r.TargetType, r.TargetKey, r.Action)
	}
	if r.ScopeLevel != "division" || r.ScopeKey != "division:"+division || r.ScopeLabel != v.Scope.Name {
		t.Fatalf("scope = %s %s %q, want division division:%s %q", r.ScopeLevel, r.ScopeKey, r.ScopeLabel, division, v.Scope.Name)
	}
	wantNull(t, "old_value", r.OldValue)
	wantText(t, "new_value", r.NewValue, "7")
	wantText(t, "effective_from", r.From, "2027-04-01")
	wantNull(t, "effective_to", r.To)
	if r.Reason != "Plan divisi" || r.MakerID != maker.ID || r.MakerEmail != maker.Email {
		t.Fatalf("reason, maker = %q %s %s", r.Reason, r.MakerID, r.MakerEmail)
	}
	wantNull(t, "checker_id", r.CheckerID)
	wantNull(t, "checker_email", r.CheckerEmail)
	wantText(t, "version_id", r.VersionID, v.Id)
	wantNull(t, "change_id", r.Chg)
	if r.CreatedAt.IsZero() {
		t.Fatal("created_at is not set")
	}

	// A correct keeps the old and the new value; the row closes the period of the version.
	wantStatus(t, e.do(http.MethodPut, versionsPath(key)+"/"+v.Id, maker.Token, e.versionBody("division", division, 8, "2027-04-15", "Koreksi")), http.StatusOK)
	rows = e.fullHistory(key)
	if len(rows) != 2 || rows[1].Action != "correct" {
		t.Fatalf("history after a correct = %+v", rows)
	}
	c := rows[1]
	if c.TargetType != "parameter" || c.TargetKey != key {
		t.Fatalf("correct target = %s %s", c.TargetType, c.TargetKey)
	}
	if c.ScopeLevel != "division" || c.ScopeKey != "division:"+division || c.ScopeLabel != v.Scope.Name {
		t.Fatalf("correct scope = %s %s %q, want division division:%s %q", c.ScopeLevel, c.ScopeKey, c.ScopeLabel, division, v.Scope.Name)
	}
	wantText(t, "correct old_value", c.OldValue, "7")
	wantText(t, "correct new_value", c.NewValue, "8")
	wantText(t, "correct effective_from", c.From, "2027-04-15")
	wantNull(t, "correct effective_to", c.To)
	if c.Reason != "Koreksi" || c.MakerID != maker.ID || c.MakerEmail != maker.Email {
		t.Fatalf("correct reason, maker = %q %s %s", c.Reason, c.MakerID, c.MakerEmail)
	}
	wantNull(t, "correct checker_id", c.CheckerID)
	wantNull(t, "correct checker_email", c.CheckerEmail)
	wantText(t, "correct version_id", c.VersionID, v.Id)
	wantNull(t, "correct change_id", c.Chg)
	if c.CreatedAt.IsZero() {
		t.Fatal("correct created_at is not set")
	}
}

func TestTheHistoryRowOfACancelKeepsTheEndDateOfTheVersion(t *testing.T) { // BR19
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	key := e.maxItems()
	id := e.version(key, "global", "", "", "5", "2027-05-01", "2027-08-01")
	maker := e.maker()

	wantStatus(t, e.do(http.MethodPost, versionsPath(key)+"/"+id+"/cancel", maker.Token, map[string]any{"reason": "Batal", "idempotency_key": e.newKey()}), http.StatusOK)
	rows := e.fullHistory(key)
	if len(rows) != 1 || rows[0].Action != "cancel" {
		t.Fatalf("history = %+v", rows)
	}
	r := rows[0]
	if r.TargetType != "parameter" || r.TargetKey != key {
		t.Fatalf("target = %s %s", r.TargetType, r.TargetKey)
	}
	if r.ScopeLevel != "global" || r.ScopeKey != "global" || r.ScopeLabel != "Global" {
		t.Fatalf("scope = %s %s %q, want global global %q", r.ScopeLevel, r.ScopeKey, r.ScopeLabel, "Global")
	}
	wantText(t, "old_value", r.OldValue, "5")
	wantNull(t, "new_value", r.NewValue)
	wantText(t, "effective_from", r.From, "2027-05-01")
	wantText(t, "effective_to", r.To, "2027-08-01")
	if r.Reason != "Batal" || r.MakerID != maker.ID || r.MakerEmail != maker.Email {
		t.Fatalf("reason, maker = %q %s %s", r.Reason, r.MakerID, r.MakerEmail)
	}
	wantNull(t, "checker_id", r.CheckerID)
	wantNull(t, "checker_email", r.CheckerEmail)
	wantText(t, "version_id", r.VersionID, id)
	wantNull(t, "change_id", r.Chg)
	if r.CreatedAt.IsZero() {
		t.Fatal("created_at is not set")
	}
}

func TestTheHistoryRowOfAnApprovedWorkflowVersionNamesTheMakerTheCheckerAndThePeriod(t *testing.T) { // BR19
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.maker()
	checker := e.approver()
	body := map[string]any{
		"company_id": nil, "effective_from": "2027-04-01", "reason": "Ubah alur", "idempotency_key": e.newKey(),
		"steps": []map[string]any{{"approver_permission": "settings:approve", "escalation_permission": "company:access:all", "condition": nil, "time_limit_hours": 24}},
	}
	rec := e.do(http.MethodPost, "/api/app/settings/workflows/"+processKey+"/versions", maker.Token, body)
	wantStatus(t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(t, rec, &c)
	wantStatus(t, e.approve(checker, c.Id, checkerPassword), http.StatusOK)

	rows := e.fullHistory(processKey)
	if len(rows) != 1 {
		t.Fatalf("%d history rows, want 1", len(rows))
	}
	r := rows[0]
	if r.TargetType != "workflow" || r.TargetKey != processKey || r.Action != "create" {
		t.Fatalf("target = %s %s %s", r.TargetType, r.TargetKey, r.Action)
	}
	if r.ScopeLevel != "global" || r.ScopeKey != "global" || r.ScopeLabel != "Semua perusahaan" {
		t.Fatalf("scope = %s %s %q, want global global %q", r.ScopeLevel, r.ScopeKey, r.ScopeLabel, "Semua perusahaan")
	}
	versionID := queryString(t, e.pool, `SELECT id FROM workflow_versions WHERE process_key = $1 AND effective_from = '2027-04-01'`, processKey)
	wantText(t, "version_id", r.VersionID, versionID)
	wantSteps(t, "old_value", r.OldValue, []historyStep{{"settings:approve", "company:access:all", nil, 72}})
	wantSteps(t, "new_value", r.NewValue, []historyStep{{"settings:approve", "company:access:all", nil, 24}})
	wantText(t, "effective_from", r.From, "2027-04-01")
	wantNull(t, "effective_to", r.To)
	if r.Reason != "Ubah alur" || r.MakerID != maker.ID || r.MakerEmail != maker.Email || r.CreatedAt.IsZero() {
		t.Fatalf("row = %+v", r)
	}
	wantText(t, "checker_id", r.CheckerID, checker.ID)
	wantText(t, "checker_email", r.CheckerEmail, checker.Email)
	wantText(t, "change_id", r.Chg, c.Id)
}

// ---- AC20: the reader during a pending change ---------------------------------------------------------------

// rateReaderKey is the typed key of the fixture parameter rateKey (e.rate() registers the same name). The key
// archtest reads a literal and a catalog entry (BR35), so the fixture declares both here.
var rateReaderKey = platformsettings.NewKey("test.rate")

var _ = platformsettings.Parameter{Key: rateReaderKey, OwnerModule: "test"}

func TestTheReaderReturnsTheOldValueAndTheOldVersionWhileAChangeIsPending(t *testing.T) { // AC20
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	old := e.version(key, "global", "", "", "4.0", "2027-01-01", "")
	reader := platformsettings.NewReader()
	newDay := time.Date(2027, 4, 1, 0, 0, 0, 0, time.UTC)

	c := e.submitted(e.maker(), key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))

	got, err := reader.Resolve(context.Background(), e.pool, rateReaderKey, platformsettings.Subject{}, newDay)
	if err != nil {
		t.Fatal(err)
	}
	var value float64
	if err := json.Unmarshal(got.Value, &value); err != nil || value != 4 {
		t.Fatalf("reader value = %s (%v), want the old value 4", got.Value, err)
	}
	if got.VersionID != old {
		t.Fatalf("reader version = %s, want the old version %s", got.VersionID, old)
	}

	// After the approval the same read gives the new version.
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)
	newID := queryString(t, e.pool, `SELECT id FROM settings_parameter_versions WHERE parameter_key = $1 AND effective_from = '2027-04-01'`, key)
	got, err = reader.Resolve(context.Background(), e.pool, rateReaderKey, platformsettings.Subject{}, newDay)
	if err != nil {
		t.Fatal(err)
	}
	if got.VersionID != newID {
		t.Fatalf("reader version after the approval = %s, want %s", got.VersionID, newID)
	}
}

// ---- AC23: scheduled version, maker and checker -------------------------------------------------------------

func TestAnApprovedVersionIsScheduledAndTheHistoryNamesMakerAAndCheckerB(t *testing.T) { // AC23
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	key := e.rate()
	e.version(key, "global", "", "", "4.0", "2027-01-01", "")
	makerA := e.maker()
	checkerB := e.approver()
	c := e.submitted(makerA, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	wantStatus(t, e.approve(checkerB, c.Id, checkerPassword), http.StatusOK)

	newID := queryString(t, e.pool, `SELECT id FROM settings_parameter_versions WHERE parameter_key = $1 AND effective_from = '2027-04-01'`, key)
	rec := e.do(http.MethodGet, versionsPath(key), makerA.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsVersionList
	strictData(t, rec, &list)
	found := false
	for _, v := range list.Items {
		if v.Id != newID {
			continue
		}
		found = true
		if v.Status != "scheduled" || v.PendingChangeId != nil {
			t.Fatalf("new version = status %s, pending change %v; want scheduled and none", v.Status, v.PendingChangeId)
		}
	}
	if !found {
		t.Fatalf("the versions list %+v does not hold the new version %s", list.Items, newID)
	}

	rows := e.fullHistory(key)
	if len(rows) != 1 {
		t.Fatalf("%d history rows, want 1", len(rows))
	}
	r := rows[0]
	if r.MakerID != makerA.ID || r.MakerEmail != makerA.Email {
		t.Fatalf("maker = %s %s, want A %s %s", r.MakerID, r.MakerEmail, makerA.ID, makerA.Email)
	}
	wantText(t, "checker_id", r.CheckerID, checkerB.ID)
	wantText(t, "checker_email", r.CheckerEmail, checkerB.Email)
	wantText(t, "version_id", r.VersionID, newID)
}
