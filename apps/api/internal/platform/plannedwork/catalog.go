// Package plannedwork holds the planned-work reader of the schedule module and the Settings parameters
// that the schedule rules read. It is a platform package, so `me` and, later, `attendance` call it in
// process with no module-to-module import (A02, A08). The code holds no business value (BR20): every
// number below is a first value that the catalog sync writes once, and HR changes it in Settings.
package plannedwork

import (
	"encoding/json"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The fifteen keys (the two import keys of T44 included; the attendance window key is gone, S1). Each is declared in RegisterCatalog (BR35).
var (
	// KeyRosterPeriodDays is the length of a roster period in days (BR11).
	KeyRosterPeriodDays = settings.NewKey("schedule.roster.period_days")
	// KeyRosterStartWeekday is the weekday on which a roster period starts; Monday is 1 (BR11).
	KeyRosterStartWeekday = settings.NewKey("schedule.roster.start_weekday")
	// KeyFlexibleLimits is {"enabled", "max_start_shift_minutes", "max_end_shift_minutes"}: the flexible start and end limits.
	KeyFlexibleLimits = settings.NewKey("schedule.flexible.limits")
	// KeyBreakMinContinuousMinutes is the continuous work after which a break counts (BR10).
	KeyBreakMinContinuousMinutes = settings.NewKey("schedule.break.min_continuous_minutes")
	// KeyRosterCorrectionMaxDays is N of BR18: how many days back a correction may reach.
	KeyRosterCorrectionMaxDays = settings.NewKey("schedule.roster.correction_max_days")
	// KeyConflictRules is {"<RULE>": {"enabled": bool}} for the five WARN rules of BR14. It holds no severity.
	KeyConflictRules = settings.NewKey("schedule.conflict.rules")
	// KeyRestMinHoursBetweenShifts is the minimum rest between two shifts (rule MIN_REST).
	KeyRestMinHoursBetweenShifts = settings.NewKey("schedule.rest.min_hours_between_shifts")
	// KeyRestWeeklyWindowDays is the week length of the rule WEEKLY_OFF_COUNT.
	KeyRestWeeklyWindowDays = settings.NewKey("schedule.rest.weekly_window_days")
	// KeyRestWeeklyDaysOff is the number of explicit days off that one week holds (rule WEEKLY_OFF_COUNT).
	KeyRestWeeklyDaysOff = settings.NewKey("schedule.rest.weekly_days_off")
	// KeyRosterBulkMaxPeriods is the limit of roster periods in one bulk fill (BR36).
	KeyRosterBulkMaxPeriods = settings.NewKey("schedule.roster.bulk_max_periods")
	// KeyPatternDefaultBreak is {"minutes", "paid"}: the break that the quick form shows for a new group (BR59).
	KeyPatternDefaultBreak = settings.NewKey("schedule.pattern.default_break")
	// KeyWorkModeByArrangement maps the code of a Mode Kerja item to ALWAYS_WFO, ALWAYS_WFA, or SCHEDULED (BR48).
	KeyWorkModeByArrangement = settings.NewKey("schedule.work_mode.by_arrangement")
	// KeyCycleMaxWeeks is the largest number of weeks that one Siklus may hold (BR52, BR59).
	KeyCycleMaxWeeks = settings.NewKey("schedule.cycle.max_weeks")
	// KeyImportMaxRows is the row cap of one assignment CSV import (BR45).
	KeyImportMaxRows = settings.NewKey("schedule.import.max_rows")
	// KeyImportMaxFileBytes is the file size cap of one assignment CSV import (BR45).
	KeyImportMaxFileBytes = settings.NewKey("schedule.import.max_file_bytes")
)

const ownerModule = "schedule"

// intSchema returns the value schema of an integer between lo and hi.
func intSchema(lo, hi string) json.RawMessage {
	return json.RawMessage(`{"type":"integer","minimum":` + lo + `,"maximum":` + hi + `}`)
}

// limits returns the bounds that the Settings screens show.
func limits(lo, hi string) json.RawMessage {
	return json.RawMessage(`{"min":` + lo + `,"max":` + hi + `}`)
}

// ruleSwitchSchema is the schema of one rule entry of KeyConflictRules: a switch and nothing else.
const ruleSwitchSchema = `{"type":"object","required":["enabled"],"additionalProperties":false,` +
	`"properties":{"enabled":{"type":"boolean"}}}`

// RegisterCatalog adds the fifteen schedule parameters to the registry (plan N5, N24). None is sensitive and
// none has an approval flow. The scope levels and first values follow the Settings delta "schedule
// parameters". A seed marked [Guessing] in the module README (A3, A8) needs review before a deployment.
func RegisterCatalog(reg *settings.Registry) error {
	narrow := []settings.ScopeLevel{settings.LevelGlobal, settings.LevelCompany, settings.LevelLocation}
	wide := []settings.ScopeLevel{settings.LevelGlobal, settings.LevelCompany}
	params := []settings.Parameter{
		{
			Key:         KeyRosterPeriodDays,
			OwnerModule: ownerModule,
			Name:        "Panjang periode roster",
			Description: "Jumlah hari dalam satu periode roster. Roster lama tetap memakai panjang periode saat roster dibuat.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: intSchema("1", "31"),
			Limits:      limits("1", "31"),
			FirstValue:  json.RawMessage(`7`),
			ScopeLevels: narrow,
		},
		{
			Key:         KeyRosterStartWeekday,
			OwnerModule: ownerModule,
			Name:        "Hari mulai periode roster",
			Description: "Hari dalam minggu saat periode roster dimulai. Senin adalah 1 dan Minggu adalah 7.",
			ValueType:   settings.ValueInteger,
			ValueSchema: intSchema("1", "7"),
			Limits:      limits("1", "7"),
			FirstValue:  json.RawMessage(`1`),
			ScopeLevels: narrow,
		},
		{
			Key:         KeyFlexibleLimits,
			OwnerModule: ownerModule,
			Name:        "Batas jam fleksibel",
			Description: "Saklar dan batas pergeseran jam mulai dan jam selesai untuk pola kerja fleksibel, dalam menit.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["enabled","max_start_shift_minutes","max_end_shift_minutes"],` +
				`"additionalProperties":false,"properties":{"enabled":{"type":"boolean"},` +
				`"max_start_shift_minutes":{"type":"integer","minimum":0,"maximum":720},` +
				`"max_end_shift_minutes":{"type":"integer","minimum":0,"maximum":720}}}`),
			FirstValue:  json.RawMessage(`{"enabled":false,"max_start_shift_minutes":0,"max_end_shift_minutes":0}`),
			ScopeLevels: narrow,
		},
		{
			Key:         KeyBreakMinContinuousMinutes,
			OwnerModule: ownerModule,
			Name:        "Kerja berkelanjutan sebelum istirahat dihitung",
			Description: "Istirahat dihitung hanya saat jendela kerja lebih panjang dari jumlah menit ini.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: intSchema("0", "1440"),
			Limits:      limits("0", "1440"),
			FirstValue:  json.RawMessage(`240`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyRosterCorrectionMaxDays,
			OwnerModule: ownerModule,
			Name:        "Batas mundur koreksi roster",
			Description: "Jumlah hari paling jauh ke belakang untuk koreksi satu entri roster yang sudah terkunci.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: intSchema("0", "90"),
			Limits:      limits("0", "90"),
			FirstValue:  json.RawMessage(`7`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyConflictRules,
			OwnerModule: ownerModule,
			Name:        "Aturan konflik roster",
			Description: "Saklar untuk delapan aturan peringatan: EMPTY_SHIFT, WEEKLY_OFF_COUNT, MIN_REST, TIME_ZONE, PLACEMENT_MISMATCH, MODE_ON_DAY_OFF, MODE_ARRANGEMENT_MISMATCH, dan EMPTY_WORK_MODE. Aturan penolak tidak punya saklar.",
			ValueType:   settings.ValueObject,
			// The three work-mode rules (BR51) are not required: a version stored before the UX delta has
			// only the first five entries, and the catalog sync refuses a schema that rejects it (BR3).
			ValueSchema: json.RawMessage(`{"type":"object","additionalProperties":false,` +
				`"required":["EMPTY_SHIFT","WEEKLY_OFF_COUNT","MIN_REST","TIME_ZONE","PLACEMENT_MISMATCH"],"properties":{` +
				`"EMPTY_SHIFT":` + ruleSwitchSchema + `,"WEEKLY_OFF_COUNT":` + ruleSwitchSchema + `,"MIN_REST":` + ruleSwitchSchema + `,` +
				`"TIME_ZONE":` + ruleSwitchSchema + `,"PLACEMENT_MISMATCH":` + ruleSwitchSchema + `,` +
				`"MODE_ON_DAY_OFF":` + ruleSwitchSchema + `,"MODE_ARRANGEMENT_MISMATCH":` + ruleSwitchSchema + `,` +
				`"EMPTY_WORK_MODE":` + ruleSwitchSchema + `}}`),
			FirstValue: json.RawMessage(`{"EMPTY_SHIFT":{"enabled":true},"WEEKLY_OFF_COUNT":{"enabled":true},` +
				`"MIN_REST":{"enabled":true},"TIME_ZONE":{"enabled":true},"PLACEMENT_MISMATCH":{"enabled":true},` +
				`"MODE_ON_DAY_OFF":{"enabled":true},"MODE_ARRANGEMENT_MISMATCH":{"enabled":true},"EMPTY_WORK_MODE":{"enabled":true}}`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyRestMinHoursBetweenShifts,
			OwnerModule: ownerModule,
			Name:        "Istirahat minimum antar shift",
			Description: "Jumlah jam istirahat paling sedikit antara akhir satu shift dan awal shift berikutnya.",
			ValueType:   settings.ValueInteger,
			Unit:        "hours",
			ValueSchema: intSchema("0", "48"),
			Limits:      limits("0", "48"),
			FirstValue:  json.RawMessage(`11`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyRestWeeklyWindowDays,
			OwnerModule: ownerModule,
			Name:        "Panjang minggu pemeriksaan hari libur",
			Description: "Jumlah hari dalam satu minggu pemeriksaan hari libur, dihitung dari awal periode roster.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: intSchema("1", "31"),
			Limits:      limits("1", "31"),
			FirstValue:  json.RawMessage(`7`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyRestWeeklyDaysOff,
			OwnerModule: ownerModule,
			Name:        "Jumlah hari libur per minggu",
			Description: "Jumlah hari libur eksplisit dalam satu minggu. Aturan memberi peringatan saat jumlah karyawan berbeda dari nilai ini.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: intSchema("0", "7"),
			Limits:      limits("0", "7"),
			FirstValue:  json.RawMessage(`1`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyRosterBulkMaxPeriods,
			OwnerModule: ownerModule,
			Name:        "Batas periode isi massal",
			Description: "Jumlah periode roster paling banyak dalam satu permintaan isi massal, termasuk periode yang tampil.",
			ValueType:   settings.ValueInteger,
			Unit:        "periods",
			ValueSchema: intSchema("1", "52"),
			Limits:      limits("1", "52"),
			FirstValue:  json.RawMessage(`13`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyPatternDefaultBreak,
			OwnerModule: ownerModule,
			Name:        "Istirahat bawaan pola kerja",
			Description: "Istirahat yang tampil untuk satu kelompok baru di form Atur Jam Kerja: jumlah menit dan apakah dibayar.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["minutes","paid"],"additionalProperties":false,` +
				`"properties":{"minutes":{"type":"integer","minimum":0,"maximum":480},"paid":{"type":"boolean"}}}`),
			FirstValue:  json.RawMessage(`{"minutes":60,"paid":false}`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyWorkModeByArrangement,
			OwnerModule: ownerModule,
			Name:        "Pemetaan Mode Kerja ke tempat kerja",
			Description: "Kode item Mode Kerja dipetakan ke ALWAYS_WFO, ALWAYS_WFA, atau SCHEDULED. Kode yang tidak dikenal diabaikan.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","additionalProperties":` +
				`{"type":"string","enum":["ALWAYS_WFO","ALWAYS_WFA","SCHEDULED"]}}`),
			FirstValue:  json.RawMessage(`{}`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyCycleMaxWeeks,
			OwnerModule: ownerModule,
			Name:        "Batas minggu Siklus",
			Description: "Jumlah minggu paling banyak dalam satu Siklus.",
			ValueType:   settings.ValueInteger,
			Unit:        "weeks",
			ValueSchema: intSchema("1", "52"),
			Limits:      limits("1", "52"),
			FirstValue:  json.RawMessage(`8`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyImportMaxRows,
			OwnerModule: ownerModule,
			Name:        "Batas baris impor penetapan",
			Description: "Jumlah baris data paling banyak dalam satu file CSV impor penetapan pola kerja.",
			ValueType:   settings.ValueInteger,
			Unit:        "rows",
			ValueSchema: intSchema("1", "5000"),
			Limits:      limits("1", "5000"),
			FirstValue:  json.RawMessage(`2000`),
			ScopeLevels: wide,
		},
		{
			Key:         KeyImportMaxFileBytes,
			OwnerModule: ownerModule,
			Name:        "Batas ukuran file impor penetapan",
			Description: "Ukuran file CSV paling besar untuk impor penetapan pola kerja, dalam byte.",
			ValueType:   settings.ValueInteger,
			Unit:        "bytes",
			ValueSchema: intSchema("1024", "5242880"),
			Limits:      limits("1024", "5242880"),
			FirstValue:  json.RawMessage(`1048576`),
			ScopeLevels: wide,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
