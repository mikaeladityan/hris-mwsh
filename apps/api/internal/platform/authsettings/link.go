package authsettings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// LinkSettings are the three link keys in force (AA-BR4, AA-BR13).
type LinkSettings struct {
	ActivateDays       int
	ResetMinutes       int
	DefaultCountryCode string
}

// Activate is the life of an ACTIVATE link.
func (s LinkSettings) Activate() time.Duration { return time.Duration(s.ActivateDays) * 24 * time.Hour }

// Reset is the life of a RESET link.
func (s LinkSettings) Reset() time.Duration { return time.Duration(s.ResetMinutes) * time.Minute }

var countryCodePattern = regexp.MustCompile(linkCountryCodePattern)

// ReadLinkSettings resolves the three keys on the day of now. A lifetime key with no covering version takes its code
// default (the keys are sensitive, so the catalog cannot give a first value); a value outside the code limits is clamped,
// so a bad row never lengthens a link beyond the ceiling. The country code falls back to the code default when no value
// exists. A value of the wrong shape returns an error and the caller fails the request: it never guesses.
// db may be a pool or the caller's transaction.
func ReadLinkSettings(ctx context.Context, reader *settings.Reader, db store.DBTX, now time.Time) (LinkSettings, error) {
	days, err := readDays(ctx, reader, db, KeyLinkActivateDays, DefaultLinkActivateDays, now)
	if err != nil {
		return LinkSettings{}, err
	}
	minutes, err := readDays(ctx, reader, db, KeyLinkResetMinutes, DefaultLinkResetMinutes, now)
	if err != nil {
		return LinkSettings{}, err
	}
	code, err := readCountryCode(ctx, reader, db, now)
	if err != nil {
		return LinkSettings{}, err
	}
	return clampLinkSettings(days, minutes, code), nil
}

// clampLinkSettings holds both lifetimes inside their hard limits (AA-BR4).
func clampLinkSettings(days, minutes int, code string) LinkSettings {
	return LinkSettings{
		ActivateDays:       min(max(days, MinLinkActivateDays), MaxLinkActivateDays),
		ResetMinutes:       min(max(minutes, MinLinkResetMinutes), MaxLinkResetMinutes),
		DefaultCountryCode: code,
	}
}

func readCountryCode(ctx context.Context, reader *settings.Reader, db store.DBTX, now time.Time) (string, error) {
	if reader == nil {
		return DefaultLinkCountryCode, nil
	}
	resolved, err := reader.Resolve(ctx, db, KeyLinkDefaultCountryCode, settings.Subject{}, now.In(jakarta))
	if errors.Is(err, settings.ErrNoValue) {
		return DefaultLinkCountryCode, nil
	}
	if err != nil {
		return "", fmt.Errorf("authsettings: read %s: %w", KeyLinkDefaultCountryCode, err)
	}
	var code string
	if err := json.Unmarshal(resolved.Value, &code); err != nil {
		return "", fmt.Errorf("authsettings: %s holds a value that is no string: %w", KeyLinkDefaultCountryCode, err)
	}
	if !countryCodePattern.MatchString(code) {
		return "", fmt.Errorf("authsettings: %s holds %q, which is no country code", KeyLinkDefaultCountryCode, code)
	}
	return code, nil
}
