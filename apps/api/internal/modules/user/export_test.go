package user

// ObserveCreateFullName sets the test hook of the create and returns a function that clears it.
func ObserveCreateFullName(fn func(fullName string)) (clear func()) {
	observeCreateFullName = fn
	return func() { observeCreateFullName = nil }
}
