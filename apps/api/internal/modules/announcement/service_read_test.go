package announcement_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
)

func (s *sEnv) listIDs(res announcement.ListResult) []string {
	ids := make([]string, len(res.Items))
	for i, it := range res.Items {
		ids[i] = it.ID
	}
	return ids
}

func wantIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	seen := map[string]bool{}
	for _, id := range got {
		seen[id] = true
	}
	for _, id := range want {
		if !seen[id] {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	}
}

// BR24, AC12: a list leaves out an announcement whose audience has a company outside the scope, and an announcement
// with no company filter; a read of such an announcement answers the same 404 as an unknown id.
func TestListAndReadRespectTheCompanyScope(t *testing.T) {
	s := newSEnv(t, nil)
	inA := s.mustCreate(s.input())
	bInput := s.input()
	bInput.Audience.CompanyIDs = []string{s.companyB}
	inB := s.mustCreate(bInput)
	bothInput := s.input()
	bothInput.Audience.CompanyIDs = []string{s.company, s.companyB}
	both := s.mustCreate(bothInput)
	allInput := s.input()
	allInput.Audience.CompanyIDs = nil
	allInput.Audience.AllCompanies = true
	all := s.mustCreate(allInput)

	res, err := s.svc.List(s.ctx, announcement.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, s.listIDs(res), inA.AnnouncementID, inB.AnnouncementID, both.AnnouncementID, all.AnnouncementID)

	scoped := s.scopedCtx(s.company)
	res, err = s.svc.List(scoped, announcement.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, s.listIDs(res), inA.AnnouncementID)
	if res.Total != 1 {
		t.Fatalf("total = %d, want 1", res.Total)
	}

	_, err = s.svc.Get(scoped, inB.AnnouncementID)
	a := wantApp(t, err, 404, "")
	_, err = s.svc.Get(scoped, "unknown-id")
	b := wantApp(t, err, 404, "")
	if a.Message != b.Message {
		t.Fatalf("out-of-scope = %q, unknown = %q; want the same body", a.Message, b.Message)
	}
	for _, id := range []string{both.AnnouncementID, all.AnnouncementID} {
		_, err = s.svc.Get(scoped, id)
		wantApp(t, err, 404, "")
	}
	_, err = s.svc.GetVersion(scoped, inB.AnnouncementID, 1)
	wantApp(t, err, 404, "")
	_, err = s.svc.Recipients(scoped, inB.AnnouncementID, 1, announcement.RecipientQuery{})
	wantApp(t, err, 404, "")

	// A company filter outside the scope leaves an empty page (the scope filter drops every announcement that holds
	// it); with the full scope it narrows the list.
	res, err = s.svc.List(scoped, announcement.ListQuery{CompanyID: s.companyB})
	if err != nil || len(res.Items) != 0 || res.Total != 0 {
		t.Fatalf("company filter outside the scope = %+v, %v; want an empty page", res.Items, err)
	}
	res, err = s.svc.List(s.ctx, announcement.ListQuery{CompanyID: s.companyB})
	if err != nil {
		t.Fatal(err)
	}
	wantIDs(t, s.listIDs(res), inB.AnnouncementID, both.AnnouncementID)
}

