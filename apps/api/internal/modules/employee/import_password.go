package employee

import (
	"fmt"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// importUnusableHash makes the one password hash of a publish attempt (AA-BR16, EA-AC2). Every account of the run
// holds it: nobody keeps its preimage, so no password logs in, and the owner redeems a link instead. It costs one
// argon2id hash, so the publish calls it before the transaction begins and holds no lock. A retry after a
// rollback makes a new hash.
func importUnusableHash() (string, error) {
	hash, err := auth.UnusableHash()
	if err != nil {
		return "", fmt.Errorf("employee import: make the unusable hash: %w", err)
	}
	return hash, nil
}
