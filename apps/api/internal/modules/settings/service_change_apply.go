package settings

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/settings/store"
)

// lockChangeTarget takes the target lock of an approval (D14, flow.md → Lock order).
func (s *Service) lockChangeTarget(ctx context.Context, q *store.Queries, row store.ListChangesRow) error {
	switch row.TargetType {
	case store.SettingsTargetTypeParameter:
		target := scopeTarget{level: row.ScopeLevel, id: row.ScopeID}
		return lockScope(ctx, q, scopeLockNamespace, row.TargetKey+"|"+target.key())
	case store.SettingsTargetTypeWorkflow, store.SettingsTargetTypeTemplate:
		return lockScope(ctx, q, workflowLockNamespace, row.TargetKey)
	}
	return fmt.Errorf("lock change target: unknown type %q", row.TargetType)
}

// applyChange makes the change real in the transaction of the last approval (BR14).
func (s *Service) applyChange(ctx context.Context, q *store.Queries, row store.ListChangesRow, who historyWho) error {
	var payload changePayload
	if err := json.Unmarshal(row.Payload, &payload); err != nil {
		return fmt.Errorf("decode payload: %w", err)
	}
	switch row.TargetType {
	case store.SettingsTargetTypeParameter:
		from := dayOf(row.EffectiveFrom.Time)
		target := scopeTarget{level: row.ScopeLevel, id: row.ScopeID}
		// SP-BR3: a change that passed at the save is checked again here. Another change may have moved the other key
		// since. A refusal rolls the approval back: the change stays pending and no version is written.
		if row.Action != store.SettingsChangeActionCancel {
			if err := s.checkSessionLimits(ctx, q, row.TargetKey, payload.Value, from); err != nil {
				return err
			}
		}
		switch row.Action {
		case store.SettingsChangeActionCreate:
			_, err := s.insertVersion(ctx, q, row.TargetKey, target, payload.Value, from, row.Reason, who)
			return err
		case store.SettingsChangeActionCorrect:
			return s.correctVersion(ctx, q, row.TargetKey, row.TargetVersionID.String, payload.Value, from, row.Reason, who)
		case store.SettingsChangeActionCancel:
			return s.cancelVersion(ctx, q, row.TargetKey, row.TargetVersionID.String, row.Reason, who)
		}
	case store.SettingsTargetTypeWorkflow:
		return s.applyWorkflow(ctx, q, row, payload, who)
	case store.SettingsTargetTypeTemplate:
		return s.applyTemplate(ctx, q, row, payload, who)
	}
	return fmt.Errorf("apply change: no applier for %s %s", row.TargetType, row.Action)
}
