package announcement_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/announcement/store"
)

// These tests run SQL against the real migrated tables. They use no service code: each rule must hold for every
// writer (D13, T04).

// AC51: a DRAFT to PUBLISHED update that also changes the body is refused, even when the new hash matches the new body.
func TestGuardRefusesAPublishThatChangesTheBody(t *testing.T) {
	e := newEnv(t)
	version := e.draft(e.announcement(), 1)

	err := e.exec(`UPDATE announcement_versions SET status = 'PUBLISHED', body = 'Isi lain', published_at = now(),
		content_hash = encode(sha256(convert_to(jsonb_build_array(title, 'Isi lain')::text, 'UTF8')), 'hex'),
		display_ends_at = now() + interval '1 day', settings_versions = '{}'::jsonb, updated_at = now() WHERE id = $1`, version)

	wantPg(t, err, pgRestrictViolation, "announcement_versions_guard")
	if got := queryString(t, e.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, version); got != "DRAFT" {
		t.Fatalf("status = %s, want DRAFT", got)
	}
}

// AC51: a stored hash that is not the hash of the stored title and body is refused.
func TestCheckRefusesAHashThatIsNotTheHashOfTheText(t *testing.T) {
	e := newEnv(t)
	version := e.draft(e.announcement(), 1)

	err := e.exec(`UPDATE announcement_versions SET status = 'PUBLISHED', published_at = now(),
		content_hash = repeat('a', 64), display_ends_at = now() + interval '1 day', settings_versions = '{}'::jsonb,
		updated_at = now() WHERE id = $1`, version)

	wantPg(t, err, pgCheck, "announcement_versions_content_hash_matches_content")
}

// The hash must be lower-case hex of 64 characters. An INSERT skips the guard trigger, so the format check answers.
func TestCheckRefusesAMalformedHash(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()

	err := e.exec(`INSERT INTO announcement_versions (announcement_id, number, title, body, status, ack_required, published_at,
			content_hash, display_ends_at, settings_versions, updated_at)
		VALUES ($1, 1, 'T', 'B', 'PUBLISHED', true, now(), repeat('A', 64), now(), '{}'::jsonb, now())`, announcement)

	wantPg(t, err, pgCheck, "announcement_versions_content_hash_format_check")
}

// AC51: an acknowledgement whose account is not the account of the recipient employee is refused.
func TestAcknowledgementRefusesAnAccountOfAnotherEmployee(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	version := e.published(announcement, 1)
	employee, account := e.employee()
	_, otherAccount := e.employee()
	recipient := e.recipient(announcement, employee)

	err := e.acknowledge(announcement, version, recipient, employee, otherAccount)
	wantPg(t, err, pgForeignKey, "announcement_acknowledgements_employee_account_fkey")

	if err := e.acknowledge(announcement, version, recipient, employee, account); err != nil {
		t.Fatalf("an acknowledgement with the own account must succeed: %v", err)
	}
}

// An acknowledgement names a recipient of the same announcement and the exact hash of the version.
func TestAcknowledgementRefusesAWrongHashAndAForeignRecipient(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	other := e.announcement()
	version := e.published(announcement, 1)
	employee, account := e.employee()
	recipient := e.recipient(announcement, employee)
	otherRecipient := e.recipient(other, employee)

	wrongHash := e.exec(`INSERT INTO announcement_acknowledgements (announcement_id, version_id, recipient_id, employee_id, account_id, content_hash)
		VALUES ($1, $2, $3, $4, $5, repeat('b', 64))`, announcement, version, recipient, employee, account)
	wantPg(t, wrongHash, pgForeignKey, "announcement_acknowledgements_version_fkey")

	foreign := e.acknowledge(announcement, version, otherRecipient, employee, account)
	wantPg(t, foreign, pgForeignKey, "announcement_acknowledgements_recipient_fkey")
}

// BR16: one acknowledgement per recipient and version.
func TestAcknowledgementIsUniquePerRecipientAndVersion(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	version := e.published(announcement, 1)
	employee, account := e.employee()
	recipient := e.recipient(announcement, employee)

	if err := e.acknowledge(announcement, version, recipient, employee, account); err != nil {
		t.Fatalf("first acknowledgement: %v", err)
	}
	wantPg(t, e.acknowledge(announcement, version, recipient, employee, account), pgUnique, "announcement_acknowledgements_recipient_id_version_id_key")
}

