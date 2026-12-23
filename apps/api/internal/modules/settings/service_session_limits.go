package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/authsettings"
)

// The two session keys limit each other (SP-BR3, data.md → Settings keys). The catalog schema checks the range of one key
// only; this check reads the other key on the day the new version starts and refuses a pair that breaks the rule:
// the idle limit must not exceed the absolute limit, and the absolute limit must not go below the idle limit. Equal
// values are allowed. It runs at the save and again at the approval, so a change that passed at the save is refused when
// another change has lowered the absolute limit meanwhile.

// checkSessionLimits answers 422 when `value` of `key` breaks the pair with the other session key on `day`. A key
// that is not a session key passes. The caller holds the transaction, so the read sees the writes of that transaction.
func (s *Service) checkSessionLimits(ctx context.Context, q *store.Queries, key string, value []byte, day time.Time) error {
	var other string
	var otherDefault int
	switch key {
	case authsettings.KeySessionIdleDays.String():
		other, otherDefault = authsettings.KeySessionAbsoluteDays.String(), authsettings.DefaultAbsoluteDays
	case authsettings.KeySessionAbsoluteDays.String():
		other, otherDefault = authsettings.KeySessionIdleDays.String(), authsettings.DefaultIdleDays
	default:
		return nil
	}
	var days int
	if err := json.Unmarshal(value, &days); err != nil {
		return nil // the value schema refuses a value that is not an integer, before and after this check
	}
	raw, err := q.GlobalValueAt(ctx, store.GlobalValueAtParams{ParameterKey: other, Day: dateArg(day)})
	otherDays := otherDefault
	switch {
	case errors.Is(err, pgx.ErrNoRows):
	case err != nil:
		return fmt.Errorf("read %s on %s: %w", other, day.Format(time.DateOnly), err)
	default:
		if err := json.Unmarshal(raw, &otherDays); err != nil {
			otherDays = otherDefault
		}
	}
	if key == authsettings.KeySessionIdleDays.String() && days > otherDays {
		return invalid("session_idle_exceeds_absolute", "Batas tidak aktif tidak boleh melebihi batas mutlak sesi", "value")
	}
	if key == authsettings.KeySessionAbsoluteDays.String() && days < otherDays {
		return invalid("session_absolute_below_idle", "Batas mutlak sesi tidak boleh di bawah batas tidak aktif", "value")
	}
	return nil
}
