// Package jobs sets up River, the job runner on Postgres (ADR 0034).
//
// cmd/worker runs the River client with workers. cmd/api only inserts jobs, through the
// insert-only client, and a job that must commit with its data uses InsertTx with the same
// transaction. Each job kind has one name constant here: the Go form of the old QUEUES registry.
// The workers of a kind live in their own module (activitylog, auth), never here.
package jobs

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
)

// Job kind names. A kind name is stored in the river_job table: never rename one.
const (
	// KindActivityLogCleanup deletes activity log rows past retention (BR14, ADR 0012).
	KindActivityLogCleanup = "activity_log_cleanup"
	// KindRefreshTokenCleanup deletes refresh token rows past retention (BR14, #341).
	KindRefreshTokenCleanup = "refresh_token_cleanup"
	// KindSettingsStepEscalation notifies the escalation target of a change step that passed its time limit (BR23).
	KindSettingsStepEscalation = "settings_step_escalation"
	// KindSettingsExpireChanges expires the pending changes whose start date began (BR18).
	KindSettingsExpireChanges = "settings_expire_changes"
	// KindEmployeeStart moves the PRE_ONBOARDING employees whose join date came to ACTIVE (employee BR5, BR12).
	KindEmployeeStart = "employee_start"
	// KindEmployeePasswordDeadline disables the accounts that kept the default password past the deadline (employee BR37, BR38).
	KindEmployeePasswordDeadline = "employee_password_deadline"
	// KindEmployeeImportPublish creates the employees of one approved import batch in one transaction (employee BR32).
	KindEmployeeImportPublish = "employee_import_publish"
	// KindEmployeeImportCleanup expires the idle import batches and deletes the stale credential files (employee BR36, BR55).
	KindEmployeeImportCleanup = "employee_import_cleanup"
	// KindOrganizationJabatanSyncgives the account the Jabatan of a primary assignment that started (organization BR12, BR13).
	KindOrganizationJabatanSync = "organization_jabatan_sync"
	// KindOrganizationContractExpiry warns the HR accounts about contracts that end soon (organization BR22).
	KindOrganizationContractExpiry = "organization_contract_expiry"
	// KindNotificationPushFanout turns new notification rows into one send job per subscription (BR34).
	KindNotificationPushFanout = "notification_push_fanout"
	// KindNotificationPushSend sends one Web Push message to one subscription (BR41).
	KindNotificationPushSend = "notification_push_send"
	// KindAnnouncementPublishDue publishes the SCHEDULED announcement versions whose publish time came (announcement BR11).
	KindAnnouncementPublishDue = "announcement_publish_due"
	// KindAnnouncementExpireDue moves the PUBLISHED versions whose display end passed to EXPIRED (announcement BR12).
	KindAnnouncementExpireDue = "announcement_expire_due"
	// KindAnnouncementNotify writes the publish notifications of one chunk of recipients (announcement BR21).
	KindAnnouncementNotify = "announcement_notify"
	// KindAnnouncementRemind sends the acknowledgement reminders that are due (announcement BR22).
	KindAnnouncementRemind = "announcement_remind"
	// KindAttendanceStatusRebuild rebuilds the daily status and the anomalies of the last days, every 15 minutes (attendance BR19).
	KindAttendanceStatusRebuild = "attendance_status_rebuild"
	// KindAttendanceEvidenceRetention deletes the selfie and the GPS of a punch after the retention months (attendance BR25).
	KindAttendanceEvidenceRetention = "attendance_evidence_retention"
	// KindAttendanceAttemptsCleanup deletes the refused-punch rows older than 90 days (attendance BR41).
	KindAttendanceAttemptsCleanup = "attendance_attempts_cleanup"
	// KindAttendanceRejudge judges again the days that an approved or cancelled time off changed (attendance delta-time-off §3).
	KindAttendanceRejudge = "attendance_rejudge"
	// KindImportRunCleanup deletes expired import previews and finished import runs (import platform BR16).
	KindImportRunCleanup = "import_run_cleanup"
	// KindSettingsMasterDataImport writes the valid rows of a Data Master import of the settings module (settings BR42, BR51).
	KindSettingsMasterDataImport = "settings_master_data_import"
	// KindOrganizationContractTypeImport writes the valid rows of a contract type import (organization BR27).
	KindOrganizationContractTypeImport = "organization_contract_type_import"
	// KindRBACStructureImport writes the valid rows of a division or position import (rbac BR9).
	KindRBACStructureImport = "rbac_structure_import"
	// KindCalendarEntryImport makes the change requests of a previewed entry CSV import (calendar BR48, BR49).
	KindCalendarEntryImport = "calendar_entry_import"
	// KindCalendarSourceCSVImport stores a previewed source CSV as the snapshot and reconciles the calendars (calendar BR51).
	KindCalendarSourceCSVImport = "calendar_source_csv_import"
	// KindScheduleAssignmentImport writes the valid rows of a previewed assignment CSV import (schedule BR43).
	KindScheduleAssignmentImport = "schedule_assignment_import"
	// KindLeaveAnnualGrant grants the annual leave of each employee on the work anniversary, daily at 01:00 (leave BR3).
	KindLeaveAnnualGrant = "leave_annual_grant"
	// KindLeaveLotExpiry expires the free units of the lapsed leave lots and carries the allowed days, daily at 01:30 (leave BR4, BR5).
	KindLeaveLotExpiry = "leave_lot_expiry"
	// KindLeaveAdjustmentImport writes the valid rows of a previewed adjustment upload, one ADJUST per row (leave BR16, BR18).
	KindLeaveAdjustmentImport = "leave_adjustment_import"
	// KindPermohonanExpire expires the PENDING time off and day change requests whose first date or review window passed, daily (permohonan BR18).
	KindPermohonanExpire = "permohonan_expire"
	// KindPermohonanEscalate notifies the escalation key holders of a current step past its time limit, every 15 minutes (permohonan BR21).
	KindPermohonanEscalate = "permohonan_escalate"
	// KindOvertimeOrderExpire sets EXPIRED on the PENDING and APPROVED overtime orders whose window started, every 15 minutes (overtime BR4).
	KindOvertimeOrderExpire = "overtime_order_expire"
	// KindOvertimeOrderEscalate tells the holders of the escalation key about the overtime approval steps that passed their due time, every 15 minutes (overtime flow section 4).
	KindOvertimeOrderEscalate = "overtime_order_escalate"
	// KindOvertimeRealization writes the realization proposal of the ACTIVE overtime orders whose window ended, every 15 minutes (overtime BR8).
	KindOvertimeRealization = "overtime_realization"
	// KindOvertimeHolidayPropose proposes the holiday work records and their compensatory units, every day at 03:00 (overtime BR11, BR12).
	KindOvertimeHolidayPropose = "overtime_holiday_propose"
)