// AC36: 340 recipients and 300 acknowledgements give the counts 340, 300, and 40; the pending list pages with the
// employee state and `overdue`.
func TestVersionCountsAndThePendingRecipientList(t *testing.T) {
	s := newPEnv(t, map[string]string{"announcement.max_recipients": "400"})
	in := s.input()
	due := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC) // before the business date of the clock
	in.DueDate = &due
	for i := 0; i < 340; i++ {
		s.employeeIn(s.company)
	}
	ref := s.mustCreate(in)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-340"); err != nil {
		t.Fatal(err)
	}
	mustExec(t, s.pool, `INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		SELECT r.announcement_id, v.id, r.id, e.id, e.account_id, v.content_hash
		FROM (SELECT * FROM announcement_recipients WHERE announcement_id = $1 ORDER BY id LIMIT 300) r
		JOIN employees e ON e.id = r.employee_id
		JOIN announcement_versions v ON v.id = $2`, ref.AnnouncementID, ref.VersionID)

	v, err := s.svc.GetVersion(s.ctx, ref.AnnouncementID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v.RecipientCount != 340 || v.AckCount == nil || *v.AckCount != 300 || v.PendingCount == nil || *v.PendingCount != 40 {
		t.Fatalf("counts = %d, %v, %v; want 340, 300, 40", v.RecipientCount, v.AckCount, v.PendingCount)
	}

	page1, err := s.svc.Recipients(s.ctx, ref.AnnouncementID, 1, announcement.RecipientQuery{Status: "pending", Page: 1, Take: 25})
	if err != nil {
		t.Fatal(err)
	}
	page2, err := s.svc.Recipients(s.ctx, ref.AnnouncementID, 1, announcement.RecipientQuery{Status: "pending", Page: 2, Take: 25})
	if err != nil {
		t.Fatal(err)
	}
	if page1.Total != 40 || len(page1.Items) != 25 || len(page2.Items) != 15 {
		t.Fatalf("pending: total = %d, pages = %d + %d; want 40, 25 + 15", page1.Total, len(page1.Items), len(page2.Items))
	}
	for _, it := range append(page1.Items, page2.Items...) {
		if it.AcknowledgedAt != nil || !it.Overdue || it.EmployeeStatus != store.EmployeeStatusACTIVE {
			t.Fatalf("pending row = %+v, want pending, overdue, ACTIVE", it)
		}
	}
	for i := 1; i < len(page1.Items); i++ {
		if page1.Items[i-1].EmployeeNumber >= page1.Items[i].EmployeeNumber {
			t.Fatal("rows are not sorted by employee number")
		}
	}
	if page1.Items[24].EmployeeNumber >= page2.Items[0].EmployeeNumber {
		t.Fatal("page 2 does not follow page 1")
	}

	acked, err := s.svc.Recipients(s.ctx, ref.AnnouncementID, 1, announcement.RecipientQuery{Status: "acknowledged", Take: 500})
	if err != nil {
		t.Fatal(err)
	}
	if acked.Total != 300 || len(acked.Items) != 300 || acked.Items[0].AcknowledgedAt == nil || acked.Items[0].Overdue {
		t.Fatalf("acknowledged: total = %d, rows = %d", acked.Total, len(acked.Items))
	}
	both, err := s.svc.Recipients(s.ctx, ref.AnnouncementID, 1, announcement.RecipientQuery{Take: 500})
	if err != nil || both.Total != 340 {
		t.Fatalf("all recipients total = %d, err = %v", both.Total, err)
	}

	res, err := s.svc.List(s.ctx, announcement.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Items) != 1 || res.Items[0].RecipientCount != 340 || res.Items[0].AckCount == nil || *res.Items[0].AckCount != 300 {
		t.Fatalf("list item = %+v", res.Items)
	}
}

// AC43, BR23: the old version shows the Settings version id that its publish stored.
func TestAnOldVersionShowsItsStoredSettingsVersion(t *testing.T) {
	s := newPEnv(t, nil)
	ref := s.draftWithRecipients(1)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-v1"); err != nil {
		t.Fatal(err)
	}
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, correction.Number, "key-v2"); err != nil {
		t.Fatal(err)
	}

	old, err := s.svc.GetVersion(s.ctx, ref.AnnouncementID, 1)
	if err != nil {
		t.Fatal(err)
	}
	wantID := queryString(t, s.pool, `SELECT id FROM settings_parameter_versions WHERE parameter_key = 'announcement.default_display_days'`)
	if old.Status != store.AnnouncementVersionStatusSUPERSEDED || old.SettingsVersions["announcement.default_display_days"] != wantID {
		t.Fatalf("status = %s, settings_versions = %v; want SUPERSEDED and %s", old.Status, old.SettingsVersions, wantID)
	}
}

