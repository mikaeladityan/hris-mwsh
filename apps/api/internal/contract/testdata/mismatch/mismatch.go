// Package mismatch is a build fixture: its handler returns a type that is not the response of the
// contract, so the package must not build (AC13).
package mismatch

import (
	"context"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

type server struct{ contract.StrictServerInterface }

// AuthLogin returns a string, not contract.AuthLoginResponseObject.
func (server) AuthLogin(context.Context, contract.AuthLoginRequestObject) (string, error) {
	return "", nil
}

var _ contract.StrictServerInterface = server{}