// Migrate brings River's own tables up to the current version. cmd/migrate calls it after the
// goose files, so one run sets up every table. It is safe to run again.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	migrator, err := rivermigrate.New(riverpgxv5.New(pool), nil)
	if err != nil {
		return fmt.Errorf("jobs: new migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil); err != nil {
		return fmt.Errorf("jobs: migrate river: %w", err)
	}
	return nil
}

// NewInsertOnlyClient returns the client of cmd/api. It has no workers and never runs a job.
func NewInsertOnlyClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{Logger: slog.Default()})
	if err != nil {
		return nil, fmt.Errorf("jobs: new insert-only client: %w", err)
	}
	return client, nil
}

// NewWorkerClient returns the client of cmd/worker. workers holds the registered job workers;
// periodic holds the periodic jobs of the modules (nil for none). The default queue runs 10 jobs at once.
func NewWorkerClient(pool *pgxpool.Pool, workers *river.Workers, periodic []*river.PeriodicJob) (*river.Client[pgx.Tx], error) {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Logger:       slog.Default(),
		Queues:       map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 10}},
		Workers:      workers,
		PeriodicJobs: periodic,
	})
	if err != nil {
		return nil, fmt.Errorf("jobs: new worker client: %w", err)
	}
	return client, nil
}
