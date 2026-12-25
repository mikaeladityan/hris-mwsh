// Package hrsettings holds the twelve Settings parameters of the hr-core and employee-import jobs (employee and
// organization) and the Policy that reads them. It also holds the catalog entries of the calendar and
// privacy-notice modules (hrsettings_calendar.go, hrsettings_privacy.go): four parameters, two workflow
// processes, and the notification templates. It is a platform package, so the modules all use it with no
// module-to-module import (A02, A04, A08). The code holds no value (BR25): every number below is a first value
// that the catalog sync writes once, and HR changes it in Settings.
package hrsettings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/placement"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The twelve keys. Each is declared in RegisterCatalog (BR35).
var (
	// KeyEmployeeImportMaxRows is the most data rows that one employee import file may hold (employee BR24).
	KeyEmployeeImportMaxRows = settings.NewKey("employee.import.max_rows")
	// KeyEmployeeImportExpiryDays is how many days a batch with no action waits before it expires (employee BR36 r2).
	KeyEmployeeImportExpiryDays = settings.NewKey("employee.import.expiry_days")
	// KeyEmployeeImportMaxNewPositions is the most positions that one import may create (employee BR40 r2).
	KeyEmployeeImportMaxNewPositions = settings.NewKey("employee.import.max_new_positions")
	// KeyEmployeeImportCredentialTTLHours is how many hours an undownloaded credential file is kept (employee BR55).
	KeyEmployeeImportCredentialTTLHours = settings.NewKey("employee.import.credential_ttl_hours")
	// KeyEmployeeUsernameSelfChangeIntervalDays is the wait after an own username change (employee BR58).
	KeyEmployeeUsernameSelfChangeIntervalDays = settings.NewKey("employee.username.self_change_interval_days")
	// KeyEmployeePasswordChangeDeadlineDays is how many days an account may keep the default password (employee BR37).
	KeyEmployeePasswordChangeDeadlineDays = settings.NewKey("employee.password_change.deadline_days")
	// KeyEmployeeNumberFormat is {"width": 1..9}: the digits of the per-company sequence of an employee number.
	KeyEmployeeNumberFormat = settings.NewKey("employee.number.format")
	// KeyEmployeeRequiredFields is {"fields": [...]}: the optional employee fields that a create needs.
	KeyEmployeeRequiredFields = settings.NewKey("employee.required_fields")
	// KeyOrganizationAssignmentPriority is {"<type code>": n}: the priority of each assignment type.
	KeyOrganizationAssignmentPriority = settings.NewKey("organization.assignment.priority")
	// KeyContractExpiryWindowDays is W: how many days ahead the expiry job warns.
	KeyContractExpiryWindowDays = settings.NewKey("organization.contract.expiry_window_days")
	// KeyAssignmentBackdateMaxDays is N: how many days back a later assignment row may start.
	KeyAssignmentBackdateMaxDays = settings.NewKey("organization.assignment.backdate_max_days")
	// KeyContractFixedTermMaxYears is L: the legal total of fixed-term contracts, in years.
	KeyContractFixedTermMaxYears = settings.NewKey("organization.contract.fixed_term_max_years")
	// KeyMasterDataImportMaxRows is the most data rows in one Data Master import file (settings BR43).
	KeyMasterDataImportMaxRows = settings.NewKey("master_data.import.max_rows")
)