// AC29 (AB10): an acknowledgement and a recipient are append-only: update and delete are refused.
func TestRecipientsAndAcknowledgementsAreAppendOnly(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	version := e.published(announcement, 1)
	employee, account := e.employee()
	recipient := e.recipient(announcement, employee)
	if err := e.acknowledge(announcement, version, recipient, employee, account); err != nil {
		t.Fatalf("acknowledge: %v", err)
	}

	wantPg(t, e.exec(`UPDATE announcement_acknowledgements SET acknowledged_at = now()`), pgRestrictViolation, "")
	wantPg(t, e.exec(`DELETE FROM announcement_acknowledgements`), pgRestrictViolation, "")
	wantPg(t, e.exec(`UPDATE announcement_recipients SET employee_id = employee_id`), pgRestrictViolation, "")
	wantPg(t, e.exec(`DELETE FROM announcement_recipients`), pgRestrictViolation, "")

	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_acknowledgements`); got != 1 {
		t.Fatalf("acknowledgements = %d, want 1", got)
	}
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_recipients`); got != 1 {
		t.Fatalf("recipients = %d, want 1", got)
	}
}

// AC4: an EXPIRED version never goes back to PUBLISHED or SCHEDULED. The guard trigger refuses the pair.
func TestGuardRefusesAnExpiredVersionBackToPublishedOrScheduled(t *testing.T) {
	e := newEnv(t)
	version := e.published(e.announcement(), 1)
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'EXPIRED', ended_at = now(), updated_at = now() WHERE id = $1`, version)

	wantPg(t, e.exec(`UPDATE announcement_versions SET status = 'PUBLISHED' WHERE id = $1`, version), pgRestrictViolation, "announcement_versions_guard")
	wantPg(t, e.exec(`UPDATE announcement_versions SET status = 'SCHEDULED', publish_at = now() + interval '1 day' WHERE id = $1`, version),
		pgRestrictViolation, "announcement_versions_guard")

	if got := queryString(t, e.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, version); got != "EXPIRED" {
		t.Fatalf("status = %s, want EXPIRED", got)
	}
	// The allowed pair still works: EXPIRED to ARCHIVED.
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'ARCHIVED', updated_at = now() WHERE id = $1`, version)
}

// AC1: the title, body, flag, and due date of a version that left DRAFT never change.
func TestGuardRefusesAChangeOfAPublishedText(t *testing.T) {
	e := newEnv(t)
	version := e.published(e.announcement(), 1)

	for _, set := range []string{
		`title = 'Lain'`, `body = 'Lain'`, `ack_required = false`, `due_date = '2027-03-15'`,
		`display_ends_at = now() + interval '30 days'`, `published_at = now()`, `settings_versions = '{"x":"y"}'::jsonb`,
	} {
		err := e.exec(`UPDATE announcement_versions SET `+set+` WHERE id = $1`, version)
		if err == nil {
			t.Fatalf("update %q was accepted", set)
		}
		wantPg(t, err, pgRestrictViolation, "announcement_versions_guard")
	}
	// The same holds after the version is SUPERSEDED.
	mustExec(t, e.pool, `UPDATE announcement_versions SET status = 'SUPERSEDED' WHERE id = $1`, version)
	wantPg(t, e.exec(`UPDATE announcement_versions SET body = 'Lain' WHERE id = $1`, version), pgRestrictViolation, "announcement_versions_guard")
}

// BR3: a DRAFT edit is allowed (the guard does not block the normal path).
func TestGuardAllowsADraftEdit(t *testing.T) {
	e := newEnv(t)
	version := e.draft(e.announcement(), 1)

	mustExec(t, e.pool, `UPDATE announcement_versions SET title = 'Baru', body = 'Isi baru', due_date = '2027-03-15', updated_at = now() WHERE id = $1`, version)
}

