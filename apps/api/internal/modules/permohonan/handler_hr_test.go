package permohonan

// Pure tests of the HR and approver handlers (plan T51). They need no database: the bodies, the helpers, the mapping of
// a queue page, and the key list of each route in routes.go. The route tests with a database are routes_hr_db_test.go.

import (
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/permohonan/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/approvalinbox"
)

func TestCheckDateRange(t *testing.T) {
	d := func(day int) *time.Time {
		v := time.Date(2027, time.January, day, 0, 0, 0, 0, time.UTC)
		return &v
	}
	for _, c := range []struct {
		name     string
		from, to *time.Time
		bad      bool
	}{
		{"open range", nil, nil, false},
		{"only from", d(5), nil, false},
		{"same day", d(5), d(5), false},
		{"in order", d(5), d(9), false},
		{"reversed", d(9), d(5), true},
	} {
		err := checkDateRange(c.from, c.to)
		if c.bad {
			wantApp(t, err, http.StatusUnprocessableEntity, "VALIDATION_ERROR")
		} else if err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	from := time.Date(2027, time.January, 1, 0, 0, 0, 0, time.UTC)
	long := from.AddDate(0, 0, 367)
	wantApp(t, checkDateRange(&from, &long), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	edge := from.AddDate(0, 0, 366)
	if err := checkDateRange(&from, &edge); err != nil {
		t.Errorf("366 days: %v", err)
	}
}

func TestEscapeLike(t *testing.T) {
	for in, want := range map[string]string{"budi": "budi", "50%": `50\%`, "a_b": `a\_b`, `c\d`: `c\\d`} {
		if got := escapeLike(in); got != want {
			t.Errorf("escapeLike(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCheckGUID(t *testing.T) {
	if err := checkGUID(goodKey, "employee_id"); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"", "emp1", goodKey + "0"} {
		wantApp(t, checkGUID(v, "employee_id"), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
}

// BR11, AB7: the on-behalf body maps the employee, the reason, and the parent; it refuses a field that the server owns.
func TestCreateOnBehalfBodyForm(t *testing.T) {
	var body contract.RequestPermohonanCreateOnBehalf
	raw := `{"kind":"TIME_OFF","leave_type_id":"t1","start_date":"2027-02-01","employee_id":"` + goodKey + `",
		"on_behalf_reason":"Karyawan sakit mendadak","idempotency_key":"` + goodKey + `","previous_request_id":"p1"}`
	if err := decodeStrict(strings.NewReader(raw), &body); err != nil {
		t.Fatal(err)
	}
	f := onBehalfCreateForm(body)
	if f.EmployeeID != goodKey || f.OnBehalfReason != "Karyawan sakit mendadak" || f.PreviousRequestID != "p1" || f.Kind != store.PermohonanKindTIMEOFF {
		t.Fatalf("form = %+v", f)
	}
	if f.OnBehalf {
		t.Fatal("the handler must not set OnBehalf: the service sets it (CreateOnBehalf)")
	}
	for _, field := range []string{`"status":"APPROVED"`, `"units":4`, `"created_on_behalf_by":"x"`} {
		var other contract.RequestPermohonanCreateOnBehalf
		wantApp(t, decodeStrict(strings.NewReader(`{"kind":"TIME_OFF",`+field+`}`), &other), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}

	var preview contract.RequestPermohonanPreviewOnBehalf
	raw = `{"kind":"DAY_CHANGE","work_date":"2027-02-01","employee_id":"` + goodKey + `"}`
	if err := decodeStrict(strings.NewReader(raw), &preview); err != nil {
		t.Fatal(err)
	}
	if p := onBehalfPreviewForm(preview); p.EmployeeID != goodKey || p.Kind != store.PermohonanKindDAYCHANGE {
		t.Fatalf("preview form = %+v", p)
	}
}

func TestDecisionBodyRefusesUnknownField(t *testing.T) {
	var body contract.RequestPermohonanDecision
	raw := `{"decision":"APPROVE","step_order":2,"idempotency_key":"` + goodKey + `","note":"ok"}`
	if err := decodeStrict(strings.NewReader(raw), &body); err != nil || body.StepOrder != 2 || body.Decision != "APPROVE" || body.Note == nil {
		t.Fatalf("decode = %v, %+v", err, body)
	}
	for _, field := range []string{`"approver":"x"`, `"status":"APPROVED"`, `"employee_id":"x"`} {
		var other contract.RequestPermohonanDecision
		wantApp(t, decodeStrict(strings.NewReader(`{"decision":"APPROVE",`+field+`}`), &other), http.StatusUnprocessableEntity, "VALIDATION_ERROR")
	}
}

// AC36: a row of this module and a row of another source map to the wire item with the source label of the contract.
func TestInboxResponseMapsRows(t *testing.T) {
	submitted := time.Date(2027, time.January, 4, 3, 0, 0, 0, time.UTC)
	due := submitted.Add(48 * time.Hour)
	start := time.Date(2027, time.January, 18, 0, 0, 0, 0, time.UTC)
	status, level, typeName := "PENDING", "DIRECT", "Cuti tahunan"
	page := 1
	total := 2
	res := inboxResult{
		Tab: tabTeam, Take: 25, Page: &page, Total: &total, Failed: []string{}, NextCursor: "abc",
		Rows: []queueRow{
			{Source: sourcePermohonan, Item: approvalinbox.Item{Kind: "TIME_OFF", ID: "r1", Reference: "PMH-00000001", EmployeeID: "e1", SubmittedAt: submitted, DueAt: &due},
				EmployeeName: "Ani", TypeName: &typeName, StartDate: &start, EndDate: &start, Status: &status, Level: &level},
			{Source: kindOvertimeOrder, Item: approvalinbox.Item{Kind: kindOvertimeOrder, ID: "o1", Reference: "OVT-1", EmployeeID: "e2", SubmittedAt: submitted}, EmployeeName: "Budi"},
		},
	}
	out := inboxResponse(res)
	if len(out.Items) != 2 || out.NextCursor == nil || *out.NextCursor != "abc" || out.Tab != "team" || out.Partial {
		t.Fatalf("response = %+v", out)
	}
	first, second := out.Items[0], out.Items[1]
	if first.Source != "permohonan" || first.Kind != "TIME_OFF" || first.DueAt == nil || first.Status == nil || first.Level == nil || first.StartDate == nil {
		t.Fatalf("first = %+v", first)
	}
	if second.Source != "overtime" || second.Kind != "OVERTIME_ORDER" || second.DueAt != nil || second.Status != nil || second.Level != nil || second.TypeName != nil {
		t.Fatalf("second = %+v", second)
	}
}

// S01, BSEC001: each HR route names its key list in routes.go. The test reads the file, so a route that loses its key
// list or takes the wrong one fails here with no database.
func TestHRRoutesNameKeys(t *testing.T) {
	raw, err := os.ReadFile("routes.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(raw)
	keyLists := map[string][]string{
		"inboxKeys":  {"PermohonanApprove", "PermohonanHrStepApprove", "OvertimeOrderApprove", "OvertimeHrStepApprove"},
		"readKeys":   {"PermohonanRead", "PermohonanApprove", "PermohonanHrStepApprove"},
		"decideKeys": {"PermohonanApprove", "PermohonanHrStepApprove"},
		"read":       {"PermohonanRead"},
		"onBehalf":   {"PermohonanCreateOnbehalf"},
	}
	for name, keys := range keyLists {
		def := regexp.MustCompile(`(?m)^\t` + name + ` := middleware\.Require(?:Any)?Perm\(([^)]*)\)`).FindStringSubmatch(src)
		if def == nil {
			t.Fatalf("routes.go does not define %s", name)
		}
		var got []string
		for _, k := range strings.Split(def[1], ",") {
			got = append(got, strings.TrimPrefix(strings.TrimSpace(k), "rbac."))
		}
		if strings.Join(got, ",") != strings.Join(keys, ",") {
			t.Errorf("%s holds %v, want %v", name, got, keys)
		}
	}
	routes := []string{
		`"GET "+basePath+"/inbox", h.inboxList, inboxKeys`,
		`"GET "+basePath+"/requests", h.hrList, read`,
		`"POST "+basePath+"/requests", h.hrCreate, chain(self, onBehalf)`,
		`"POST "+basePath+"/requests/preview", h.hrPreview, onBehalf`,
		`"GET "+basePath+"/requests/{id}", h.hrGet, readKeys`,
		`"GET "+basePath+"/requests/{id}/attachments/{aid}", h.hrAttachmentURL, readKeys`,
		`"POST "+basePath+"/requests/{id}/decisions", h.decide, chain(self, decideKeys)`,
		`"GET "+basePath+"/form-options", h.hrFormOptions, onBehalf`,
		`"GET "+basePath+"/lookups/employees", h.hrLookupEmployees, onBehalf`,
	}
	for _, route := range routes {
		// The argument must end at `,` or `)`: `read` must not match `readKeys` (tobp2-r1-r1-s1-F1).
		if !regexp.MustCompile(regexp.QuoteMeta("route("+route) + `[,)]`).MatchString(src) {
			t.Errorf("routes.go has no route(%s...)", route)
		}
	}
}
