package auth

import (
	"context"
	"time"
)

// Actor is the real actor of an act-as session (ADR 0007).
type Actor struct {
	ID    string
	Email string
	SID   string
}

// User is the account that a request acts for. `authenticate` puts it in the request context.
// In an act-as session the fields name the target and Act names the real actor.
type User struct {
	ID       string
	Role     string
	Perms    []string
	Email    string
	IsSystem bool
	// Fid is the refresh token family of the login. Empty in an act-as session.
	Fid string
	// IssuedAt is the `iat` of the access token. An act-as token reuses it (L168).
	IssuedAt *time.Time
	Act      *Actor
}

// Account is the token account as `authenticate` read it: the real actor for an act-as token (N1).
type Account struct {
	ID     string
	Status string
	// MustChangePassword is the flag of employee BR23: true until the first-login password change.
	MustChangePassword bool
}

type userKey struct{}
type accountKey struct{}

// WithUser returns a context that carries the request user.
func WithUser(ctx context.Context, u User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

// UserFrom returns the request user. ok is false when `authenticate` did not run.
func UserFrom(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(userKey{}).(User)
	return u, ok
}

// WithAccount returns a context that carries the token account.
func WithAccount(ctx context.Context, a Account) context.Context {
	return context.WithValue(ctx, accountKey{}, a)
}

// AccountFrom returns the token account that `authenticate` read.
func AccountFrom(ctx context.Context) (Account, bool) {
	a, ok := ctx.Value(accountKey{}).(Account)
	return a, ok
}
