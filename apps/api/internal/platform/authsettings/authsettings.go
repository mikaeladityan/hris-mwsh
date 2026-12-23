// Package authsettings holds the two Settings parameters of device sessions (docs/modules/auth/data.md → Settings keys):
// the idle limit and the absolute limit of a session. It is a platform package, so the auth, me, and settings modules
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

// RegisterCatalog adds the two parameters to the registry (ADR 0036 §2). Each has the global scope level only.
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
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