// RegisterCatalog adds the twelve parameters to the registry (plan N8). Each has the global scope level only and no
// approval flow. The seeds are the decisions of the start bundle of 2026-12-22.
func RegisterCatalog(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeyEmployeeImportMaxRows,
			OwnerModule: "employee",
			Name:        "Batas baris impor karyawan",
			Description: "Jumlah baris data paling banyak dalam satu berkas impor karyawan.",
			ValueType:   settings.ValueInteger,
			Unit:        "rows",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":2000}`),
			Limits:      json.RawMessage(`{"min":1,"max":2000}`),
			FirstValue:  json.RawMessage(`1000`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeImportExpiryDays,
			OwnerModule: "employee",
			Name:        "Masa berlaku batch impor karyawan",
			Description: "Jumlah hari batch impor tanpa tindakan menunggu sebelum kedaluwarsa. Baris sementara dihapus saat batch mencapai status akhir.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":30}`),
			Limits:      json.RawMessage(`{"min":1,"max":30}`),
			FirstValue:  json.RawMessage(`7`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeImportMaxNewPositions,
			OwnerModule: "employee",
			Name:        "Batas jabatan baru per impor karyawan",
			Description: "Jumlah jabatan baru paling banyak yang boleh dibuat oleh satu impor karyawan. Angka 0 mematikan pembuatan jabatan oleh impor.",
			ValueType:   settings.ValueInteger,
			Unit:        "positions",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":200}`),
			Limits:      json.RawMessage(`{"min":0,"max":200}`),
			FirstValue:  json.RawMessage(`20`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeImportCredentialTTLHours,
			OwnerModule: "employee",
			Name:        "Masa simpan berkas kredensial impor",
			Description: "Jumlah jam berkas kredensial yang belum diunduh disimpan sebelum dihapus. Akun tetap ada.",
			ValueType:   settings.ValueInteger,
			Unit:        "hours",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":72}`),
			Limits:      json.RawMessage(`{"min":1,"max":72}`),
			FirstValue:  json.RawMessage(`24`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeUsernameSelfChangeIntervalDays,
			OwnerModule: "employee",
			Name:        "Jeda ganti username sendiri",
			Description: "Jumlah hari yang harus ditunggu setelah karyawan mengganti username sendiri. Angka 0 mematikan batas. Perubahan oleh HR tidak memakai batas ini.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":365}`),
			Limits:      json.RawMessage(`{"min":0,"max":365}`),
			FirstValue:  json.RawMessage(`90`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeePasswordChangeDeadlineDays,
			OwnerModule: "employee",
			Name:        "Batas hari ganti password default",
			Description: "Jumlah hari paling lama akun boleh memakai password default sebelum akun dinonaktifkan.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":365}`),
			Limits:      json.RawMessage(`{"min":1,"max":365}`),
			FirstValue:  json.RawMessage(`30`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeNumberFormat,
			OwnerModule: "employee",
			Name:        "Format nomor karyawan",
			Description: "Jumlah digit urutan nomor karyawan per perusahaan. Nomor memuat kode perusahaan, tanggal bergabung, dan urutan.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["width"],"additionalProperties":false,` +
				`"properties":{"width":{"type":"integer","minimum":1,"maximum":9}}}`),
			FirstValue:  json.RawMessage(`{"width":4}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyEmployeeRequiredFields,
			OwnerModule: "employee",
			Name:        "Data karyawan yang wajib diisi",
			Description: "Daftar data tambahan yang wajib diisi saat membuat karyawan dan saat karyawan menjadi aktif.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["fields"],"additionalProperties":false,` +
				`"properties":{"fields":{"type":"array","uniqueItems":true,` +
				`"items":{"enum":["birth_date","gender","phone","personal_email"]}}}}`),
			FirstValue:  json.RawMessage(`{"fields":["birth_date","phone"]}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyOrganizationAssignmentPriority,
			OwnerModule: "organization",
			Name:        "Prioritas tipe penugasan",
			Description: "Satu angka prioritas untuk setiap kode tipe penugasan. Angka lebih besar berarti prioritas lebih tinggi. Tipe tanpa angka tidak dapat dipakai.",
			ValueType:   settings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","propertyNames":{"pattern":"^[A-Z0-9_-]{1,20}$"},` +
				`"additionalProperties":{"type":"integer","minimum":1,"maximum":1000}}`),
			FirstValue:  json.RawMessage(`{"PRIMARY":1,"TEMPORARY":2,"BUSINESS_TRAVEL":3}`),
			ScopeLevels: global,
		},
		{
			Key:         KeyContractExpiryWindowDays,
			OwnerModule: "organization",
			Name:        "Jendela peringatan kontrak berakhir",
			Description: "Pekerjaan harian memberi peringatan untuk kontrak yang berakhir dalam jumlah hari ini.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":365}`),
			Limits:      json.RawMessage(`{"min":1,"max":365}`),
			FirstValue:  json.RawMessage(`30`),
			ScopeLevels: global,
		},
		{
			Key:         KeyAssignmentBackdateMaxDays,
			OwnerModule: "organization",
			Name:        "Batas mundur tanggal mulai penugasan",
			Description: "Jumlah hari paling jauh ke belakang untuk tanggal mulai baris penugasan berikutnya. Baris pertama karyawan bebas dari batas ini.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":0,"maximum":3650}`),
			Limits:      json.RawMessage(`{"min":0,"max":3650}`),
			FirstValue:  json.RawMessage(`90`),
			ScopeLevels: global,
		},
		{
			Key:         KeyContractFixedTermMaxYears,
			OwnerModule: "organization",
			Name:        "Batas total kontrak berbatas waktu",
			Description: "Total waktu paling lama untuk semua kontrak berbatas waktu seorang karyawan, dalam tahun.",
			ValueType:   settings.ValueInteger,
			Unit:        "years",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":50}`),
			Limits:      json.RawMessage(`{"min":1,"max":50}`),
			FirstValue:  json.RawMessage(`5`),
			ScopeLevels: global,
		},
		{
			Key:         KeyMasterDataImportMaxRows,
			OwnerModule: "settings",
			Name:        "Batas baris impor Data Master",
			Description: "Jumlah baris data paling banyak dalam satu file impor CSV Data Master. File yang melebihi batas ini ditolak sebelum ada pratinjau.",
			ValueType:   settings.ValueInteger,
			Unit:        "rows",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":1,"maximum":5000}`),
			Limits:      json.RawMessage(`{"min":1,"max":5000}`),
			FirstValue:  json.RawMessage(`1000`),
			ScopeLevels: global,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	if err := registerCalendar(reg); err != nil {
		return err
	}
	if err := registerPrivacy(reg); err != nil {
		return err
	}
	if err := registerNameTidy(reg); err != nil {
		return err
	}
	return registerAttendance(reg)
}

