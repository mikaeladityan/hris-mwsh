// Package match is a build fixture: its handler returns the response type of the contract.
package match

import (
	"context"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
)

type server struct{ contract.StrictServerInterface }

// AuthLogin matches the strict server interface.
func (server) AuthLogin(context.Context, contract.AuthLoginRequestObject) (contract.AuthLoginResponseObject, error) {
	return nil, nil
}

var _ contract.StrictServerInterface = server{}
