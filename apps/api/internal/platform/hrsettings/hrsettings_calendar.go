package hrsettings

import (
	"encoding/json"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The calendar keys. Each is declared in registerCalendar (settings README → Delta: calendar and privacy-notice).
var (
	// KeyCalendarSyncEnabled is the kill switch of the holiday source sync (calendar BR29). False makes the
	// periodic job end SKIPPED and the manual action answer 409 SYNC_DISABLED.
	KeyCalendarSyncEnabled = settings.NewKey("calendar.sync.enabled")
	// KeyCalendarSyncYearsAhead is how many years after the current year a sync run fetches (calendar BR29).
	KeyCalendarSyncYearsAhead = settings.NewKey("calendar.sync.years_ahead")
	// KeyCalendarSourceDayTypes maps each source day kind to the code of a day type (calendar BR23). The code holds no
	// day type code (BR21); an empty or partial map makes a sync end FAILED with DAY_TYPE_MISSING.
	KeyCalendarSourceDayTypes = settings.NewKey("calendar.source_day_types")
	// KeyCalendarImportMaxRows is the row cap of one entry CSV import (calendar BR45). A file above it is refused.
	KeyCalendarImportMaxRows = settings.NewKey("calendar.import.max_rows")
	// KeyCalendarImportMaxItems is the cap of rows for one calendar in one import (calendar BR45). Rows above it
	// are ITEM_LIMIT errors.
	KeyCalendarImportMaxItems = settings.NewKey("calendar.import.max_items")
	// KeyCalendarImportMaxFileKiB is the size cap of one entry CSV import file, in KiB (calendar BR45).
	KeyCalendarImportMaxFileKiB = settings.NewKey("calendar.import.max_file_kib")
)

// Process and template keys of the calendar module.
const (
	// ProcessCalendarChangeApproval is the workflow that every calendar change request follows (calendar BR6).
	ProcessCalendarChangeApproval = "calendar.change_approval"

	// TemplateCalendarChangeSubmitted tells the holders of a step that a request waits (calendar BR17).
	TemplateCalendarChangeSubmitted = "calendar.change_submitted"
	// TemplateCalendarChangeDecided tells the maker, or for a SYNC request the holders of its first step, how a
	// request ended: approved, rejected, cancelled, expired, or superseded (calendar BR17, BR36).
	TemplateCalendarChangeDecided = "calendar.change_decided"
	// TemplateCalendarStepEscalated tells the escalation target that a step passed its time limit (calendar BR18).
	TemplateCalendarStepEscalated = "calendar.step_escalated"
)

// calendarStepTimeLimitHours is the time limit of the seeded step: three days. An administrator changes it
// through a pending change.
const calendarStepTimeLimitHours = 72

// registerCalendar adds the three parameters, the workflow process, and the notification templates of the
// calendar module. The first step is decided by the holders of `calendar:approve`; the holders of
// `company:access:all` take over after the time limit. Without this seed no request could be approved.
func registerCalendar(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeyCalendarSyncEnabled,
			OwnerModule: "calendar",
			Name:        "Sinkronisasi hari libur aktif",
			Description: "Saklar sinkronisasi hari libur dari sumber luar. Saat nonaktif, pekerjaan mingguan dilewati dan tombol Sinkronkan ditolak.",
			ValueType:   settings.ValueBoolean,
			ValueSchema: json.RawMessage(`{"type":"boolean"}`),
			FirstValue:  json.RawMessage(`true`),
			ScopeLevels: global,
		},
		{
			Key:         KeyCalendarSyncYearsAhead,
			OwnerModule: "calendar",
			Name:        "Tahun ke depan untuk sinkronisasi",
			Description: "Jumlah tahun setelah tahun berjalan yang diambil oleh satu sinkronisasi hari libur.",
			ValueType:   settings.ValueInteger,
			Unit:        "years",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":2}`),
			Limits:      json.RawMessage(`{"min":0,"max":2}`),
			FirstValue:  json.RawMessage(`1`),
			ScopeLevels: global,
		},
		{
			Key:         KeyCalendarSourceDayTypes,
			OwnerModule: "calendar",
			Name:        "Tipe hari untuk jenis hari sumber",
			Description: "Memetakan jenis hari sumber (hari libur nasional dan cuti bersama) ke kode tipe hari. Setiap kode adalah butir aktif daftar tipe hari. Tanpa pemetaan, sinkronisasi gagal dengan DAY_TYPE_MISSING.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","additionalProperties":false,` +
				`"properties":{"NATIONAL_HOLIDAY":{"type":"string","minLength":1,"maxLength":50},"COLLECTIVE_LEAVE":{"type":"string","minLength":1,"maxLength":50}}}`),
			// The first two seed items of 00017 (calendar BR23).
			FirstValue:  json.RawMessage(`{"NATIONAL_HOLIDAY":"HOLIDAY_NATIONAL","COLLECTIVE_LEAVE":"COLLECTIVE_LEAVE"}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyCalendarImportMaxRows,
			OwnerModule: "calendar",
			Name:        "Batas baris impor hari (CSV)",
			Description: "Jumlah baris data terbanyak dalam satu berkas impor hari kalender. Berkas yang lebih besar ditolak.",
			ValueType:   settings.ValueInteger,
			Unit:        "rows",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":2000}`),
			Limits:      json.RawMessage(`{"min":1,"max":2000}`),
			FirstValue:  json.RawMessage(`500`),
			ScopeLevels: global,
		},
		{
			Key:         KeyCalendarImportMaxItems,
			OwnerModule: "calendar",
			Name:        "Batas hari per kalender dalam satu impor",
			Description: "Jumlah baris terbanyak untuk satu kalender dalam satu impor. Baris di atas batas ini menjadi galat ITEM_LIMIT.",
			ValueType:   settings.ValueInteger,
			Unit:        "items",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":100}`),
			Limits:      json.RawMessage(`{"min":1,"max":100}`),
			FirstValue:  json.RawMessage(`100`),
			ScopeLevels: global,
		},
		{
			Key:         KeyCalendarImportMaxFileKiB,
			OwnerModule: "calendar",
			Name:        "Batas ukuran berkas impor hari (CSV)",
			Description: "Ukuran terbesar berkas impor hari kalender, dalam KiB. Berkas yang lebih besar ditolak.",
			ValueType:   settings.ValueInteger,
			Unit:        "KiB",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":16,"maximum":2048}`),
			Limits:      json.RawMessage(`{"min":16,"max":2048}`),
			FirstValue:  json.RawMessage(`256`),
			ScopeLevels: global,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}

	if err := reg.AddProcess(settings.Process{
		Key:                 ProcessCalendarChangeApproval,
		Name:                "Persetujuan perubahan kalender",
		ApproverPermissions: []string{rbac.CalendarApprove},
		FirstSteps: []settings.FirstStep{{
			ApproverPermission:   rbac.CalendarApprove,
			EscalationPermission: rbac.CompanyAccessAll,
			TimeLimitHours:       calendarStepTimeLimitHours,
		}},
	}); err != nil {
		return err
	}

	templates := []settings.Template{
		{
			Key:                 TemplateCalendarChangeSubmitted,
			Name:                "Perubahan kalender menunggu persetujuan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject", "step_order"},
			FirstTitle:          "Persetujuan kalender menunggu: {subject}",
			FirstBody:           "{maker_name} mengajukan perubahan kalender {subject}. Langkah {step_order} menunggu keputusan Anda.",
		},
		{
			Key:                 TemplateCalendarChangeDecided,
			Name:                "Perubahan kalender sudah diputuskan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"checker_name", "subject", "decision"},
			FirstTitle:          "Perubahan kalender {decision}: {subject}",
			FirstBody:           "{checker_name} memutuskan perubahan kalender {subject}. Hasil: {decision}.",
		},
		{
			Key:                 TemplateCalendarStepEscalated,
			Name:                "Langkah persetujuan kalender melewati batas waktu",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"maker_name", "subject", "step_order"},
			FirstTitle:          "Persetujuan kalender terlambat: {subject}",
			FirstBody:           "Langkah {step_order} perubahan kalender {subject} dari {maker_name} melewati batas waktu. Anda dapat memutuskannya.",
		},
	}
	for _, tpl := range templates {
		if err := reg.AddTemplate(tpl); err != nil {
			return err
		}
	}
	return nil
}
