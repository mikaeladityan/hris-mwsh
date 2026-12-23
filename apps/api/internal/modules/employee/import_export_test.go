package employee

import "time"

// SetLimits shortens the lock and statement timeouts of the publish transaction, so a held-lock test does not
// wait ten seconds. The production worker always uses defaultImportLimits.
func (w *ImportPublishWorker) SetLimits(lock, statement time.Duration) {
	w.limits = importLimits{lockTimeout: lock, statementTimeout: statement}
}
