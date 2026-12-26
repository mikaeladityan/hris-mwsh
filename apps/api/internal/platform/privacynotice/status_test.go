package privacynotice_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/dbtest"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/privacynotice"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The reader touches only Postgres, so this package takes no Redis slot.
func TestMain(m *testing.M) {
	os.Exit(dbtest.Run(m, "platprivacynotice"))
}

func exec(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
}

func text(t testing.TB, pool *pgxpool.Pool, sql string, args ...any) string {
	t.Helper()
	var out string
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&out); err != nil {
		t.Fatalf("fixture: %v\n%s", err, sql)
	}
	return out
}

// day is a business date at midnight UTC: only its year, month, and day count.
func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

var jakarta = func() *time.Location {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	return loc
}()

// env is one clean database with company A and B, the employee types Tetap and Kontrak, and a workflow version that
// every published fixture version points to. Nothing else exists until a test adds it.
type env struct {
	t        *testing.T
	pool     *pgxpool.Pool
	reader   *privacynotice.Reader
	companyA string
	companyB string
	locA     string
	locB     string
	typeFT   string // employee type "Tetap"
	typePT   string // employee type "Kontrak"
	assign   string // assignment type PRIMARY
	arrange  string // work arrangement FULL_WFO
	workflow string
	seq      int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.Pool(t)
	clean := func() {
		exec(t, pool, `TRUNCATE privacy_notice_versions CASCADE`)
		dbtest.TruncateCascade(t, pool, `TRUNCATE employees CASCADE`)
		exec(t, pool, `DELETE FROM locations`)
		exec(t, pool, `DELETE FROM companies`)
	}
	dbtest.ResetAccessData(t, pool)
	clean()
	t.Cleanup(clean)
	dbtest.SeedBase(t, pool, nil)

	e := &env{t: t, pool: pool}
	for _, kind := range []string{"location_type", "employee_type"} {
		exec(t, pool, `INSERT INTO reference_list_kinds (kind) VALUES ($1) ON CONFLICT DO NOTHING`, kind)
	}
	item := func(kind, code string) string {
		exec(t, pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at) VALUES ($1, $2, $2, true, now())
			ON CONFLICT (kind, code) DO UPDATE SET active = true`, kind, code)
		return text(t, pool, `SELECT id FROM reference_list_items WHERE kind = $1 AND code = $2`, kind, code)
	}
	locationType := item("location_type", "PN_LT")
	e.typeFT = item("employee_type", "PN_FT")
	e.typePT = item("employee_type", "PN_PT")
	e.assign = text(t, pool, `SELECT id FROM reference_list_items WHERE kind = 'assignment_type' AND code = 'PRIMARY'`)
	e.arrange = text(t, pool, `SELECT id FROM reference_list_items WHERE kind = 'work_arrangement' AND code = 'FULL_WFO'`)

	e.companyA = text(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PNA', 'PNA', now()) RETURNING id`)
	e.companyB = text(t, pool, `INSERT INTO companies (code, legal_name, updated_at) VALUES ('PNB', 'PNB', now()) RETURNING id`)
	e.locA = text(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'PNLA', 'PNLA', $2, 'Asia/Jakarta', now()) RETURNING id`, e.companyA, locationType)
	e.locB = text(t, pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'PNLB', 'PNLB', $2, 'Asia/Jakarta', now()) RETURNING id`, e.companyB, locationType)

	exec(t, pool, `INSERT INTO workflow_processes (key, name, approver_permissions, updated_at)
		VALUES ('privacy_notice.publication', 'Publikasi aviso privasi', '{privacy-notice:approve}', now()) ON CONFLICT (key) DO NOTHING`)
	// The versions of one process may not overlap, and the catalog sync seeded one: the test owns the process in its clone.
	exec(t, pool, `DELETE FROM workflow_versions WHERE process_key = 'privacy_notice.publication'`)
	e.workflow = text(t, pool, `INSERT INTO workflow_versions (process_key, effective_from, updated_at)
		VALUES ('privacy_notice.publication', '2026-01-01', now()) RETURNING id`)

	e.setGrace(0)
	return e
}