// A5: `ack_count` and `pending_count` are nil for a version without the flag, in the version read and in the list.
func TestCountsAreNilForAVersionWithoutTheAcknowledgementFlag(t *testing.T) {
	s := newPEnv(t, nil)
	s.employeeIn(s.company)
	in := s.input()
	in.AckRequired = false
	ref := s.mustCreate(in)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-noack"); err != nil {
		t.Fatal(err)
	}
	withAck := s.draftWithRecipients(0)
	if _, err := s.svc.Publish(s.ctx, withAck.AnnouncementID, 1, "key-ack"); err != nil {
		t.Fatal(err)
	}

	v, err := s.svc.GetVersion(s.ctx, ref.AnnouncementID, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v.AckCount != nil || v.PendingCount != nil || v.RecipientCount != 1 {
		t.Fatalf("version counts = %v, %v, %d", v.AckCount, v.PendingCount, v.RecipientCount)
	}
	res, err := s.svc.List(s.ctx, announcement.ListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range res.Items {
		switch it.ID {
		case ref.AnnouncementID:
			if it.AckCount != nil {
				t.Fatalf("list ack_count = %d, want nil", *it.AckCount)
			}
		case withAck.AnnouncementID:
			if it.AckCount == nil || *it.AckCount != 0 {
				t.Fatalf("list ack_count = %v, want 0", it.AckCount)
			}
		}
	}
}

// D05, ADR 0026, ADR 0013: a sort column or order outside the whitelist, a take over 500, a page window over 10,000,
// and an unknown status answer 422 on the field. A valid sort orders the list.
func TestListValidatesItsQueryAndSorts(t *testing.T) {
	s := newSEnv(t, nil)
	for _, title := range []string{"B judul", "A judul", "C judul"} {
		in := s.input()
		in.Title = title
		s.mustCreate(in)
	}

	for _, c := range []struct {
		q     announcement.ListQuery
		field string
	}{
		{announcement.ListQuery{SortBy: "body"}, "sortBy"},
		{announcement.ListQuery{SortBy: "title; DROP TABLE announcements"}, "sortBy"},
		{announcement.ListQuery{SortOrder: "sideways"}, "sortOrder"},
		{announcement.ListQuery{Take: 501}, "take"},
		{announcement.ListQuery{Page: 21, Take: 500}, "page"},
		// page * take must not wrap around: these values overflow int64 when multiplied (qc09-F1).
		{announcement.ListQuery{Page: math.MaxInt, Take: 500}, "page"},
		{announcement.ListQuery{Page: math.MaxInt/2 + 1, Take: 2}, "page"},
		{announcement.ListQuery{Status: "SUPERSEDED"}, "status"},
	} {
		_, err := s.svc.List(s.ctx, c.q)
		wantFieldIssue(t, err, c.field)
	}

	titles := func(q announcement.ListQuery) string {
		res, err := s.svc.List(s.ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, it := range res.Items {
			out = append(out, it.Title[:1])
		}
		return strings.Join(out, "")
	}
	if got := titles(announcement.ListQuery{SortBy: "title", SortOrder: "asc"}); got != "ABC" {
		t.Fatalf("title asc = %s", got)
	}
	if got := titles(announcement.ListQuery{SortBy: "title", SortOrder: "desc"}); got != "CBA" {
		t.Fatalf("title desc = %s", got)
	}
	res, err := s.svc.List(s.ctx, announcement.ListQuery{SortBy: "title", SortOrder: "asc", Page: 2, Take: 2})
	if err != nil || res.Total != 3 || len(res.Items) != 1 || res.Items[0].Title != "C judul" {
		t.Fatalf("page 2 = %+v, %v", res, err)
	}
	if res, err := s.svc.List(s.ctx, announcement.ListQuery{Status: "PUBLISHED"}); err != nil || len(res.Items) != 0 {
		t.Fatalf("status filter = %+v, %v", res.Items, err)
	}
}

// The detail holds the audience with names, the current version, an open correction, and the history newest first.
func TestGetReturnsTheDetailWithTheOpenCorrection(t *testing.T) {
	s := newPEnv(t, nil)
	draft := s.mustCreate(s.input())
	d, err := s.svc.Get(s.ctx, draft.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Current.Number != 1 || d.Open != nil || len(d.Versions) != 1 || d.RecipientsFixedAt != nil {
		t.Fatalf("first draft detail = %+v", d)
	}
	if len(d.Audience.Companies) != 1 || d.Audience.Companies[0].ID != s.company || d.Audience.Companies[0].Name == "" {
		t.Fatalf("audience companies = %+v", d.Audience.Companies)
	}

	ref := s.draftWithRecipients(1)
	if _, err := s.svc.Publish(s.ctx, ref.AnnouncementID, 1, "key-pub"); err != nil {
		t.Fatal(err)
	}
	correction, err := s.svc.CreateCorrection(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	d, err = s.svc.Get(s.ctx, ref.AnnouncementID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Current.Number != 1 || d.Current.Status != store.AnnouncementVersionStatusPUBLISHED || d.Open == nil ||
		d.Open.ID != correction.VersionID || d.RecipientsFixedAt == nil {
		t.Fatalf("detail = current %d %s, open %v", d.Current.Number, d.Current.Status, d.Open)
	}
	if len(d.Versions) != 2 || d.Versions[0].Number != 2 || d.Versions[1].Number != 1 {
		t.Fatalf("versions = %+v, want newest first", d.Versions)
	}
	if d.Current.ContentHash == nil || len(*d.Current.ContentHash) != 64 || d.Current.AckCount == nil {
		t.Fatalf("current version = %+v", d.Current)
	}
	if d.Open.ContentHash != nil || d.Open.AckCount != nil {
		t.Fatalf("open version = %+v, want no hash and no ack count", d.Open)
	}

	_, err = s.svc.GetVersion(s.ctx, ref.AnnouncementID, 9)
	wantApp(t, err, 404, "")
}

// AC55, api.md #16: the form config reads Settings; a missing key answers 422 that names it.
func TestFormConfigReadsSettingsAndFailsClosed(t *testing.T) {
	s := newSEnv(t, map[string]string{"announcement.ack_required_default": "true", "announcement.default_display_days": "21"})
	cfg, err := s.svc.FormConfig(s.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AckRequiredDefault || cfg.DefaultDisplayDays != 21 {
		t.Fatalf("config = %+v, want true and 21", cfg)
	}

	for _, key := range []string{"announcement.ack_required_default", "announcement.default_display_days"} {
		missing := newSEnv(t, map[string]string{key: ""})
		_, err := missing.svc.FormConfig(missing.ctx)
		app := wantApp(t, err, 422, "SETTING_NOT_SET")
		if !strings.Contains(app.Message, key) {
			t.Fatalf("message = %q, want the key %s", app.Message, key)
		}
	}
}
