package announcement

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// FormConfig is the Settings defaults that the create form shows (api.md #16). The request sends explicit values:
// the server never fills a field from these defaults (BR23).
type FormConfig struct {
	AckRequiredDefault bool
	DefaultDisplayDays int
}

// FormConfig reads the two defaults from Settings. A key with no version answers 422 SETTING_NOT_SET that names the
// key: the code holds no default (Settings BR7, AC55).
func (s *Service) FormConfig(ctx context.Context) (FormConfig, error) {
	if _, err := requestUser(ctx); err != nil {
		return FormConfig{}, err
	}
	ack, err := readSetting[bool](ctx, s, KeyAckRequiredDefault)
	if err != nil {
		return FormConfig{}, err
	}
	days, err := readSetting[int](ctx, s, KeyDefaultDisplayDays)
	if err != nil {
		return FormConfig{}, err
	}
	return FormConfig{AckRequiredDefault: ack, DefaultDisplayDays: days}, nil
}

// readSetting reads one Settings value of type T on the business date.
func readSetting[T any](ctx context.Context, s *Service, key settings.Key) (T, error) {
	var zero, out T
	got, err := s.reader.Resolve(ctx, s.pool, key, settings.Subject{}, s.businessDate())
	if errors.Is(err, settings.ErrNoValue) {
		return zero, unprocessable(codeSettingMissing, fmt.Sprintf("Parameter %s belum diatur di Pengaturan", key))
	}
	if err != nil {
		return zero, err
	}
	if err := json.Unmarshal(got.Value, &out); err != nil {
		return zero, fmt.Errorf("announcement: read %s: %w", key, err)
	}
	return out, nil
}
