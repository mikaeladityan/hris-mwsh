package rbac

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/rbac/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// companyRequestLockNamespace is the first key of the idempotency lock of the company access PUT (D14).
// Rbac holds 7_301_001 to 7_301_003 and 7_302_001; Settings holds 7_303_001.
const companyRequestLockNamespace int32 = 7_304_001

// settingsRequestsKey is the primary key of `settings_requests`: the account and the key.
const settingsRequestsKey = "settings_requests_pkey"

// resultAccountCompanies is the result type that the PUT stores in settings_requests.
const resultAccountCompanies = "account_companies"

type companyOptionDTO struct {
	ID        string `json:"id"`
	Code      string `json:"code"`
	LegalName string `json:"legal_name"`
	Active    bool   `json:"active"`
}

// accountCompaniesDTO is ResponseRbacAccountCompanies.
type accountCompaniesDTO struct {
	CompanyIDs      []string           `json:"company_ids"`
	HasAllCompanies bool               `json:"has_all_companies"`
	Companies       []companyOptionDTO `json:"companies"`
}

// assertCompanyAccessManageable is S2-F2 for the company access list: a non-system actor manages an
// account only when it holds every key of that account. The actor keys come from the database in the
// same transaction, never from the token. A protected account stays with system accounts, as in
// assertRoleAssignable. A missing account is 404.
func assertCompanyAccessManageable(ctx context.Context, q *store.Queries, actorID, accountID string) error {
	target, err := q.GetTargetAccountRole(ctx, accountID)
	if isNoRows(err) {
		return notFound("Akun tidak ditemukan")
	}
	if err != nil {
		return err
	}
	actor, err := readActorAccess(ctx, q, actorID)
	if err != nil {
		return err
	}
	if actor.isSystem {
		return nil
	}
	if rbac.IsProtectedRole(target.RoleSlug, target.PositionIsSystem) {
		return forbidden("Akun dengan jabatan Developer atau System hanya dapat dikelola oleh akun System")
	}
	if missing := rbac.MissingPermissions(actor.permissions, target.Permissions); len(missing) > 0 {
		return forbidden("Akun target memiliki hak akses di luar akses Anda: " + strings.Join(missing, ", "))
	}
	return nil
}

// readAccountCompanies builds the response for an actor with the given scope (ADR 0035 §5): the list
// and the company options leave out every company outside the scope.
func readAccountCompanies(ctx context.Context, q *store.Queries, accountID string, scope rbac.Scope) (accountCompaniesDTO, error) {
	all, err := q.GetAccountCompanyAll(ctx, accountID)
	if isNoRows(err) {
		return accountCompaniesDTO{}, notFound("Akun tidak ditemukan")
	}
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("read company all: %w", err)
	}
	stored, err := q.ListAccountCompanyIds(ctx, accountID)
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("list account companies: %w", err)
	}
	options, err := q.ListActiveCompanyOptions(ctx)
	if err != nil {
		return accountCompaniesDTO{}, fmt.Errorf("list company options: %w", err)
	}
	out := accountCompaniesDTO{CompanyIDs: []string{}, HasAllCompanies: all, Companies: []companyOptionDTO{}}
	for _, id := range stored {
		if scope.Allows(id) {
			out.CompanyIDs = append(out.CompanyIDs, id)
		}
	}
	for _, o := range options {
		if scope.Allows(o.ID) {
			out.Companies = append(out.Companies, companyOptionDTO{ID: o.ID, Code: o.Code, LegalName: o.LegalName, Active: o.Active})
		}
	}
	return out, nil
}

// GetAccountCompanies returns the company access list of one account (ADR 0035 §2), limited to the
// companies in the scope of the actor.
func (s *Service) GetAccountCompanies(ctx context.Context, actor auth.User, accountID string) (accountCompaniesDTO, error) {
	q := store.New(s.pool)
	scope, err := readScope(ctx, s.pool, actor)
	if err != nil {
		return accountCompaniesDTO{}, err
	}
	// BR-R2: a hidden account answers 404 like an unknown id, before the 403 rules.
	if err := assertAccountVisible(ctx, q, scope, actor, accountID); err != nil {
		return accountCompaniesDTO{}, err
	}
	if err := assertCompanyAccessManageable(ctx, q, actor.ID, accountID); err != nil {
		return accountCompaniesDTO{}, err
	}
	return readAccountCompanies(ctx, q, accountID, scope)
}