// AC6: at most one open (DRAFT or SCHEDULED) version, and at most one PUBLISHED version, per announcement.
func TestPartialUniqueIndexesKeepOneOpenDraftAndOnePublished(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	published := e.published(announcement, 1)
	e.draft(announcement, 2)

	err := e.exec(`INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, updated_at)
		VALUES ($1, 3, 'T', 'B', true, now())`, announcement)
	wantPg(t, err, pgUnique, "announcement_versions_one_open_draft")

	// A second PUBLISHED version: a draft of another announcement cannot help, so write it as a new version of the same one.
	other := e.announcement()
	e.published(other, 1)
	second := queryString(t, e.pool, `INSERT INTO announcement_versions (announcement_id, number, title, body, ack_required, updated_at)
		VALUES ($1, 2, 'T', 'B', true, now()) RETURNING id`, other)
	wantPg(t, e.exec(publishSQL, second), pgUnique, "announcement_versions_one_published")

	if got := queryString(t, e.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, published); got != "PUBLISHED" {
		t.Fatalf("status = %s, want PUBLISHED", got)
	}
}

// BR4: a correction publishes by superseding the old version first, in one transaction.
func TestSupersedeThenPublishInOneTransaction(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	first := e.published(announcement, 1)
	second := e.draft(announcement, 2)

	tx, err := e.pool.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	q := store.New(tx)
	if n, err := q.SupersedeCurrent(context.Background(), announcement); err != nil || n != 1 {
		t.Fatalf("SupersedeCurrent = %d, %v; want 1, nil", n, err)
	}
	if _, err := tx.Exec(context.Background(), publishSQL, second); err != nil {
		t.Fatalf("publish version 2: %v", err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatalf("commit: %v", err)
	}

	if got := queryString(t, e.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, first); got != "SUPERSEDED" {
		t.Fatalf("version 1 = %s, want SUPERSEDED", got)
	}
	if got := queryString(t, e.pool, `SELECT status::text FROM announcement_versions WHERE id = $1`, second); got != "PUBLISHED" {
		t.Fatalf("version 2 = %s, want PUBLISHED", got)
	}
}

// BR6, BR7: at commit, all_companies is true exactly when the announcement has no company row.
func TestDeferredCompanyRuleChecksTheAudienceAtCommit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	// all_companies = false with no company row: the commit fails.
	tx, err := e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, tx, `INSERT INTO announcements (id, audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('ann-no-company', 'filters', false, 'acc', 'HR', now())`)
	wantPg(t, tx.Commit(ctx), pgCheck, "announcement_audience_companies_rule")

	// all_companies = true with a company row: the commit fails.
	tx, err = e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, tx, `INSERT INTO announcements (id, audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('ann-both', 'filters', true, 'acc', 'HR', now())`)
	mustTx(t, tx, `INSERT INTO announcement_audience_companies (announcement_id, company_id) VALUES ('ann-both', $1)`, e.company)
	wantPg(t, tx.Commit(ctx), pgCheck, "announcement_audience_companies_rule")

	// all_companies = false with one company row, written in the same transaction: the commit succeeds.
	tx, err = e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, tx, `INSERT INTO announcements (id, audience_mode, all_companies, created_by_account_id, created_by_name, updated_at)
		VALUES ('ann-ok', 'filters', false, 'acc', 'HR', now())`)
	mustTx(t, tx, `INSERT INTO announcement_audience_companies (announcement_id, company_id) VALUES ('ann-ok', $1)`, e.company)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("a valid audience must commit: %v", err)
	}

	// Removing the last company row without setting all_companies fails at commit.
	tx, err = e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, tx, `DELETE FROM announcement_audience_companies WHERE announcement_id = 'ann-ok'`)
	wantPg(t, tx.Commit(ctx), pgCheck, "announcement_audience_companies_rule")

	// Deleting a first DRAFT announcement with its company rows passes the rule (the announcement no longer exists).
	tx, err = e.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	mustTx(t, tx, `DELETE FROM announcement_audience_companies WHERE announcement_id = 'ann-ok'`)
	mustTx(t, tx, `DELETE FROM announcements WHERE id = 'ann-ok'`)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("delete of a whole announcement must commit: %v", err)
	}
}

func mustTx(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("exec %q: %v", sql, err)
	}
}