// Policy reads the values of the parameters above through the Settings reader. It implements placement.Policy for
// the assignment write code, and FixedTermMaxYears for the contract add of the organization module. A read is
// global: these values have no narrower scope. When a value is missing the limits answer an error and the priority
// answers "not set"; the code holds no default (BR25).
type Policy struct{ reader *settings.Reader }

// NewPolicy returns a Policy on the shared Settings reader.
func NewPolicy(reader *settings.Reader) *Policy { return &Policy{reader: reader} }

var _ placement.Policy = (*Policy)(nil)

// Priority returns the priority of the assignment type code on the business date (BR2). ok is false when the
// parameter has no value or lists no number for the code.
func (p *Policy) Priority(ctx context.Context, d placement.DBTX, typeCode string, businessDate time.Time) (int32, bool, error) {
	got, err := p.reader.Resolve(ctx, d, KeyOrganizationAssignmentPriority, settings.Subject{}, businessDate)
	if errors.Is(err, settings.ErrNoValue) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var byType map[string]int32
	if err := json.Unmarshal(got.Value, &byType); err != nil {
		return 0, false, fmt.Errorf("hrsettings: read %s: %w", KeyOrganizationAssignmentPriority, err)
	}
	priority, ok := byType[typeCode]
	return priority, ok, nil
}

// BackdateMaxDays returns N of organization BR9.
func (p *Policy) BackdateMaxDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyAssignmentBackdateMaxDays, businessDate)
}

// FixedTermMaxYears returns L of organization BR19.
func (p *Policy) FixedTermMaxYears(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyContractFixedTermMaxYears, businessDate)
}

// ExpiryWindowDays returns W of organization BR22.
func (p *Policy) ExpiryWindowDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyContractExpiryWindowDays, businessDate)
}

// ImportMaxRows returns the row limit of one import file (employee BR24). A missing value is an error: the code
// holds no default (BR19).
func (p *Policy) ImportMaxRows(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeeImportMaxRows, businessDate)
}

// ImportExpiryDays returns the days that a batch with no action waits before it expires (employee BR36 r2).
func (p *Policy) ImportExpiryDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeeImportExpiryDays, businessDate)
}

// ImportMaxNewPositions returns the most positions that one import may create (employee BR40 r2).
func (p *Policy) ImportMaxNewPositions(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeeImportMaxNewPositions, businessDate)
}

// ImportCredentialTTLHours returns the hours that an undownloaded credential file is kept (employee BR55).
func (p *Policy) ImportCredentialTTLHours(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeeImportCredentialTTLHours, businessDate)
}

// UsernameSelfChangeIntervalDays returns the days to wait after an own username change; 0 turns the limit off
// (employee BR58).
func (p *Policy) UsernameSelfChangeIntervalDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeeUsernameSelfChangeIntervalDays, businessDate)
}

// PasswordDeadlineDays returns the days that an account may keep the default password (employee BR37).
func (p *Policy) PasswordDeadlineDays(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	return p.integer(ctx, d, KeyEmployeePasswordChangeDeadlineDays, businessDate)
}

// NumberWidth returns the digits of the per-company sequence of an employee number (employee BR3). A missing
// value is an error: the code holds no default (BR19).
func (p *Policy) NumberWidth(ctx context.Context, d placement.DBTX, businessDate time.Time) (int, error) {
	got, err := p.reader.Resolve(ctx, d, KeyEmployeeNumberFormat, settings.Subject{}, businessDate)
	if err != nil {
		return 0, err
	}
	var format struct {
		Width int `json:"width"`
	}
	if err := json.Unmarshal(got.Value, &format); err != nil {
		return 0, fmt.Errorf("hrsettings: read %s: %w", KeyEmployeeNumberFormat, err)
	}
	return format.Width, nil
}

// RequiredFields returns the optional employee fields that a create needs (employee BR9). A missing value
// means that the list adds no field.
func (p *Policy) RequiredFields(ctx context.Context, d placement.DBTX, businessDate time.Time) ([]string, error) {
	got, err := p.reader.Resolve(ctx, d, KeyEmployeeRequiredFields, settings.Subject{}, businessDate)
	if errors.Is(err, settings.ErrNoValue) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var list struct {
		Fields []string `json:"fields"`
	}
	if err := json.Unmarshal(got.Value, &list); err != nil {
		return nil, fmt.Errorf("hrsettings: read %s: %w", KeyEmployeeRequiredFields, err)
	}
	return list.Fields, nil
}

func (p *Policy) integer(ctx context.Context, d placement.DBTX, key settings.Key, businessDate time.Time) (int, error) {
	got, err := p.reader.Resolve(ctx, d, key, settings.Subject{}, businessDate)
	if err != nil {
		return 0, err
	}
	var n int
	if err := json.Unmarshal(got.Value, &n); err != nil {
		return 0, fmt.Errorf("hrsettings: read %s: %w", key, err)
	}
	return n, nil
}
