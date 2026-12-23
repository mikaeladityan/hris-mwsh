package hrsettings

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The ten attendance keys of BR30, category "Absensi". An eleventh key needs the word of the user; the archtest
// (internal/archtest/attendance_test.go) fails on one. Each is declared in registerAttendance.
var (
	// KeyAttendanceNotClockedInAfterMinutes is how many minutes after the planned start a missing Clock In becomes the anomaly
	// NOT_CLOCKED_IN (AC23). ARC decision: the grace is a business value, so it lives here and not in code.
	KeyAttendanceNotClockedInAfterMinutes = settings.NewKey("attendance.anomaly.not_clocked_in_after_minutes")
	// KeyAttendanceClockInWindowBeforeMinutes is how many minutes before the planned start a Clock In opens (BR3).
	KeyAttendanceClockInWindowBeforeMinutes = settings.NewKey("attendance.clock_in.window_before_minutes")
	// KeyAttendanceLateToleranceMinutes is the grace after the planned start before a Clock In counts as late (BR19).
	KeyAttendanceLateToleranceMinutes = settings.NewKey("attendance.late.tolerance_minutes")
	// KeyAttendanceEarlyLeaveToleranceMinutes is the grace before the planned end before a Clock Out counts as early.
	KeyAttendanceEarlyLeaveToleranceMinutes = settings.NewKey("attendance.early_leave.tolerance_minutes")
	// KeyAttendanceBreakFallbackAllowanceMinutes is the break allowance when the planned work names none (BR14).
	KeyAttendanceBreakFallbackAllowanceMinutes = settings.NewKey("attendance.break.fallback_allowance_minutes")
	// KeyAttendanceClockOutCutoffHoursAfterEnd is how many hours after the planned end a Clock Out stays open (BR15).
	KeyAttendanceClockOutCutoffHoursAfterEnd = settings.NewKey("attendance.clock_out.cutoff_hours_after_end")
	// KeyAttendanceRequestDeadlineDays is how many days after the work date a request may still apply (BR23).
	KeyAttendanceRequestDeadlineDays = settings.NewKey("attendance.request.deadline_days")
	// KeyAttendanceEvidenceRetentionMonths is how long the selfie and the point stay after the work date (BR25).
	KeyAttendanceEvidenceRetentionMonths = settings.NewKey("attendance.evidence.retention_months")
	// KeyAttendanceGPSMaxAccuracyMeters is the worst GPS accuracy that a punch may report (BR6).
	KeyAttendanceGPSMaxAccuracyMeters = settings.NewKey("attendance.gps.max_accuracy_meters")
	// KeyAttendanceFlagAction is {"<flag>": "FLAG"|"REFUSE"}: what the service does for each flag (BR40, D10).
	KeyAttendanceFlagAction = settings.NewKey("attendance.flag.action")
)

// attendanceFlagNames are the seven flags of data.md → Enums (`attendance_flag`). A new flag needs the database
// list, the spec enum, and this list in one change.
var attendanceFlagNames = []string{
	"OUT_OF_ZONE", "STALE_LOCATION", "IMPLAUSIBLE_TRAVEL", "DUPLICATE_PHOTO", "NEW_DEVICE", "SHARED_DEVICE", "NON_MOBILE_AGENT",
}

// integerSchema is the JSON Schema of an integer between two bounds.
func integerSchema(minimum, maximum int) json.RawMessage {
	return json.RawMessage(`{"type":"integer","minimum":` + strconv.Itoa(minimum) + `,"maximum":` + strconv.Itoa(maximum) + `}`)
}

// integerLimits is the `limits` column of an integer parameter: the same bounds, for the Settings screen.
func integerLimits(minimum, maximum int) json.RawMessage {
	return json.RawMessage(`{"min":` + strconv.Itoa(minimum) + `,"max":` + strconv.Itoa(maximum) + `}`)
}

// flagActionSchema requires one entry per flag, and each entry is FLAG or REFUSE (BR40).
func flagActionSchema() json.RawMessage {
	quoted := make([]string, len(attendanceFlagNames))
	props := make([]string, len(attendanceFlagNames))
	for i, f := range attendanceFlagNames {
		quoted[i] = `"` + f + `"`
		props[i] = `"` + f + `":{"enum":["FLAG","REFUSE"]}`
	}
	return json.RawMessage(`{"type":"object","additionalProperties":false,"required":[` + strings.Join(quoted, ",") +
		`],"properties":{` + strings.Join(props, ",") + `}}`)
}