// setGrace gives the parameter `privacy_notice.ack_grace_days` one global version of D days. The catalog seed of the
// template database holds a version with the first value; it is replaced for this package only (each package owns
// its clone). A new reader follows, because direct inserts do not bump the settings revision of the reader cache.
func (e *env) setGrace(days int) {
	e.t.Helper()
	key := "privacy_notice.ack_grace_days"
	exec(e.t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = $1`, key)
	exec(e.t, e.pool, `INSERT INTO settings_parameter_versions (parameter_key, scope_level, value, effective_from, updated_at)
		VALUES ($1, 'global', to_jsonb($2::int), '2026-01-01', now())`, key, days)
	e.reader = privacynotice.New(settings.NewReader(), jakarta)
}

// employee seeds an account and an ACTIVE employee of the company, with a primary assignment of the employee type
// that covers 2026-01-01 onward. An empty typeID seeds no assignment.
func (e *env) employee(companyID, locationID, typeID string) string {
	e.t.Helper()
	e.seq++
	account := fmt.Sprintf("pn-acc-%d", e.seq)
	dbtest.SeedAccount(e.t, e.pool, account, "ACTIVE", "role")
	id := text(e.t, e.pool, `INSERT INTO employees (employee_number, company_id, account_id, status, full_name, join_date, updated_at)
		VALUES ($1, $2, $3, 'ACTIVE', 'Test Employee', '2026-01-01', now()) RETURNING id`,
		fmt.Sprintf("EMP20260101%04d", e.seq), companyID, account)
	if typeID != "" {
		exec(e.t, e.pool, `INSERT INTO employee_assignments (employee_id, assignment_type_id, division_id, position_id, location_id,
			employee_type_id, work_arrangement_id, priority, period, decided_by_account_id, decided_by_name, updated_at)
			VALUES ($1, $2, 'div', 'pos', $3, $4, $5, 1, daterange('2026-01-01', NULL), 'seed', 'Seed', now())`,
			id, e.assign, locationID, typeID, e.arrange)
	}
	return id
}

// version describes a published fixture version.
type version struct {
	no          int
	material    bool
	publishedAt string // an RFC 3339 instant
	companies   []string
	types       []string
}

// publish inserts a PUBLISHED version with its audience and returns its id.
func (e *env) publish(v version) string {
	e.t.Helper()
	id := text(e.t, e.pool, `INSERT INTO privacy_notice_versions (version_no, title, body, status, submit_round, material, content_hash,
		author_account_id, submitted_at, published_at, workflow_version_id, updated_at)
		VALUES ($1, 'Aviso', 'Isi aviso', 'PUBLISHED', 1, $2, $3, 'author', $4::timestamptz, $4::timestamptz, $5, now()) RETURNING id`,
		v.no, v.material, fmt.Sprintf("%064x", v.no), v.publishedAt, e.workflow)
	for _, company := range v.companies {
		exec(e.t, e.pool, `INSERT INTO privacy_notice_version_companies (version_id, company_id) VALUES ($1, $2)`, id, company)
	}
	for _, typeID := range v.types {
		exec(e.t, e.pool, `INSERT INTO privacy_notice_version_employee_types (version_id, employee_type_id) VALUES ($1, $2)`, id, typeID)
	}
	return id
}

// acknowledge inserts the acknowledgement of the employee for the version with the hash of the version.
func (e *env) acknowledge(employeeID, versionID string) {
	e.t.Helper()
	exec(e.t, e.pool, `INSERT INTO privacy_notice_acknowledgements (employee_id, version_id, content_hash, account_id)
		SELECT $1, v.id, v.content_hash, 'acc' FROM privacy_notice_versions v WHERE v.id = $2`, employeeID, versionID)
}

func (e *env) status(employeeID, date string) privacynotice.Status {
	e.t.Helper()
	got, err := e.reader.Status(context.Background(), e.pool, employeeID, day(date))
	if err != nil {
		e.t.Fatalf("Status(%s, %s): %v", employeeID, date, err)
	}
	return got
}

// wantStatus fails unless the answer matches. An empty wantVersion means "no required version".
func wantStatus(t *testing.T, got privacynotice.Status, required, compliant bool, wantVersion string) {
	t.Helper()
	if got.Required != required || got.Compliant != compliant || got.RequiredVersionID != wantVersion {
		t.Fatalf("status = {required: %t, compliant: %t, version: %q}, want {required: %t, compliant: %t, version: %q}",
			got.Required, got.Compliant, got.RequiredVersionID, required, compliant, wantVersion)
	}
}

// P-AC12: the audience is the company and, when the version lists employee types, the type of the effective
// assignment on the date. A version for company A and "Tetap" does not bind a "Kontrak" employee of company A or
// an employee of company B.
func TestStatusAudienceByCompanyAndEmployeeTypeIsRespected_PAC12(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}, types: []string{e.typeFT}})
	contract := e.employee(e.companyA, e.locA, e.typePT)
	permanent := e.employee(e.companyA, e.locA, e.typeFT)
	otherCompany := e.employee(e.companyB, e.locB, e.typeFT)

	wantStatus(t, e.status(contract, "2027-03-02"), false, true, "")
	wantStatus(t, e.status(otherCompany, "2027-03-02"), false, true, "")
	wantStatus(t, e.status(permanent, "2027-03-02"), true, false, v4)
}

// P-AC12 (positive control): a version with no employee type row binds every type of the company, and an employee
// with no assignment on the date matches a version without types only.
func TestStatusVersionWithoutTypeRowsBindsEveryTypeOfTheCompany_PAC12(t *testing.T) {
	e := newEnv(t)
	all := e.publish(version{no: 1, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	contract := e.employee(e.companyA, e.locA, e.typePT)
	noAssignment := e.employee(e.companyA, e.locA, "")

	wantStatus(t, e.status(contract, "2027-03-02"), true, false, all)
	wantStatus(t, e.status(noAssignment, "2027-03-02"), true, false, all)
}

// P-AC13: an account with no employee is never required. The reader gets an empty id or an unknown id.
func TestStatusForNoEmployeeIsNotRequired_PAC13(t *testing.T) {
	e := newEnv(t)
	e.publish(version{no: 1, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})

	wantStatus(t, e.status("", "2027-03-02"), false, true, "")
	wantStatus(t, e.status("no-such-employee", "2027-03-02"), false, true, "")
}

// P-AC14: an acknowledgement of version 2 (material) stays enough when version 3 (minor) is published later.
func TestStatusMinorVersionDoesNotBlock_PAC14(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	e.publish(version{no: 3, material: false, publishedAt: "2027-02-10T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	wantStatus(t, e.status(emp, "2027-02-11"), true, true, v2)
}

// P-AC15: D = 0, version 4 (material) is published, and the employee acknowledged version 2: on the day of
// publication the employee is not compliant and the required version is 4.
func TestStatusGraceZeroIsNotCompliantOnTheDay_PAC15(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	wantStatus(t, e.status(emp, "2027-03-01"), true, false, v4)
}

// P-AC16 and P-AC38: D = 7 and version 4 published on 2027-03-01 (the last compliant day is 2027-03-07, the interval
// is half open). Before the publication date the version is not required yet; after the interval the older
// acknowledgement of version 2 does not count, even much later.
func TestStatusGraceIntervalIsHalfOpen_PAC16_PAC38(t *testing.T) {
	e := newEnv(t)
	e.setGrace(7)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	wantStatus(t, e.status(emp, "2027-02-28"), true, true, v2) // version 4 is not yet published: version 2 is required and met
	wantStatus(t, e.status(emp, "2027-03-01"), true, true, v4)
	wantStatus(t, e.status(emp, "2027-03-07"), true, true, v4)
	wantStatus(t, e.status(emp, "2027-03-08"), true, false, v4)
	wantStatus(t, e.status(emp, "2027-03-20"), true, false, v4)
}

// graceEnd fails unless GraceEndsOn matches. An empty want means "no grace applies" (nil).
func graceEnd(t *testing.T, got privacynotice.Status, want string) {
	t.Helper()
	switch {
	case want == "" && got.GraceEndsOn != nil:
		t.Fatalf("GraceEndsOn = %s, want nil", got.GraceEndsOn.Format(time.DateOnly))
	case want != "" && got.GraceEndsOn == nil:
		t.Fatalf("GraceEndsOn = nil, want %s", want)
	case want != "" && got.GraceEndsOn.Format(time.DateOnly) != want:
		t.Fatalf("GraceEndsOn = %s, want %s", got.GraceEndsOn.Format(time.DateOnly), want)
	}
}

// GraceEndsOn is the published business date plus D: the first date with compliant false. It is set only while the
// grace makes the employee compliant (ui.md: the reminder on the employee page).
func TestStatusGraceEndsOnIsPublishedDatePlusDaysOnlyInsideGrace_PAC16(t *testing.T) {
	e := newEnv(t)
	e.setGrace(7)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	graceEnd(t, e.status(emp, "2027-02-28"), "") // version 4 is not published yet: version 2 is met, no grace
	graceEnd(t, e.status(emp, "2027-03-01"), "2027-03-08")
	graceEnd(t, e.status(emp, "2027-03-07"), "2027-03-08")
	graceEnd(t, e.status(emp, "2027-03-08"), "") // the grace is over: not compliant, no date
}

// P-AC39: D = 0 has no grace, so no date. A new hire has no grace either (P-AC17). An acknowledged employee has none.
func TestStatusGraceEndsOnIsNilWhenNoGraceApplies_PAC39(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	old := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(old, v2)
	graceEnd(t, e.status(old, "2027-03-01"), "") // D = 0

	e.setGrace(7)
	hire := e.employee(e.companyA, e.locA, e.typeFT)
	graceEnd(t, e.status(hire, "2027-03-02"), "") // no acknowledgement at all
	e.acknowledge(old, v4)
	graceEnd(t, e.status(old, "2027-03-02"), "") // met the required version
	graceEnd(t, e.status(e.employee(e.companyB, e.locB, e.typeFT), "2027-03-02"), "")
}

// P-AC38 (first date): with version 4 the only version, the date before its publication requires nothing.
func TestStatusBeforeThePublishedDateNothingIsRequired_PAC38(t *testing.T) {
	e := newEnv(t)
	e.setGrace(7)
	e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)

	wantStatus(t, e.status(emp, "2027-02-28"), false, true, "")
}

// P-AC17: a new hire with no acknowledgement at all has no grace, even with D = 7.
func TestStatusNewHireHasNoGrace_PAC17(t *testing.T) {
	e := newEnv(t)
	e.setGrace(7)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)

	wantStatus(t, e.status(emp, "2027-03-01"), true, false, v4)
	wantStatus(t, e.status(emp, "2027-03-03"), true, false, v4)
}

// P-AC39: D = 0, version 4 published on 2027-03-01, the employee acknowledged version 2: not compliant on that day;
// after the employee acknowledges version 4, compliant.
func TestStatusGraceZeroCompliantAfterAcknowledging_PAC39(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	wantStatus(t, e.status(emp, "2027-03-01"), true, false, v4)
	e.acknowledge(emp, v4)
	wantStatus(t, e.status(emp, "2027-03-01"), true, true, v4)
}

// P-AC40: after the grace, an acknowledgement of the required version is compliant.
func TestStatusAfterGraceAnAcknowledgementOfTheRequiredVersionIsCompliant_PAC40(t *testing.T) {
	e := newEnv(t)
	e.setGrace(7)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)
	wantStatus(t, e.status(emp, "2027-03-10"), true, false, v4) // the grace ended on 2027-03-08

	e.acknowledge(emp, v4)
	wantStatus(t, e.status(emp, "2027-03-11"), true, true, v4)
}

// P-AC25: nothing published gives required false. A draft, a version in review, and a minor version do not count.
func TestStatusNothingPublishedIsNotRequired_PAC25(t *testing.T) {
	e := newEnv(t)
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	wantStatus(t, e.status(emp, "2027-03-01"), false, true, "")

	e.publish(version{no: 1, material: false, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	exec(e.t, e.pool, `INSERT INTO privacy_notice_versions (title, body, status, author_account_id, updated_at)
		VALUES ('Draf', 'Isi', 'DRAFT', 'author', now())`)
	wantStatus(t, e.status(emp, "2027-03-01"), false, true, "")
}

// P-AC26: version 4 is required and not acknowledged: compliant false with the version id.
func TestStatusRequiredAndNotAcknowledgedIsNotCompliant_PAC26(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)

	wantStatus(t, e.status(emp, "2027-03-05"), true, false, v4)
}

// P-AC37: version 4 (material) is required, version 5 (minor) is the latest, and the employee acknowledged version
// 2. The required version stays 4. An acknowledgement of version 5 meets it.
func TestStatusLatestMinorAcknowledgementMeetsTheRequiredMaterialVersion_PAC37(t *testing.T) {
	e := newEnv(t)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	v5 := e.publish(version{no: 5, material: false, publishedAt: "2027-03-15T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)
	wantStatus(t, e.status(emp, "2027-03-20"), true, false, v4)

	e.acknowledge(emp, v5)
	wantStatus(t, e.status(emp, "2027-03-20"), true, true, v4)
}

// BR9: the required version is the latest published material version; a tie on the published time goes to the
// higher number.
func TestStatusTieOnPublishedTimeGoesToTheHigherNumber_PAC12(t *testing.T) {
	e := newEnv(t)
	e.publish(version{no: 6, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	v7 := e.publish(version{no: 7, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)

	wantStatus(t, e.status(emp, "2027-03-02"), true, false, v7)
}

// BR11: the published date is the local date by the business time zone. 2027-02-28 18:00 UTC is 2027-03-01 01:00 in
// Jakarta, so the version is required on 2027-03-01 and not on 2027-02-28.
func TestStatusPublishedDateUsesTheBusinessTimeZone_PAC16(t *testing.T) {
	e := newEnv(t)
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-02-28T18:00:00Z", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)

	wantStatus(t, e.status(emp, "2027-02-28"), false, true, "")
	wantStatus(t, e.status(emp, "2027-03-01"), true, false, v4)
}

// BR11 with no stored value: the key has no version that covers the date, the reader never answers from code, so it
// treats D as 0 and the employee with an old acknowledgement is not compliant on the day.
func TestStatusMissingGraceValueMeansNoGrace_PAC15(t *testing.T) {
	e := newEnv(t)
	exec(e.t, e.pool, `DELETE FROM settings_parameter_versions WHERE parameter_key = 'privacy_notice.ack_grace_days'`)
	e.reader = privacynotice.New(settings.NewReader(), jakarta)
	v2 := e.publish(version{no: 2, material: true, publishedAt: "2027-01-10T09:00:00+07:00", companies: []string{e.companyA}})
	v4 := e.publish(version{no: 4, material: true, publishedAt: "2027-03-01T09:00:00+07:00", companies: []string{e.companyA}})
	emp := e.employee(e.companyA, e.locA, e.typeFT)
	e.acknowledge(emp, v2)

	wantStatus(t, e.status(emp, "2027-03-01"), true, false, v4)
}
