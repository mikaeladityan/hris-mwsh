package settings

// ExpireCronSpec is the cron string of the expiry job, for the test that it names no time zone.
const ExpireCronSpec = expireCron

// SetChangeCondition registers a step condition for one test and returns the function that removes it.
// The settings approval process lists no condition yet, so a test brings its own (BR21).
func SetChangeCondition(name string, holds func(targetKey string) bool) (restore func()) {
	changeConditions[name] = func(f changeFacts) bool { return holds(f.targetKey) }
	return func() { delete(changeConditions, name) }
}