// ReplaceAccountCompanies replaces the links of the account inside the scope of the actor, in one
// transaction (S11, ADR 0035 §2 and §5). A company outside the scope answers 404 and a link outside
// the scope stays. The request lock is the first statement, so two parallel requests with one key run
// one after the other. It returns replayed true when the key already ran with the same body; the
// caller then writes no activity row. A rollback leaves the key free. The change applies on the next
// request of the account, because platform/rbac reads the list from Postgres each time (ADR 0035 §4).
func (s *Service) ReplaceAccountCompanies(ctx context.Context, actor auth.User, accountID string, companyIDs []string, key string) (out accountCompaniesDTO, replayed bool, err error) {
	key = strings.ToLower(key)
	ids := slices.Clone(companyIDs)
	slices.Sort(ids)
	raw, err := json.Marshal(ids)
	if err != nil {
		return accountCompaniesDTO{}, false, fmt.Errorf("request hash: %w", err)
	}
	sum := sha256.Sum256(append([]byte("account.companies.replace:"+accountID+"\x00"), raw...))
	hash := sum[:]

	err = db.InTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.TakeCompanyAccessRequestLock(ctx, store.TakeCompanyAccessRequestLockParams{
			Namespace: companyRequestLockNamespace, RequestKey: actor.ID + ":" + key,
		}); err != nil {
			return err
		}
		if _, err := q.LockTargetAccount(ctx, accountID); isNoRows(err) {
			return notFound("Akun tidak ditemukan")
		} else if err != nil {
			return err
		}
		scope, err := readScope(ctx, tx, actor)
		if err != nil {
			return err
		}
		// BR-R2: a hidden account answers 404 like an unknown id, before the 403 rules and the replay check.
		if err := assertAccountVisible(ctx, q, scope, actor, accountID); err != nil {
			return err
		}
		if err := assertCompanyAccessManageable(ctx, q, actor.ID, accountID); err != nil {
			return err
		}

		stored, err := q.GetCompanyAccessRequest(ctx, store.GetCompanyAccessRequestParams{AccountID: actor.ID, IdempotencyKey: key})
		switch {
		case err == nil:
			if !bytes.Equal(stored.RequestHash, hash) {
				return conflictCode("Kunci permintaan sudah dipakai untuk permintaan lain", "IDEMPOTENCY_KEY_REUSED")
			}
			replayed = true
			out, err = readAccountCompanies(ctx, q, accountID, scope)
			return err
		case !isNoRows(err):
			return err
		}

		// ADR 0035 §5: a company outside the scope is not found. This runs before the 422 check, so
		// the answer never tells an actor whether a company outside its scope exists.
		for _, id := range ids {
			if !scope.Allows(id) {
				return notFound("Perusahaan tidak ditemukan")
			}
		}
		current, err := q.ListAccountCompanyIds(ctx, accountID)
		if err != nil {
			return err
		}
		if err := assertCompaniesAssignable(ctx, q, ids, current); err != nil {
			return err
		}
		if scope.All {
			err = q.DeleteAccountCompanies(ctx, accountID)
		} else {
			err = q.DeleteAccountCompaniesIn(ctx, store.DeleteAccountCompaniesInParams{AccountID: accountID, CompanyIds: scope.IDs})
		}
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			if err := q.InsertAccountCompanies(ctx, store.InsertAccountCompaniesParams{AccountID: accountID, CompanyIds: ids}); err != nil {
				return err
			}
		}
		if err := q.InsertCompanyAccessRequest(ctx, store.InsertCompanyAccessRequestParams{
			AccountID: actor.ID, IdempotencyKey: key, RequestHash: hash, ResultType: resultAccountCompanies, ResultID: accountID,
		}); err != nil {
			// A settings route took the same key in its own lock namespace and won the primary key: this
			// request is a reuse (S11, D03).
			if db.ErrorCode(err) == pgUniqueViolation && pgConstraint(err) == settingsRequestsKey {
				return conflictCode("Kunci permintaan sudah dipakai untuk permintaan lain", "IDEMPOTENCY_KEY_REUSED")
			}
			return err
		}
		out, err = readAccountCompanies(ctx, q, accountID, scope)
		if err != nil {
			return err
		}
		// One log row per company that the change touches: the list before and after, as a union (A5, activity-log
		// flow). It is in this transaction, so a failed row rolls the change back (S02).
		final, err := q.ListAccountCompanyIds(ctx, accountID)
		if err != nil {
			return err
		}
		touched := slices.Clone(current)
		touched = append(touched, final...)
		slices.Sort(touched)
		touched = slices.Compact(touched)
		return s.activity.LogTxCompanies(ctx, tx, touched, activity.Update,
			fmt.Sprintf("Akses perusahaan akun %s diubah menjadi %d perusahaan", accountID, len(out.CompanyIDs)))
	})
	if err != nil {
		return accountCompaniesDTO{}, false, wrap("replace account companies", err)
	}
	return out, replayed, nil
}

// assertCompaniesAssignable answers 422 for an unknown company, and for an inactive company that is
// not on the list yet. An inactive company already on the list may stay, so a replace of the whole
// list never fails on a company that was deactivated after the grant.
func assertCompaniesAssignable(ctx context.Context, q *store.Queries, ids, current []string) error {
	if len(ids) == 0 {
		return nil
	}
	rows, err := q.ListCompanyActiveByIds(ctx, ids)
	if err != nil {
		return err
	}
	known := make(map[string]bool, len(rows))
	for _, r := range rows {
		known[r.ID] = r.Active
	}
	for _, id := range ids {
		active, ok := known[id]
		switch {
		case !ok:
			return invalid("invalid_value", "Perusahaan tidak ditemukan", "company_ids")
		case !active && !slices.Contains(current, id):
			return invalid("invalid_value", "Perusahaan tidak aktif", "company_ids")
		}
	}
	return nil
}
