package authsettings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// Limits are the two session limits in force: the idle limit and the absolute limit, in whole days.
type Limits struct {
	IdleDays     int
	AbsoluteDays int
}

// Idle is the idle limit as a duration.
func (l Limits) Idle() time.Duration { return time.Duration(l.IdleDays) * 24 * time.Hour }

// Absolute is the absolute limit as a duration.
func (l Limits) Absolute() time.Duration { return time.Duration(l.AbsoluteDays) * 24 * time.Hour }

// jakarta is the business zone: the version of a key covers calendar days of that zone (Q12 of the settings module).
var jakarta = time.FixedZone("WIB", 7*60*60)

// ReadLimits resolves the two keys on the day of now. A key with no covering version takes its code default
// (the keys are sensitive, so the catalog cannot give a first value). A value outside the code limits is clamped, so a
// bad row can never lengthen a session beyond 90 days: absolute to 7–90, idle to 1 up to the absolute value (SP-BR3).
// An error other than "no value" is returned: the caller fails the request, it never guesses a longer limit.
// db may be a pool or the caller's transaction.
func ReadLimits(ctx context.Context, reader *settings.Reader, db store.DBTX, now time.Time) (Limits, error) {
	idle, err := readDays(ctx, reader, db, KeySessionIdleDays, DefaultIdleDays, now)
	if err != nil {
		return Limits{}, err
	}
	absolute, err := readDays(ctx, reader, db, KeySessionAbsoluteDays, DefaultAbsoluteDays, now)
	if err != nil {
		return Limits{}, err
	}
	return clamp(idle, absolute), nil
}

func clamp(idle, absolute int) Limits {
	absolute = min(max(absolute, MinAbsoluteDays), MaxAbsoluteDays)
	idle = min(max(idle, MinIdleDays), absolute)
	return Limits{IdleDays: idle, AbsoluteDays: absolute}
}

func readDays(ctx context.Context, reader *settings.Reader, db store.DBTX, key settings.Key, fallback int, now time.Time) (int, error) {
	if reader == nil {
		return fallback, nil
	}
	resolved, err := reader.Resolve(ctx, db, key, settings.Subject{}, now.In(jakarta))
	if errors.Is(err, settings.ErrNoValue) {
		return fallback, nil
	}
	if err != nil {
		return 0, fmt.Errorf("authsettings: read %s: %w", key, err)
	}
	return decodeDays(key, resolved.Value)
}

// decodeDays reads a stored limit. The value schema forbids another shape than an integer. The default is no safe guess:
// for the absolute limit it is the longest allowed value, so it could lengthen a session beyond the stored one. Fail
// closed (R1 s12-F1). JSON null is no integer either: it must not decode to 0 and clamp to a limit (retro s12-F2).
func decodeDays(key settings.Key, raw []byte) (int, error) {
	var days *int
	if err := json.Unmarshal(raw, &days); err != nil {
		return 0, fmt.Errorf("authsettings: %s holds a value that is no integer: %w", key, err)
	}
	if days == nil {
		return 0, fmt.Errorf("authsettings: %s holds null, which is no integer", key)
	}
	return *days, nil
}