// BR9, BR10: before the first publish the audience changes freely; after recipients_fixed_at is set it never changes.
func TestAudienceIsLockedAfterTheRecipientsAreFixed(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	employee, _ := e.employee()
	mustExec(t, e.pool, `INSERT INTO reference_list_kinds (kind) VALUES ('location_type') ON CONFLICT DO NOTHING`)
	locationType := queryString(t, e.pool, `INSERT INTO reference_list_items (kind, code, name, active, updated_at)
		VALUES ('location_type', 'ANC_LT', 'ANC_LT', true, now()) ON CONFLICT (kind, code) DO UPDATE SET active = true RETURNING id`)
	location := queryString(t, e.pool, `INSERT INTO locations (company_id, code, name, location_type_id, time_zone, updated_at)
		VALUES ($1, 'ANCL', 'ANCL', $2, 'Asia/Jakarta', now()) RETURNING id`, e.company, locationType)

	// Free before the claim.
	mustExec(t, e.pool, `INSERT INTO announcement_audience_locations (announcement_id, location_id) VALUES ($1, $2)`, announcement, location)
	mustExec(t, e.pool, `INSERT INTO announcement_audience_employees (announcement_id, employee_id) VALUES ($1, $2)`, announcement, employee)
	mustExec(t, e.pool, `DELETE FROM announcement_audience_employees WHERE announcement_id = $1`, announcement)

	mustExec(t, e.pool, `UPDATE announcements SET recipients_fixed_at = now(), recipients_fixed_date = '2026-12-23', updated_at = now() WHERE id = $1`, announcement)

	wantPg(t, e.exec(`INSERT INTO announcement_audience_employees (announcement_id, employee_id) VALUES ($1, $2)`, announcement, employee),
		pgRestrictViolation, "announcement_audience_locked")
	wantPg(t, e.exec(`DELETE FROM announcement_audience_locations WHERE announcement_id = $1`, announcement),
		pgRestrictViolation, "announcement_audience_locked")
	wantPg(t, e.exec(`INSERT INTO announcement_audience_divisions (announcement_id, division_id) VALUES ($1, 'div')`, announcement),
		pgRestrictViolation, "announcement_audience_locked")
	wantPg(t, e.exec(`INSERT INTO announcement_audience_positions (announcement_id, position_id) VALUES ($1, 'pos')`, announcement),
		pgRestrictViolation, "announcement_audience_locked")
	wantPg(t, e.exec(`INSERT INTO announcement_audience_companies (announcement_id, company_id) VALUES ($1, $2)`, announcement, e.company),
		pgRestrictViolation, "announcement_audience_locked")
	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_audience_locations WHERE announcement_id = $1`, announcement); got != 1 {
		t.Fatalf("locations = %d, want 1", got)
	}
}

// BR8, AC49: ClaimRecipientSnapshot changes one row once; the second claim changes none.
func TestClaimRecipientSnapshotChangesOneRowOnce(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	q := store.New(e.pool)
	params := store.ClaimRecipientSnapshotParams{
		ID: announcement, BusinessDate: pgtype.Date{Time: time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), Valid: true},
	}

	first, err := q.ClaimRecipientSnapshot(context.Background(), params)
	if err != nil || first != 1 {
		t.Fatalf("first claim = %d, %v; want 1, nil", first, err)
	}
	second, err := q.ClaimRecipientSnapshot(context.Background(), params)
	if err != nil || second != 0 {
		t.Fatalf("second claim = %d, %v; want 0, nil", second, err)
	}
	if got := queryString(t, e.pool, `SELECT recipients_fixed_date::text FROM announcements WHERE id = $1`, announcement); got != "2026-12-23" {
		t.Fatalf("recipients_fixed_date = %s, want 2026-12-23", got)
	}
}

// The request row is a replay log: it goes with its announcement and version (accepted deviation from RESTRICT).
func TestRequestRowsGoWithTheirAnnouncement(t *testing.T) {
	e := newEnv(t)
	announcement := e.announcement()
	version := e.draft(announcement, 1)
	mustExec(t, e.pool, `INSERT INTO announcement_requests (actor_account_id, idempotency_key, request_hash, action, announcement_id, version_id)
		VALUES ('acc', 'k1', '\x01', 'schedule', $1, $2)`, announcement, version)
	wantPg(t, e.exec(`INSERT INTO announcement_requests (actor_account_id, idempotency_key, request_hash, action, announcement_id, version_id)
		VALUES ('acc', 'k2', '\x01', 'bogus', $1, $2)`, announcement, version), pgCheck, "announcement_requests_action_check")

	mustExec(t, e.pool, `DELETE FROM announcement_versions WHERE id = $1`, version)
	mustExec(t, e.pool, `DELETE FROM announcements WHERE id = $1`, announcement)

	if got := queryInt(t, e.pool, `SELECT count(*)::int FROM announcement_requests`); got != 0 {
		t.Fatalf("requests = %d, want 0", got)
	}
}
