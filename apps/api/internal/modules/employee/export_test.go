package employee

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/employee/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
)

// CreateExtras is the import-only part of the create function (BR42, BR46, BR49), for the service tests.
type CreateExtras = createExtras

// HasGeneratedShape is the one shape rule of platform/accountadmin, kept for the unit test of BR42 item 3.
var HasGeneratedShape = accountadmin.HasGeneratedNumberShape

// The import password and credential functions, for the tests of T38.
var (
	GenerateImportPassword = generateImportPassword
	HashImportPasswords    = hashImportPasswords
	EncryptCredentials     = encryptCredentials
	DecryptCredentials     = decryptCredentials
)

// SetPasswordHasherForTest replaces the hash function of the publish, so a test can look at the state of the pool
// at the moment of the hash (AC110: the hash phase runs before the transaction begins).
func (s *Service) SetPasswordHasherForTest(f func(context.Context, []string) ([]string, error)) {
	s.hashPasswords = f
}

// ObserveNameTidyRulesForTest sets a function that runs after each read of the tidy rules, with the business date of
// the read (BR77).
func (s *Service) ObserveNameTidyRulesForTest(f func(on time.Time)) {
	s.onNameTidyRules = f
}

// HashImportPasswordsReal is the real hash function, for a fake that wraps it.
var HashImportPasswordsReal = hashImportPasswords

// ImportPublishTimeout is the River timeout of the publish job.
func ImportPublishTimeout() time.Duration { return importPublishTimeout }

// ResignOn makes the pointer of a resign date for a test.
func ResignOn(t time.Time) *time.Time { return &t }

// CreateAsImport runs the create function as the import runs it: one transaction, the extras set, no idempotency
// key. It returns the new employee. The test seam stands in for the publish worker until T9 wires it.
func (s *Service) CreateAsImport(ctx context.Context, in contract.RequestEmployeeCreate, x CreateExtras) (contract.ResponseEmployee, error) {
	user, err := requestUser(ctx)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	hash, err := auth.HashPassword(s.defaultPassword)
	if err != nil {
		return contract.ResponseEmployee{}, err
	}
	var out contract.ResponseEmployee
	err = s.inTx(ctx, func(tx pgx.Tx, q *store.Queries) error {
		id, err := s.createRecords(ctx, tx, q, user, in, x, in.FullName, hash)
		if err != nil {
			return err
		}
		out, err = s.view(ctx, q, id)
		return err
	})
	return out, err
}
