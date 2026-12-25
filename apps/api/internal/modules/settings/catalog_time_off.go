package settings

import (
	"encoding/json"
	"fmt"

	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The keys of the time off parameters (settings/delta-time-off.md §4). The owner module is the category:
// "leave" is Cuti, "permohonan" is Permohonan, and "overtime" is Lembur (the category view reads the owner).
var (
	KeyLeaveAnnualDays             = platformsettings.NewKey("leave.annual.days")
	KeyLeaveAnnualEligible         = platformsettings.NewKey("leave.annual.eligible")
	KeyLeaveAnnualPeriodMonths     = platformsettings.NewKey("leave.annual.period_months")
	KeyLeaveAnnualExpiryMonths     = platformsettings.NewKey("leave.annual.expiry_months")
	KeyLeaveAnnualCarryOverMaxDays = platformsettings.NewKey("leave.annual.carry_over_max_days")
	KeyLeaveCompExpiryDays         = platformsettings.NewKey("leave.comp.expiry_days")
	KeyLeaveAdjustImportMaxRows    = platformsettings.NewKey("leave.adjust_import.max_rows")
	KeyLeaveTypeMaxDaysPerRequest  = platformsettings.NewKey("leave.type.max_days_per_request")

	KeyPermohonanBackdateMaxWorkDays = platformsettings.NewKey("permohonan.backdate.max_work_days")
	KeyPermohonanAttachmentFromDay   = platformsettings.NewKey("permohonan.attachment.from_day")
	KeyPermohonanExpireAfterDays     = platformsettings.NewKey("permohonan.expire_after_days")

	KeyOvertimeEligible               = platformsettings.NewKey("overtime.eligible")
	KeyOvertimeMaxMinutesPerDay       = platformsettings.NewKey("overtime.max_minutes_per_day")
	KeyOvertimeMaxMinutesPerWeek      = platformsettings.NewKey("overtime.max_minutes_per_week")
	KeyOvertimeHolidayFullDayMinPct   = platformsettings.NewKey("overtime.holiday_work.full_day_min_percent")
	KeyOvertimeHolidayHalfDayMinPct   = platformsettings.NewKey("overtime.holiday_work.half_day_min_percent")
	KeyOvertimeRealizationDelayMinute = platformsettings.NewKey("overtime.realization.delay_minutes")
)

// The legal ceiling of PP 35/2021 Pasal 26 ayat 1: 4 hours a day and 18 hours a week (overtime O3).
const (
	maxOvertimeMinutesPerDay  = 240
	maxOvertimeMinutesPerWeek = 1080
)

// withBounds makes p an integer parameter between lo and hi: it sets the type, the value schema, and the limits.
// The caller writes the Key in the literal, so the archtest of BR35 reads it.
func withBounds(p platformsettings.Parameter, lo, hi int) platformsettings.Parameter {
	p.ValueType = platformsettings.ValueInteger
	p.ValueSchema = json.RawMessage(fmt.Sprintf(`{"type":"integer","minimum":%d,"maximum":%d}`, lo, hi))
	p.Limits = json.RawMessage(fmt.Sprintf(`{"min":%d,"max":%d}`, lo, hi))
	return p
}

// asFlag makes p a boolean parameter.
func asFlag(p platformsettings.Parameter) platformsettings.Parameter {
	p.ValueType = platformsettings.ValueBoolean
	p.ValueSchema = json.RawMessage(`{"type":"boolean"}`)
	return p
}

// registerTimeOffParameters adds the 17 keys of the categories Cuti, Permohonan, and Lembur.
// A sensitive key has no first value: the registry refuses one (BR14), and the post-sync seed of cmd/migrate
// writes it with the system actor. The three keys with a first value are the ones HR confirms before go-live.
func registerTimeOffParameters(reg *platformsettings.Registry) error {
	level := platformsettings.LevelGlobal
	global := []platformsettings.ScopeLevel{level}
	globalType := []platformsettings.ScopeLevel{level, platformsettings.LevelEmployeeType}
	globalLeaveType := []platformsettings.ScopeLevel{level, platformsettings.LevelLeaveType}
	overtimeLevels := []platformsettings.ScopeLevel{level, platformsettings.LevelPosition, platformsettings.LevelEmployeeType}

	params := []platformsettings.Parameter{
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveAnnualDays, OwnerModule: "leave", Name: "Jatah cuti tahunan",
			Description: "Jumlah hari cuti tahunan yang diberikan pada satu periode.",
			Unit:        "days", Sensitive: true, ScopeLevels: global,
		}, 0, 60),
		asFlag(platformsettings.Parameter{
			Key: KeyLeaveAnnualEligible, OwnerModule: "leave", Name: "Berhak cuti tahunan",
			Description: "Menentukan apakah karyawan berhak atas cuti tahunan.",
			Sensitive:   true, ScopeLevels: globalType,
		}),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveAnnualPeriodMonths, OwnerModule: "leave", Name: "Panjang periode cuti tahunan",
			Description: "Jumlah bulan dalam satu periode cuti tahunan.",
			Unit:        "months", Sensitive: true, ScopeLevels: global,
		}, 1, 12),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveAnnualExpiryMonths, OwnerModule: "leave", Name: "Masa berlaku cuti tahunan",
			Description: "Jumlah bulan sebelum jatah cuti tahunan hangus. Nol berarti tidak hangus.",
			Unit:        "months", Sensitive: true, ScopeLevels: global,
		}, 0, 36),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveAnnualCarryOverMaxDays, OwnerModule: "leave", Name: "Batas sisa cuti yang dibawa",
			Description: "Jumlah hari sisa cuti tahunan yang boleh dibawa ke periode berikutnya.",
			Unit:        "days", Sensitive: true, ScopeLevels: global,
		}, 0, 30),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveCompExpiryDays, OwnerModule: "leave", Name: "Masa berlaku cuti pengganti",
			Description: "Jumlah hari sebelum cuti pengganti kerja di hari libur hangus.",
			Unit:        "days", Sensitive: true, ScopeLevels: global,
		}, 1, 365),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveAdjustImportMaxRows, OwnerModule: "leave", Name: "Batas baris impor penyesuaian saldo",
			Description: "Jumlah baris terbanyak dalam satu berkas impor penyesuaian saldo cuti. HR mengonfirmasi nilai awal sebelum go-live.",
			Unit:        "rows", ScopeLevels: global, FirstValue: json.RawMessage(`2000`),
		}, 1, 2000),
		withBounds(platformsettings.Parameter{
			Key: KeyLeaveTypeMaxDaysPerRequest, OwnerModule: "leave", Name: "Batas hari per permohonan",
			Description: "Jumlah hari terbanyak dalam satu permohonan cuti atau izin. Nilai per jenis diisi oleh seed.",
			Unit:        "days", Sensitive: true, ScopeLevels: globalLeaveType,
		}, 1, 366),

		withBounds(platformsettings.Parameter{
			Key: KeyPermohonanBackdateMaxWorkDays, OwnerModule: "permohonan", Name: "Batas permohonan mundur",
			Description: "Jumlah hari kerja ke belakang yang masih boleh diajukan.",
			Unit:        "work_days", Sensitive: true, ScopeLevels: globalLeaveType,
		}, 0, 30),
		withBounds(platformsettings.Parameter{
			Key: KeyPermohonanAttachmentFromDay, OwnerModule: "permohonan", Name: "Lampiran wajib mulai hari ke",
			Description: "Nomor hari berurutan pada permohonan yang mulai mewajibkan lampiran, misalnya surat dokter.",
			Unit:        "day_number", Sensitive: true, ScopeLevels: globalLeaveType,
		}, 1, 30),
		withBounds(platformsettings.Parameter{
			Key: KeyPermohonanExpireAfterDays, OwnerModule: "permohonan", Name: "Batas waktu tinjau permohonan mundur",
			Description: "Jumlah hari setelah tanggal pengajuan sebelum permohonan mundur kedaluwarsa. HR mengonfirmasi nilai awal sebelum go-live.",
			Unit:        "days", ScopeLevels: global, FirstValue: json.RawMessage(`7`),
		}, 1, 90),

		asFlag(platformsettings.Parameter{
			Key: KeyOvertimeEligible, OwnerModule: "overtime", Name: "Berhak lembur",
			Description: "Menentukan apakah karyawan boleh menerima perintah lembur.",
			Sensitive:   true, ScopeLevels: overtimeLevels,
		}),
		withBounds(platformsettings.Parameter{
			Key: KeyOvertimeMaxMinutesPerDay, OwnerModule: "overtime", Name: "Batas lembur per hari",
			Description: "Jumlah menit lembur terbanyak dalam satu hari. Batas atas mengikuti PP 35/2021 Pasal 26 ayat 1.",
			Unit:        "minutes", Sensitive: true, ScopeLevels: global,
		}, 0, maxOvertimeMinutesPerDay),
		withBounds(platformsettings.Parameter{
			Key: KeyOvertimeMaxMinutesPerWeek, OwnerModule: "overtime", Name: "Batas lembur per minggu",
			Description: "Jumlah menit lembur terbanyak dalam satu minggu. Batas atas mengikuti PP 35/2021 Pasal 26 ayat 1.",
			Unit:        "minutes", Sensitive: true, ScopeLevels: global,
		}, 0, maxOvertimeMinutesPerWeek),
		withBounds(platformsettings.Parameter{
			Key: KeyOvertimeHolidayFullDayMinPct, OwnerModule: "overtime", Name: "Ambang kerja hari libur: satu hari penuh",
			Description: "Persentase minimum jam jadwal yang harus dikerjakan agar kerja di hari libur dihitung satu hari cuti pengganti.",
			Unit:        "percent", Sensitive: true, ScopeLevels: global,
		}, 1, 100),
		withBounds(platformsettings.Parameter{
			Key: KeyOvertimeHolidayHalfDayMinPct, OwnerModule: "overtime", Name: "Ambang kerja hari libur: setengah hari",
			Description: "Persentase minimum jam jadwal yang harus dikerjakan agar kerja di hari libur dihitung setengah hari cuti pengganti. Tidak boleh di atas ambang satu hari penuh.",
			Unit:        "percent", Sensitive: true, ScopeLevels: global,
		}, 1, 100),
		withBounds(platformsettings.Parameter{
			Key: KeyOvertimeRealizationDelayMinute, OwnerModule: "overtime", Name: "Jeda realisasi lembur",
			Description: "Jumlah menit setelah jam lembur selesai sebelum realisasi dihitung. HR mengonfirmasi nilai awal sebelum go-live.",
			Unit:        "minutes", ScopeLevels: global, FirstValue: json.RawMessage(`120`),
		}, 0, 1440),
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
