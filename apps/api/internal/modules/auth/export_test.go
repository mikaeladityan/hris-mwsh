package auth

// SetVerifyPassword replaces the password check of a login and returns the function that restores it.
// A test uses it to count the checks of a login (employee AC89). The tests of this package do not run in parallel.
func SetVerifyPassword(f func(hash, plain string) (bool, error)) (restore func()) {
	old := verifyPassword
	verifyPassword = f
	return func() { verifyPassword = old }
}
