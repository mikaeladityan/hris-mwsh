package announcement

import (
	"encoding/json"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The six keys of the announcement category of Settings (data.md → Settings parameters). Each is declared in
// RegisterCatalog (BR35). The code holds no value (BR25): every first value below is written once by the catalog sync,
// and HR changes it in Settings. The schema ceilings are the hard limits in code (S22).
var (
	// KeyAckRequiredDefault is true or false: the first value of the flag "acknowledgement required" of a new draft.
	KeyAckRequiredDefault = settings.NewKey("announcement.ack_required_default")
	// KeyDefaultDisplayDays is the days a published version stays visible when HR sets no display end.
	KeyDefaultDisplayDays = settings.NewKey("announcement.default_display_days")
	// KeyReminderOffsets is {"days": [...]}: the days before the due date on which a reminder is sent.
	KeyReminderOffsets = settings.NewKey("announcement.reminder_offsets")
	// KeyMaxRecipients is the most recipients that one announcement may fix (BR8).
	KeyMaxRecipients = settings.NewKey("announcement.max_recipients")
	// KeyMaxListedEmployees is the most employees that the mode "employees" may list (BR27).
	KeyMaxListedEmployees = settings.NewKey("announcement.max_listed_employees")
	// KeyReminderHour is the hour of day in Asia/Jakarta from which the reminder job sends (BR22).
	KeyReminderHour = settings.NewKey("announcement.reminder_hour")
)

// The three notification templates (Settings BR24).
const (
	// TemplatePublishedNotice is the notice to each recipient at the publish.
	TemplatePublishedNotice = "announcement.published_notice"
	// TemplateReminderNotice is the reminder to a recipient that has not acknowledged.
	TemplateReminderNotice = "announcement.reminder_notice"
	// TemplateScheduleCancelledNotice tells the scheduler that a scheduled publish went back to DRAFT.
	TemplateScheduleCancelledNotice = "announcement.schedule_cancelled_notice"
)

const ownerModule = "announcement"

// RegisterCatalog adds the six parameters and the three templates to the registry (ADR 0036 §2). Each parameter has
// the global scope level only: a company-scope proposal is refused. None is sensitive, so the sync writes the first
// value once.
func RegisterCatalog(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeyAckRequiredDefault,
			OwnerModule: ownerModule,
			Name:        "Pengumuman wajib dikonfirmasi (nilai awal)",
			Description: "Nilai awal pilihan wajib konfirmasi baca pada pengumuman baru. HR dapat mengubah pilihan pada setiap pengumuman.",
			ValueType:   settings.ValueBoolean,
			ValueSchema: json.RawMessage(`{"type":"boolean"}`),
			FirstValue:  json.RawMessage(`true`),
			ScopeLevels: global,
		},
		{
			Key:         KeyDefaultDisplayDays,
			OwnerModule: ownerModule,
			Name:        "Lama pengumuman tampil",
			Description: "Jumlah hari pengumuman tampil sejak terbit, bila HR tidak mengisi tanggal akhir tampil.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":365}`),
			Limits:      json.RawMessage(`{"min":1,"max":365}`),
			FirstValue:  json.RawMessage(`14`),
			ScopeLevels: global,
		},
		{
			Key:         KeyReminderOffsets,
			OwnerModule: ownerModule,
			Name:        "Hari pengingat sebelum batas konfirmasi",
			Description: "Daftar jumlah hari sebelum batas konfirmasi saat karyawan yang belum konfirmasi menerima pengingat. Paling banyak 5 hari.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["days"],"additionalProperties":false,` +
				`"properties":{"days":{"type":"array","uniqueItems":true,"maxItems":5,` +
				`"items":{"type":"integer","minimum":0,"maximum":30}}}}`),
			FirstValue:  json.RawMessage(`{"days":[1]}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyMaxRecipients,
			OwnerModule: ownerModule,
			Name:        "Batas penerima satu pengumuman",
			Description: "Jumlah karyawan terbanyak yang boleh menjadi penerima satu pengumuman. Terbit ditolak bila sasaran lebih banyak.",
			ValueType:   settings.ValueInteger,
			Unit:        "employees",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":20000}`),
			Limits:      json.RawMessage(`{"min":1,"max":20000}`),
			FirstValue:  json.RawMessage(`5000`),
			ScopeLevels: global,
		},
		{
			Key:         KeyMaxListedEmployees,
			OwnerModule: ownerModule,
			Name:        "Batas karyawan yang dipilih satu per satu",
			Description: "Jumlah karyawan terbanyak yang boleh dipilih satu per satu sebagai sasaran pengumuman.",
			ValueType:   settings.ValueInteger,
			Unit:        "employees",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":1000}`),
			Limits:      json.RawMessage(`{"min":1,"max":1000}`),
			FirstValue:  json.RawMessage(`500`),
			ScopeLevels: global,
		},
		{
			Key:         KeyReminderHour,
			OwnerModule: ownerModule,
			Name:        "Jam pengingat dikirim",
			Description: "Jam (0 sampai 23, waktu Asia/Jakarta) mulai pengingat dikirim pada hari pengingat.",
			ValueType:   settings.ValueInteger,
			Unit:        "hour",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":23}`),
			Limits:      json.RawMessage(`{"min":0,"max":23}`),
			FirstValue:  json.RawMessage(`8`),
			ScopeLevels: global,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}

	templates := []settings.Template{
		{
			Key:                 TemplatePublishedNotice,
			Name:                "Pengumuman baru",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"title", "due_date"},
			FirstTitle:          "Pengumuman baru: {title}",
			FirstBody:           "Ada pengumuman baru untuk Anda: {title}. Batas konfirmasi: {due_date}. Buka halaman Pengumuman untuk membaca.",
		},
		{
			Key:                 TemplateReminderNotice,
			Name:                "Pengingat konfirmasi pengumuman",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"title", "due_date"},
			FirstTitle:          "Pengingat: {title}",
			FirstBody:           "Anda belum mengonfirmasi pengumuman {title}. Batas konfirmasi: {due_date}.",
		},
		{
			Key:                 TemplateScheduleCancelledNotice,
			Name:                "Jadwal terbit pengumuman dibatalkan",
			Kind:                settings.TemplateNotification,
			AllowedPlaceholders: []string{"title"},
			FirstTitle:          "Jadwal terbit dibatalkan: {title}",
			FirstBody:           "Pengumuman {title} tidak terbit sesuai jadwal karena sasaran tidak valid. Pengumuman kembali menjadi draf.",
		},
	}
	for _, t := range templates {
		if err := reg.AddTemplate(t); err != nil {
			return err
		}
	}
	return nil
}
