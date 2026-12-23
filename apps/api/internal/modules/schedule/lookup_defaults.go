package schedule

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/plannedwork"
	platformsettings "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"
)

// PatternDefaults is GET /lookups/pattern-defaults: the Settings default of the quick form "Atur Jam Kerja"
// (BR59). The value is the global-level answer of the key, read on the business date. The key holds no company
// level override that this lookup could pick: the actor has no single company (BR21).
func (s *Service) PatternDefaults(ctx context.Context) (contract.ResponseSchedulePatternDefaults, error) {
	res, err := s.settings.Resolve(ctx, s.pool, plannedwork.KeyPatternDefaultBreak, platformsettings.Subject{}, dayOf(s.now().In(s.zone)))
	if err != nil {
		return contract.ResponseSchedulePatternDefaults{}, fmt.Errorf("resolve %s: %w", plannedwork.KeyPatternDefaultBreak, err)
	}
	var v struct {
		Minutes int  `json:"minutes"`
		Paid    bool `json:"paid"`
	}
	if err := json.Unmarshal(res.Value, &v); err != nil {
		return contract.ResponseSchedulePatternDefaults{}, fmt.Errorf("decode %s: %w", plannedwork.KeyPatternDefaultBreak, err)
	}
	return contract.ResponseSchedulePatternDefaults{DefaultBreakMinutes: v.Minutes, DefaultBreakPaid: v.Paid}, nil
}