// flagActionFirstValue is FLAG for every flag: the first policy keeps the punch and marks it (BR40).
func flagActionFirstValue() json.RawMessage {
	parts := make([]string, len(attendanceFlagNames))
	for i, f := range attendanceFlagNames {
		parts[i] = `"` + f + `":"FLAG"`
	}
	return json.RawMessage(`{` + strings.Join(parts, ",") + `}`)
}

// registerAttendance adds the ten attendance parameters. Each has the global scope only: no business rule of the
// module needs a finer level (data.md → Data rules, the scope levels that were TBD at the contract lock).
func registerAttendance(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeyAttendanceNotClockedInAfterMinutes,
			OwnerModule: "attendance",
			Name:        "Batas tidak absen masuk",
			Description: "Berapa menit setelah jam mulai terencana karyawan yang belum Absen Masuk muncul sebagai anomali tidak absen masuk.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: integerSchema(0, 1440),
			Limits:      integerLimits(0, 1440),
			FirstValue:  json.RawMessage(`60`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceClockInWindowBeforeMinutes,
			OwnerModule: "attendance",
			Name:        "Jendela Absen Masuk sebelum jam mulai",
			Description: "Berapa menit sebelum jam mulai terencana karyawan boleh Absen Masuk. Jendela menutup pada jam selesai terencana.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: integerSchema(0, 1440),
			Limits:      integerLimits(0, 1440),
			FirstValue:  json.RawMessage(`180`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceLateToleranceMinutes,
			OwnerModule: "attendance",
			Name:        "Toleransi terlambat",
			Description: "Menit setelah jam mulai terencana yang belum dihitung terlambat.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: integerSchema(0, 240),
			Limits:      integerLimits(0, 240),
			FirstValue:  json.RawMessage(`0`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceEarlyLeaveToleranceMinutes,
			OwnerModule: "attendance",
			Name:        "Toleransi pulang cepat",
			Description: "Menit sebelum jam selesai terencana yang belum dihitung pulang cepat.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: integerSchema(0, 240),
			Limits:      integerLimits(0, 240),
			FirstValue:  json.RawMessage(`0`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceBreakFallbackAllowanceMinutes,
			OwnerModule: "attendance",
			Name:        "Jatah istirahat cadangan",
			Description: "Jatah istirahat dalam menit bila kerja terencana tidak menyebut jatah.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: integerSchema(0, 480),
			Limits:      integerLimits(0, 480),
			FirstValue:  json.RawMessage(`45`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceClockOutCutoffHoursAfterEnd,
			OwnerModule: "attendance",
			Name:        "Batas Absen Pulang setelah jam selesai",
			Description: "Berapa jam setelah jam selesai terencana Absen Pulang masih terbuka, kecuali kerja berikutnya membuka jendelanya lebih awal.",
			ValueType:   settings.ValueInteger,
			Unit:        "hours",
			ValueSchema: integerSchema(1, 48),
			Limits:      integerLimits(1, 48),
			FirstValue:  json.RawMessage(`12`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceRequestDeadlineDays,
			OwnerModule: "attendance",
			Name:        "Batas hari pengajuan koreksi absensi",
			Description: "Berapa hari setelah tanggal kerja sebuah pengajuan koreksi masih dapat diterapkan.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: integerSchema(1, 90),
			Limits:      integerLimits(1, 90),
			FirstValue:  json.RawMessage(`7`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceEvidenceRetentionMonths,
			OwnerModule: "attendance",
			Name:        "Masa simpan bukti absen",
			Description: "Berapa bulan foto selfie dan titik lokasi disimpan setelah tanggal kerja. Setelah itu pekerjaan harian menghapusnya.",
			ValueType:   settings.ValueInteger,
			Unit:        "months",
			ValueSchema: integerSchema(1, 36),
			Limits:      integerLimits(1, 36),
			FirstValue:  json.RawMessage(`6`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceGPSMaxAccuracyMeters,
			OwnerModule: "attendance",
			Name:        "Batas akurasi GPS",
			Description: "Akurasi GPS terburuk yang diterima untuk Absen Masuk dan Absen Pulang, dalam meter. Nilai di atasnya ditolak.",
			ValueType:   settings.ValueInteger,
			Unit:        "meters",
			ValueSchema: integerSchema(1, 1000),
			Limits:      integerLimits(1, 1000),
			FirstValue:  json.RawMessage(`50`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAttendanceFlagAction,
			OwnerModule: "attendance",
			Name:        "Tindakan untuk setiap tanda absen",
			Description: "Satu tindakan untuk setiap tanda: FLAG menyimpan absen dan menandainya, REFUSE menolak absen.",
			ValueType:   settings.ValueObject,
			ValueSchema: flagActionSchema(),
			FirstValue:  flagActionFirstValue(),
			ScopeLevels: global,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
