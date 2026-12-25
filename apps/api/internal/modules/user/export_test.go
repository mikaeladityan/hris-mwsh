package user

import (
	"context"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
)

// ObserveCreateInput wraps the account create: fn gets each CreateInput that the service passes, then the real
// function runs with the same argument. The returned function puts the real create back.
func ObserveCreateInput(fn func(accountadmin.CreateInput)) (restore func()) {
	real := createAccount
	createAccount = func(ctx context.Context, d accountadmin.DBTX, in accountadmin.CreateInput) (string, error) {
		fn(in)
		return real(ctx, d, in)
	}
	return func() { createAccount = real }
}
