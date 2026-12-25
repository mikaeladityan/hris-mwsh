// Package authsettings holds the Settings parameters of the auth module (docs/modules/auth/data.md → Settings keys):
// the idle limit and the absolute limit of a session, and the three keys of account links (link.go). It is a platform package, so the auth, me, and settings modules
// can all use the keys with no module-to-module import (A02, A04, A08).
//
// Both keys are sensitive: a change goes through the maker-checker flow (BR14), so the catalog gives no first value.
// While a key has no version, the reader uses DefaultIdleDays or DefaultAbsoluteDays, as the push content mode does.
// The hard ceiling MaxAbsoluteDays is the user's maximum (Q1). A higher value needs a code change and an ADR.
package authsettings

import (
	"encoding/json"
	"strconv"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// The two keys. Each is declared in RegisterCatalog.
var (
	// KeySessionIdleDays is the days a session may stay unused before its next refresh ends it with `IDLE`.
	KeySessionIdleDays = settings.NewKey("auth.session_idle_days")
	// KeySessionAbsoluteDays is the days from sign-in after which a session ends with `ABSOLUTE`, whatever its use.
	KeySessionAbsoluteDays = settings.NewKey("auth.session_absolute_days")

	// KeyLinkActivateDays is the life of an ACTIVATE link in days (account activation AA-BR4).
	KeyLinkActivateDays = settings.NewKey("auth.link.activate_days")
	// KeyLinkResetMinutes is the life of a RESET link in minutes (AA-BR4).
	KeyLinkResetMinutes = settings.NewKey("auth.link.reset_minutes")
	// KeyLinkDefaultCountryCode is the country code that replaces a leading 0 of a phone in a wa.me link (AA-BR13).
	KeyLinkDefaultCountryCode = settings.NewKey("auth.link.default_country_code")
)

// Code defaults and limits of the three link keys (data.md → Settings keys). The two lifetimes are sensitive, so the
// catalog gives no first value and the code default applies until the first approved version. The limits are [Guessing]
// that the user accepted (A5).
const (
	// DefaultLinkActivateDays is the life of an ACTIVATE link of a new deployment.
	DefaultLinkActivateDays = 7
	// MinLinkActivateDays is the smallest life of an ACTIVATE link.
	MinLinkActivateDays = 1
	// MaxLinkActivateDays is the hard ceiling of an ACTIVATE link.
	MaxLinkActivateDays = 14
	// DefaultLinkResetMinutes is the life of a RESET link of a new deployment.
	DefaultLinkResetMinutes = 60
	// MinLinkResetMinutes is the smallest life of a RESET link.
	MinLinkResetMinutes = 15
	// MaxLinkResetMinutes is the hard ceiling of a RESET link (one day).
	MaxLinkResetMinutes = 1440
	// DefaultLinkCountryCode is the first value of the country code (Indonesia). The key is not sensitive, so the catalog seeds it.
	DefaultLinkCountryCode = "62"
	// linkCountryCodePattern is 1 to 3 digits with no leading zero.
	linkCountryCodePattern = `^[1-9][0-9]{0,2}$`
)

// Code defaults, used while a key has no version, and the limits of the value schemas.
const (
	// DefaultIdleDays is the idle limit of a new deployment (user answer Q2).
	DefaultIdleDays = 7
	// DefaultAbsoluteDays is the absolute limit of a new deployment (user answer Q1: 90 is also the maximum).
	DefaultAbsoluteDays = 90
	// MinIdleDays is the smallest idle limit.
	MinIdleDays = 1
	// MinAbsoluteDays is the smallest absolute limit.
	MinAbsoluteDays = 7
	// MaxAbsoluteDays is the hard ceiling of both keys.
	MaxAbsoluteDays = 90
)

const ownerModule = "auth"

// RegisterCatalog adds the parameters to the registry (ADR 0036 §2). Each has the global scope level only.
// The schema checks the range of one key. The rule "idle is at most absolute" needs the other key's current value, so the
// settings service checks it at the save and again at the approval (data.md → Settings keys).
func RegisterCatalog(reg *settings.Registry) error {
	global := []settings.ScopeLevel{settings.LevelGlobal}
	params := []settings.Parameter{
		{
			Key:         KeySessionIdleDays,
			OwnerModule: ownerModule,
			Name:        "Batas tidak aktif sesi",
			Description: "Jumlah hari sesi boleh tidak dipakai sebelum perangkat harus masuk lagi. Tidak boleh melebihi batas mutlak sesi.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":` + strconv.Itoa(MinIdleDays) + `,"maximum":` + strconv.Itoa(MaxAbsoluteDays) + `}`),
			Limits:      json.RawMessage(`{"min":` + strconv.Itoa(MinIdleDays) + `,"max":` + strconv.Itoa(MaxAbsoluteDays) + `}`),
			Sensitive:   true,
			ScopeLevels: global,
		},
		{
			Key:         KeySessionAbsoluteDays,
			OwnerModule: ownerModule,
			Name:        "Batas mutlak sesi",
			Description: "Jumlah hari sejak masuk saat sesi berakhir, walaupun dipakai setiap hari. Paling banyak 90 hari.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":` + strconv.Itoa(MinAbsoluteDays) + `,"maximum":` + strconv.Itoa(MaxAbsoluteDays) + `}`),
			Limits:      json.RawMessage(`{"min":` + strconv.Itoa(MinAbsoluteDays) + `,"max":` + strconv.Itoa(MaxAbsoluteDays) + `}`),
			Sensitive:   true,
			ScopeLevels: global,
		},
		{
			Key:         KeyLinkActivateDays,
			OwnerModule: ownerModule,
			Name:        "Masa berlaku Tautan Aktivasi",
			Description: "Jumlah hari Tautan Aktivasi berlaku sejak dibuat. Perubahan tidak menggeser tautan yang sudah dibuat.",
			ValueType:   settings.ValueInteger,
			Unit:        "days",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":` + strconv.Itoa(MinLinkActivateDays) + `,"maximum":` + strconv.Itoa(MaxLinkActivateDays) + `}`),
			Limits:      json.RawMessage(`{"min":` + strconv.Itoa(MinLinkActivateDays) + `,"max":` + strconv.Itoa(MaxLinkActivateDays) + `}`),
			Sensitive:   true,
			ScopeLevels: global,
		},
		{
			Key:         KeyLinkResetMinutes,
			OwnerModule: ownerModule,
			Name:        "Masa berlaku Tautan Reset Kata Sandi",
			Description: "Jumlah menit Tautan Reset Kata Sandi berlaku sejak dibuat. Perubahan tidak menggeser tautan yang sudah dibuat.",
			ValueType:   settings.ValueInteger,
			Unit:        "minutes",
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":` + strconv.Itoa(MinLinkResetMinutes) + `,"maximum":` + strconv.Itoa(MaxLinkResetMinutes) + `}`),
			Limits:      json.RawMessage(`{"min":` + strconv.Itoa(MinLinkResetMinutes) + `,"max":` + strconv.Itoa(MaxLinkResetMinutes) + `}`),
			Sensitive:   true,
			ScopeLevels: global,
		},
		{
			Key:         KeyLinkDefaultCountryCode,
			OwnerModule: ownerModule,
			Name:        "Kode negara bawaan nomor WhatsApp",
			Description: "Kode negara yang menggantikan angka 0 di depan nomor telepon saat membuat tautan WhatsApp. Satu sampai tiga angka, tanpa angka 0 di depan.",
			ValueType:   settings.ValueText,
			ValueSchema: json.RawMessage(`{"type":"string","pattern":"` + linkCountryCodePattern + `"}`),
			ScopeLevels: global,
			FirstValue:  json.RawMessage(`"` + DefaultLinkCountryCode + `"`),
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
