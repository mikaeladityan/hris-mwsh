package me

import (
	"encoding/json"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/notify"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// pushOwnerModule is the owner module of the three push parameters. The notification feature has no module of
// its own: its store and its push code live in module me and platform/notify (data.md → Settings values).
const pushOwnerModule = "notification"

// RegisterCatalog adds the three Web Push parameters and the quiet hours parameter to the registry (BR35, BR49,
// ADR 0036 §2). Each has the global scope level only: a maker who proposes a value for a company is refused
// (AC52, AC87).
//
// The list of types and the TTL carry a first value, so a new deployment pushes after the first sync (A9).
// The quiet hours first value is off (`enabled` false), so the first sync changes no push (AC85).
// The content mode is sensitive, so it has no first value: its change needs approval (BR14). The sender uses
// the generic mode while the key has no version (AC77).
func RegisterCatalog(reg *platformsettings.Registry) error {
	global := []platformsettings.ScopeLevel{platformsettings.LevelGlobal}
	params := []platformsettings.Parameter{
		{
			Key:         notify.KeyPushTypes,
			OwnerModule: pushOwnerModule,
			Name:        "Jenis notifikasi yang dikirim ke perangkat",
			Description: "Daftar jenis notifikasi yang dikirim sebagai notifikasi perangkat. Daftar kosong mematikan pengiriman.",
			ValueType:   platformsettings.ValueObject,
			ValueSchema: json.RawMessage(`{"type":"object","required":["types"],"additionalProperties":false,` +
				`"properties":{"types":{"type":"array","uniqueItems":true,"items":{"enum":["` + notify.TypeGeneral + `"]}}}}`),
			FirstValue:  json.RawMessage(`{"types":["` + notify.TypeGeneral + `"]}`),
			ScopeLevels: global,
		},
		{
			Key:         notify.KeyPushContentMode,
			OwnerModule: pushOwnerModule,
			Name:        "Isi notifikasi perangkat",
			Description: "generic menampilkan judul tetap tanpa isi. full menampilkan judul dan isi notifikasi di layar perangkat.",
			ValueType:   platformsettings.ValueEnum,
			ValueSchema: json.RawMessage(`{"enum":["generic","full"]}`),
			Sensitive:   true,
			ScopeLevels: global,
		},
		{
			Key:         notify.KeyPushTTLSeconds,
			OwnerModule: pushOwnerModule,
			Name:        "Masa simpan notifikasi perangkat",
			Description: "Lama layanan push boleh menyimpan satu pesan untuk perangkat yang mati. Pesan yang lewat batas ini dibuang.",
			ValueType:   platformsettings.ValueInteger,
			Unit:        "seconds",
			// 60 seconds to 28 days (data.md → Settings values): the longest time that a push service keeps a message.
			ValueSchema: json.RawMessage(`{"type":"integer","minimum":60,"maximum":2419200}`),
			Limits:      json.RawMessage(`{"min":60,"max":2419200}`),
			FirstValue:  json.RawMessage(`86400`),
			ScopeLevels: global,
		},
		{
			Key:         notify.KeyQuietHours,
			OwnerModule: pushOwnerModule,
			Name:        "Jam tenang notifikasi perangkat",
			Description: "Jendela waktu harian tempat notifikasi perangkat tidak dikirim. Notifikasi yang jatuh di jendela ditunda sampai jendela berakhir. Jika masa berlaku notifikasi habis sebelum atau tepat pada akhir jendela, notifikasi perangkat dibatalkan. Notifikasi di dalam aplikasi tidak berubah.",
			ValueType:   platformsettings.ValueObject,
			// Time of day is 24-hour HH:MM (A21). The zone pattern equals the form schema pattern (BR50). The rules that a
			// schema cannot state (start differs from end, a zone the host can load, not Local) run in Check.
			ValueSchema: json.RawMessage(`{"type":"object","required":["enabled","start","end","time_zone"],"additionalProperties":false,` +
				`"properties":{"enabled":{"type":"boolean"},` +
				`"start":{"type":"string","pattern":"^([01][0-9]|2[0-3]):[0-5][0-9]$"},` +
				`"end":{"type":"string","pattern":"^([01][0-9]|2[0-3]):[0-5][0-9]$"},` +
				`"time_zone":{"type":"string","maxLength":64,"pattern":"^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+)*$"}}}`),
			FirstValue:  json.RawMessage(`{"enabled":false,"start":"22:00","end":"06:00","time_zone":"Asia/Jakarta"}`),
			ScopeLevels: global,
			Check:       notify.CheckQuietHours,
		},
	}
	for _, p := range params {
		if err := reg.AddParameter(p); err != nil {
			return err
		}
	}
	return nil
}
