package overtime

import "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/settings"

// The Settings parameters that the order service reads (BR16). The catalog entry of each key, with its type, bounds, and
// first value, is declared by the Settings catalog (plan T23, docs/modules/settings/delta-time-off.md §4). The code holds
// no value (D01): a key with no version for the date answers settings.ErrNoValue.
var (
	// KeyEligible is the bool of BR3, by global, position, or employee type scope.
	KeyEligible = settings.NewKey("overtime.eligible")
	// KeyMaxMinutesPerDay is the day cap of BR5 (catalog maximum 240).
	KeyMaxMinutesPerDay = settings.NewKey("overtime.max_minutes_per_day")
	// KeyMaxMinutesPerWeek is the week cap of BR5 (catalog maximum 1,080).
	KeyMaxMinutesPerWeek = settings.NewKey("overtime.max_minutes_per_week")
)

// The workflow processes of BR2. A workday order follows ProcessOrder. A weekly rest or public holiday order follows
// ProcessOrderRestDay, which adds a key step after the Atasan step.
const (
	ProcessOrder        = "overtime.order"
	ProcessOrderRestDay = "overtime.order_rest_day"
)
