package settings_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

const (
	pendingTemplate = "settings.change_pending"
	templatesPath   = "/api/app/settings/templates"
)

func templateVersionsPath(key string) string { return templatesPath + "/" + key + "/versions" }

// templateBody is the body of a template version. The body text uses only the placeholders of the key.
func (e *env) templateBody(title, body, from, reason string) map[string]any {
	return map[string]any{
		"title": title, "body": body, "effective_from": from, "reason": reason, "idempotency_key": e.newKey(),
	}
}

// templateMaker may read and write templates, at every company (a template is global).
func (e *env) templateMaker() actor { return e.maker() }

// ---- BR24: placeholders (AC30, AB10) -------------------------------------------------------------------

func TestATemplateVersionWithAnUnknownPlaceholderAnswers422(t *testing.T) { // AC30
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.templateMaker()

	// `{salary}` is not in the list of the kind; `{checker_name}` belongs to another key.
	for name, body := range map[string]map[string]any{
		"body":         e.templateBody("Judul", "Gaji {salary} untuk {maker_name}", "2027-04-01", "Ubah teks"),
		"title":        e.templateBody("Judul {salary}", "Isi {maker_name}", "2027-04-01", "Ubah teks"),
		"other key":    e.templateBody("Judul", "Isi {checker_name}", "2027-04-01", "Ubah teks"),
		"empty braces": e.templateBody("Judul", "Isi {} {maker_name}", "2027-04-01", "Ubah teks"),
	} {
		rec := e.do(http.MethodPost, templateVersionsPath(pendingTemplate), maker.Token, body)
		wantError(t, rec, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		if !strings.Contains(rec.Body.String(), "placeholder") {
			t.Fatalf("%s: the issue does not name the placeholder: %s", name, rec.Body.String())
		}
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_changes WHERE target_type = 'template'`); n != 0 {
		t.Fatalf("%d template changes stored after refused bodies, want 0", n)
	}

	// An allowed placeholder and a text with a lone brace are accepted.
	ok := e.templateBody("Menunggu {subject}", "{maker_name} mengajukan {subject} (lihat { catatan )", "2027-04-01", "Ubah teks")
	wantStatus(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), maker.Token, ok), http.StatusAccepted)
}

func TestATemplateHoldingHTMLIsStoredAndReturnedAsPlainText(t *testing.T) { // AB10
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.templateMaker()
	html := `<script>alert("x")</script> <b>{maker_name}</b> & <img src=x onerror=alert(1)>`

	c := e.submitted2(maker, pendingTemplate, e.templateBody(`<h1>{subject}</h1>`, html, "2027-04-01", "Uji HTML"))
	if c.TargetType != contract.Template || c.Status != contract.SettingsChangeStatusPending {
		t.Fatalf("change = %+v", c)
	}
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	rec := e.do(http.MethodGet, templateVersionsPath(pendingTemplate), maker.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var page contract.ResponseSettingsTemplateVersionList
	strictData(t, rec, &page)
	var found bool
	for _, v := range page.Items {
		if v.Body == html {
			found = true
			if v.Title != `<h1>{subject}</h1>` {
				t.Fatalf("title = %q, want the stored text", v.Title)
			}
		}
	}
	if !found {
		t.Fatalf("no version holds the HTML text verbatim: %+v", page.Items)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q, want JSON", ct)
	}
	if stored := queryString(t, e.pool, `SELECT body FROM template_versions WHERE effective_from = '2027-04-01'`); stored != html {
		t.Fatalf("stored body = %q, want the raw text", stored)
	}
}

// submitted2 posts a template version, checks 202, and returns the pending change.
func (e *env) submitted2(a actor, key string, body map[string]any) contract.ResponseSettingsChange {
	e.t.Helper()
	rec := e.do(http.MethodPost, templateVersionsPath(key), a.Token, body)
	wantStatus(e.t, rec, http.StatusAccepted)
	var c contract.ResponseSettingsChange
	strictData(e.t, rec, &c)
	return c
}

// ---- BR25: the effective template ----------------------------------------------------------------------

func TestTheNotificationsUseTheTemplateVersionThatIsEffectiveOnTheDay(t *testing.T) { // BR25
	clock := newMovingClock(clockAt(2027, 3, 1, 10, 0)())
	e := newEnvAt(t, clock.now)
	e.defaultWorkflow()
	maker := e.templateMaker()
	checker := e.approver()
	key := e.rate()

	// The new text starts on 2027-04-01. Approved before that day, it changes nothing yet.
	c := e.submitted2(maker, pendingTemplate, e.templateBody("Baru {maker_name}: {subject}", "Teks baru {subject}", "2027-04-01", "Teks baru"))
	if n := e.notificationsOf(checker.ID); n != 1 {
		t.Fatalf("the template change notified the checker %d times, want 1", n)
	}
	wantStatus(t, e.approve(checker, c.Id, checkerPassword), http.StatusOK)

	e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-06-01", "Sebelum tanggal"))
	titles := func() []string {
		rows, err := e.pool.Query(context.Background(), `SELECT title FROM notifications WHERE account_id = $1 ORDER BY title`, checker.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	got := titles()
	if len(got) != 2 || (got[0] != "Menunggu: Fixture "+key && got[1] != "Menunggu: Fixture "+key) {
		t.Fatalf("titles before the start day = %q, want the old text for the new change", got)
	}

	clock.set(clockAt(2027, 4, 2, 10, 0)())
	key2 := e.sensitive("test.rate_two", "global")
	e.submitted(maker, key2, e.versionBody("global", nil, 6, "2027-07-01", "Sesudah tanggal"))
	var found bool
	for _, s := range titles() {
		if s == "Baru Staff: Fixture "+key2 {
			found = true
		}
	}
	if !found {
		t.Fatalf("titles after the start day = %q, want the new text", titles())
	}
}

func TestTheDecisionNotificationUsesTheEffectiveTemplateVersion(t *testing.T) { // BR25
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	// The effective text of the decision template changes before the decision.
	mustExec(t, e.pool, `UPDATE template_versions SET title = 'Putusan {decision} oleh {checker_name}'
		WHERE template_key = 'settings.change_decided'`)
	maker := e.makerApprover()
	key := e.rate()
	c := e.submitted(maker, key, e.versionBody("global", nil, 5.5, "2027-04-01", "Naikkan"))
	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)

	title := queryString(t, e.pool, `SELECT title FROM notifications WHERE account_id = $1`, maker.ID)
	if title != "Putusan disetujui oleh Staff" {
		t.Fatalf("maker notification title = %q", title)
	}
}

// ---- Reads and the route chain -------------------------------------------------------------------------

func TestTheTemplateEndpointsReadTemplatesAndVersions(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	reader := e.staff(rbac.SettingsRead)

	rec := e.do(http.MethodGet, templatesPath+"?kind=notification&search=pending", reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var list contract.ResponseSettingsTemplateList
	strictData(t, rec, &list)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0].Key != pendingTemplate ||
		list.Items[0].CurrentVersion == nil || list.Items[0].HasPendingChange || list.Items[0].Kind != contract.TemplateKind("notification") {
		t.Fatalf("list = %+v", list)
	}
	rec = e.do(http.MethodGet, templatesPath, reader.Token, nil)
	strictData(t, rec, &list)
	// Other modules add their templates to the catalog, so the list is checked by name, not by count.
	keys := map[string]bool{}
	for _, item := range list.Items {
		keys[item.Key] = true
	}
	for _, want := range []string{pendingTemplate, "settings.change_decided", "settings.step_escalated"} {
		if !keys[want] {
			t.Fatalf("template %s is not in the list %v", want, keys)
		}
	}

	rec = e.do(http.MethodGet, templatesPath+"/"+pendingTemplate, reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var detail contract.ResponseSettingsTemplateDetail
	strictData(t, rec, &detail)
	if strings.Join(detail.AllowedPlaceholders, ",") != "maker_name,subject" || detail.EarliestEffectiveFrom.String() != "2027-03-02" {
		t.Fatalf("detail = %+v", detail)
	}

	rec = e.do(http.MethodGet, templateVersionsPath(pendingTemplate), reader.Token, nil)
	wantStatus(t, rec, http.StatusOK)
	var versions contract.ResponseSettingsTemplateVersionList
	strictData(t, rec, &versions)
	if versions.Total != 1 || versions.Items[0].Body != "{maker_name} mengajukan {subject}." || versions.Items[0].Status != contract.SettingsVersionStatus("effective") {
		t.Fatalf("versions = %+v", versions)
	}

	wantError(t, e.do(http.MethodGet, templatesPath+"/no.such_key", reader.Token, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodGet, templateVersionsPath("no.such_key"), reader.Token, nil), http.StatusNotFound, "NOT_FOUND")
	wantError(t, e.do(http.MethodGet, templatesPath+"?kind=sms", reader.Token, nil), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestTheTemplateRoutesNeedLoginAndThePermissionKeys(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	body := func() map[string]any { return e.templateBody("Judul", "Isi {maker_name}", "2027-04-01", "Ubah") }
	reader := e.staff(rbac.SettingsRead)
	manager := e.staff(rbac.SettingsRead, rbac.SettingsManage) // no `company:access:all`
	nobody := e.staff()

	for _, path := range []string{templatesPath, templatesPath + "/" + pendingTemplate, templateVersionsPath(pendingTemplate)} {
		wantError(t, e.do(http.MethodGet, path, "", nil), http.StatusUnauthorized, "UNAUTHORIZED")
		wantError(t, e.do(http.MethodGet, path, nobody.Token, nil), http.StatusForbidden, "FORBIDDEN")
	}
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), "", body()), http.StatusUnauthorized, "UNAUTHORIZED")
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), reader.Token, body()), http.StatusForbidden, "FORBIDDEN")
	// A template is global: the maker needs the all-companies key (BR27).
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), manager.Token, body()), http.StatusForbidden, "FORBIDDEN")
	wantError(t, e.do(http.MethodPost, templateVersionsPath("no.such_key"), e.templateMaker().Token, body()), http.StatusNotFound, "NOT_FOUND")
	// No write route on the template itself (BR2 pattern): 405.
	rec := e.do(http.MethodDelete, templatesPath+"/"+pendingTemplate, e.templateMaker().Token, nil)
	if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE on a template answered %d, want 404 or 405", rec.Code)
	}
}

func TestATemplateVersionRefusesActAsAndADateThatBegan(t *testing.T) {
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	realActor := e.staff()
	token, _, _ := e.actAsToken(realActor, "actas-template", rbac.SettingsRead, rbac.SettingsManage, rbac.CompanyAccessAll)
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), token, e.templateBody("J", "{maker_name}", "2027-04-01", "Uji")),
		http.StatusForbidden, "ACT_AS_BLOCKED")

	maker := e.templateMaker()
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), maker.Token, e.templateBody("J", "{maker_name}", "2027-03-01", "Hari ini")),
		http.StatusUnprocessableEntity, "VALIDATION_ERROR")
}

func TestATemplateVersionIsAPendingChangeThatAppliesOnTheLastApproval(t *testing.T) { // BR14, BR24
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.makerApprover()
	c := e.submitted2(maker, pendingTemplate, e.templateBody("Judul baru", "{maker_name} meminta {subject}", "2027-04-01", "Ubah teks"))
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM template_versions WHERE template_key = $1`, pendingTemplate); n != 1 {
		t.Fatalf("%d versions before the approval, want 1", n)
	}
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), maker.Token,
		e.templateBody("Lain", "{maker_name}", "2027-05-01", "Kedua")), http.StatusConflict, "CONFLICT")
	wantError(t, e.approve(maker, c.Id, checkerPassword), http.StatusForbidden, "FORBIDDEN")

	// The list shows the open change before the decision.
	reader := e.staff(rbac.SettingsRead)
	var list contract.ResponseSettingsTemplateList
	strictData(t, e.do(http.MethodGet, templatesPath+"?search=pending", reader.Token, nil), &list)
	if !list.Items[0].HasPendingChange {
		t.Fatalf("has_pending_change = false while a change waits")
	}

	wantStatus(t, e.approve(e.approver(), c.Id, checkerPassword), http.StatusOK)
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM template_versions WHERE template_key = $1`, pendingTemplate); n != 2 {
		t.Fatalf("%d versions after the approval, want 2", n)
	}
	if to := queryString(t, e.pool, `SELECT effective_to::text FROM template_versions WHERE effective_from = '2020-01-01' AND template_key = $1`, pendingTemplate); to != "2027-04-01" {
		t.Fatalf("old version ends %s, want 2027-04-01", to)
	}
	var versions contract.ResponseSettingsTemplateVersionList
	strictData(t, e.do(http.MethodGet, templateVersionsPath(pendingTemplate), reader.Token, nil), &versions)
	if versions.Total != 2 || versions.Items[0].Title != "Judul baru" || versions.Items[0].Status != contract.SettingsVersionStatus("scheduled") ||
		versions.Items[0].CreatedBy == nil || versions.Items[0].CreatedBy.Id != maker.ID {
		t.Fatalf("versions = %+v", versions.Items)
	}
	if n := queryInt(t, e.pool, `SELECT count(*)::int FROM settings_history WHERE target_type = 'template' AND target_key = $1`, pendingTemplate); n != 1 {
		t.Fatalf("%d history rows, want 1", n)
	}
}

func TestATemplateVersionReplaysWithTheSameKeyAndRefusesAnotherBody(t *testing.T) { // S11
	e := newEnvAt(t, clockAt(2027, 3, 1, 10, 0))
	e.defaultWorkflow()
	maker := e.templateMaker()
	body := e.templateBody("Judul", "Isi {maker_name}", "2027-04-01", "Ubah")
	first := e.submitted2(maker, pendingTemplate, body)
	replay := e.submitted2(maker, pendingTemplate, body)
	if first.Id != replay.Id {
		t.Fatalf("replay answered another change: %s and %s", first.Id, replay.Id)
	}
	other := e.templateBody("Judul lain", "Isi {maker_name}", "2027-04-01", "Ubah")
	other["idempotency_key"] = body["idempotency_key"]
	wantError(t, e.do(http.MethodPost, templateVersionsPath(pendingTemplate), maker.Token, other), http.StatusConflict, "IDEMPOTENCY_KEY_REUSED")
}
