package user

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/user/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountadmin"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/accountlink"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db"
	platformstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// accountRow is one account with its Role names and profile. ListUsers and GetUser return the same columns.
type accountRow = store.GetUserRow

// emailOrEmpty reads the nullable login email of a response (a placeholder account has none, BR43).
func emailOrEmpty(email *string) string {
	if email == nil {
		return ""
	}
	return *email
}

func toUserDTO(row accountRow) contract.ResponseUser {
	var out contract.ResponseUser
	out.Id = row.ID
	// BR43: an account with no real email shows no email; its stored value is the placeholder.
	if !accountadmin.IsPlaceholderEmail(row.Email) {
		out.Email = &row.Email
	}
	if row.Username != "" {
		out.Username = &row.Username
	}
	out.Status = contract.Status(row.Status)
	out.IsRestricted = rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem)
	out.Role.Id = row.RoleID
	out.Role.Slug = row.RoleSlug
	out.Role.Name = rbac.RoleDisplayName(row.DivisionName, row.PositionName)
	out.Role.IsSystem = row.PositionIsSystem
	out.Profile.FirstName = row.FirstName.String // "" when the account has no profile row
	out.Profile.LastName = db.PtrFromText(row.LastName)
	out.Profile.Photo = db.PtrFromText(row.Photo)
	out.Profile.Phone = db.PtrFromText(row.Phone)
	out.Profile.Whatsapp = db.PtrFromText(row.Whatsapp)
	out.EmployeeId = db.PtrFromText(row.EmployeeID)
	out.EmployeeNumber = db.PtrFromText(row.EmployeeNumber)
	out.CreatedAt = jsontime.Time(row.CreatedAt.Time)
	out.UpdatedAt = jsontime.Time(row.UpdatedAt.Time)
	// BR10: company_count holds the companies inside the scope of the actor, so a non-all actor never learns how
	// many other companies an account has.
	companyAll, companyCount := row.CompanyAll, int(row.CompanyCount)
	out.CompanyAll, out.CompanyCount = &companyAll, &companyCount
	fillLinkFields(&out, row)
	return out
}

// fillLinkFields sets the activation time and the link fields of the response (UA-BR4, auth AA-BR18). The id, the
// purpose, and the expiry are set only for a live link: an expired, used, or voided one leaves them null.
func fillLinkFields(out *contract.ResponseUser, row accountRow) {
	if row.ActivatedAt.Valid {
		at := jsontime.Time(row.ActivatedAt.Time)
		out.ActivatedAt = &at
	}
	state := contract.AccountLinkState(row.LinkState)
	out.LinkState = &state
	if row.LinkState != string(accountlink.StateLive) {
		return
	}
	purpose := contract.AccountLinkPurpose(row.LinkPurpose)
	expires := jsontime.Time(row.LinkExpiresAt.Time)
	out.LinkId, out.LinkPurpose, out.LinkExpiresAt = &row.LinkID, &purpose, &expires
}

func toListItem(user contract.ResponseUser, canActAs bool, hasGrant *bool) contract.ResponseUserListItem {
	return contract.ResponseUserListItem{
		CanActAs: canActAs, CreatedAt: user.CreatedAt, Email: user.Email, HasActAsGrant: hasGrant, Id: user.Id,
		IsRestricted: user.IsRestricted, Profile: user.Profile, Role: user.Role, Status: user.Status, UpdatedAt: user.UpdatedAt,
		EmployeeId: user.EmployeeId, EmployeeNumber: user.EmployeeNumber, Username: user.Username,
		CompanyAll: user.CompanyAll, CompanyCount: user.CompanyCount,
		// The list shows the state and the activation time only; the link id and the expiry are in the detail (UA-BR4).
		ActivatedAt: user.ActivatedAt, LinkState: user.LinkState,
	}
}

// ── company scope (ADR 0035, user BR1, BR2, BR6) ──────────────────────────────

// scopeParams returns the scope arguments of the read queries. The list is never nil: a nil slice binds as NULL,
// and the predicate would then answer for the wrong reason.
func scopeParams(scope rbac.Scope) (scopeAll bool, companyIDs []string) {
	if scope.IDs == nil {
		return scope.All, []string{}
	}
	return scope.All, scope.IDs
}

// requestScope reads the company scope of the request user from the database on each call (BR6). In an act-as
// session auth.User holds the target, so the scope is the one of the target.
func requestScope(ctx context.Context, db store.DBTX, actor auth.User) (rbac.Scope, error) {
	return rbac.CompanyScope(ctx, db, actor)
}

// assertInScope answers 404 with the text of a missing account when the account is outside the scope of the
// actor (BR2), by the same GetUser predicate that the detail uses. It runs before every rule that would answer
// 403 or 409, so no other answer tells an actor that an account outside its scope exists.
// It returns the scope that it read, so the caller can build its answer inside the same scope.
func assertInScope(ctx context.Context, db store.DBTX, actor auth.User, id string) (rbac.Scope, error) {
	scope, err := requestScope(ctx, db, actor)
	if err != nil {
		return rbac.Scope{}, err
	}
	if _, err := readUser(ctx, store.New(db), id, scope); err != nil {
		return rbac.Scope{}, err
	}
	return scope, nil
}

// recheckScopeLocked locks the target account row and checks the scope again. Call it after the RBAC_GRANT lock, the
// order that every Role writer keeps (D14). A company list replace holds the same row lock, so a replace that
// commits while this write waits shows in the second check as a 404, and the write never lands on an account that
// left the scope (D03).
func recheckScopeLocked(ctx context.Context, tx pgx.Tx, actor auth.User, id string) error {
	if _, err := store.New(tx).LockAccountRow(ctx, id); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("user: lock account row: %w", err)
	}
	_, err := assertInScope(ctx, tx, actor, id)
	return err
}

// ── list and read ─────────────────────────────────────────────────────────────

// listUsers returns one page of users. The flags of the page come from one batch, never a query per row (D09).
func listUsers(ctx context.Context, pool *pgxpool.Pool, actor auth.User, q listQuery) (contract.ResponseUserList, error) {
	actorID := actor.ID
	queries := store.New(pool)
	scope, err := requestScope(ctx, pool, actor)
	if err != nil {
		return contract.ResponseUserList{}, err
	}
	// BR11: a non-all actor never sees an account without a company, so the filter gives an empty page, not a 422.
	if q.withoutCompany && !scope.All {
		return contract.ResponseUserList{Items: []contract.ResponseUserListItem{}, Page: q.page, Take: q.take, Total: 0, Query: q.echo()}, nil
	}
	scopeAll, companyIDs := scopeParams(scope)
	status := store.NullSTATUS{}
	if q.status != "" {
		status = store.NullSTATUS{STATUS: store.STATUS(q.status), Valid: true}
	}
	roleID := pgtype.Text{}
	if q.roleID != "" {
		roleID = pgtype.Text{String: q.roleID, Valid: true}
	}
	search := db.SubstringSearchText(q.search)
	rows, err := queries.ListUsers(ctx, store.ListUsersParams{
		ActorID: actorID, Status: status, RoleID: roleID, Search: search,
		ScopeAll: scopeAll, CompanyIds: companyIDs, WithoutCompany: q.withoutCompany,
		RowOffset: int32((q.page - 1) * q.take), RowLimit: int32(q.take), //nolint:gosec // the list window caps both at 10000
	})
	if err != nil {
		return contract.ResponseUserList{}, fmt.Errorf("user: list: %w", err)
	}
	total, err := queries.CountUsers(ctx, store.CountUsersParams{
		ActorID: actorID, Status: status, RoleID: roleID, Search: search,
		ScopeAll: scopeAll, CompanyIds: companyIDs, WithoutCompany: q.withoutCompany,
	})
	if err != nil {
		return contract.ResponseUserList{}, fmt.Errorf("user: count: %w", err)
	}

	// BR13, BR14: both flags for the page come from one batch.
	pageIDs := make([]string, len(rows))
	for i, row := range rows {
		pageIDs[i] = row.ID
	}
	eligible, granted, actorIsSystem, err := actAsFlags(ctx, pool, queries, actorID, pageIDs)
	if err != nil {
		return contract.ResponseUserList{}, err
	}

	items := make([]contract.ResponseUserListItem, len(rows))
	for i, row := range rows {
		var hasGrant *bool
		if actorIsSystem {
			has := granted[row.ID]
			hasGrant = &has
		}
		items[i] = toListItem(toUserDTO(accountRow(row)), eligible[row.ID], hasGrant)
	}
	return contract.ResponseUserList{Items: items, Page: q.page, Take: q.take, Total: int(total), Query: q.echo()}, nil
}

// actAsFlags reads the actor, then the eligible accounts and (for a system actor) the granted accounts of the
// page. The number of statements does not depend on the page size.
func actAsFlags(ctx context.Context, pool *pgxpool.Pool, queries *store.Queries, actorID string, pageIDs []string) (eligible, granted map[string]bool, actorIsSystem bool, err error) {
	eligible, granted = map[string]bool{}, map[string]bool{}
	actor, err := rbac.ReadActAsActor(ctx, platformstore.New(pool), actorID)
	if err != nil {
		return nil, nil, false, fmt.Errorf("user: read act-as actor: %w", err)
	}
	if actor == nil || len(pageIDs) == 0 {
		return eligible, granted, actor != nil && actor.IsSystem, nil
	}
	// A non-system actor with no rank or no covered Division may act as nobody.
	if actor.IsSystem || (actor.Rank != nil && len(actor.CoveredDivisionIDs) > 0) {
		scopeAll, companyIDs := actor.CompanyParams()
		params := store.ListActAsEligibleIDsParams{AccountIds: pageIDs, ActorID: actorID, ActorIsSystem: actor.IsSystem, DivisionIds: actor.CoveredDivisionIDs, ScopeAll: scopeAll, CompanyIds: companyIDs}
		if params.DivisionIds == nil {
			params.DivisionIds = []string{}
		}
		if actor.Rank != nil {
			params.ActorRank = pgtype.Int4{Int32: *actor.Rank, Valid: true}
		}
		ids, err := queries.ListActAsEligibleIDs(ctx, params)
		if err != nil {
			return nil, nil, false, fmt.Errorf("user: list eligible: %w", err)
		}
		for _, id := range ids {
			eligible[id] = true
		}
	}
	if actor.IsSystem {
		ids, err := queries.ListGrantedAccountIDs(ctx, pageIDs)
		if err != nil {
			return nil, nil, false, fmt.Errorf("user: list granted: %w", err)
		}
		for _, id := range ids {
			granted[id] = true
		}
	}
	return eligible, granted, actor.IsSystem, nil
}

// listRoleOptions lists the Roles for the user form. Roles in hidden Divisions are left out (spec §8).
func listRoleOptions(ctx context.Context, db store.DBTX) ([]contract.ResponseRoleOption, error) {
	rows, err := store.New(db).ListRoleOptions(ctx)
	if err != nil {
		return nil, fmt.Errorf("user: list role options: %w", err)
	}
	out := make([]contract.ResponseRoleOption, len(rows))
	for i, row := range rows {
		out[i] = contract.ResponseRoleOption{
			Id: row.ID, Slug: row.Slug, Name: rbac.RoleDisplayName(row.DivisionName, row.PositionName), IsSystem: row.PositionIsSystem,
		}
	}
	return out, nil
}

// readUser reads one account inside the scope. An account outside it answers 404, like an unknown id (BR2).
func readUser(ctx context.Context, queries *store.Queries, id string, scope rbac.Scope) (contract.ResponseUser, error) {
	scopeAll, companyIDs := scopeParams(scope)
	row, err := queries.GetUser(ctx, store.GetUserParams{ID: id, ScopeAll: scopeAll, CompanyIds: companyIDs})
	if errors.Is(err, pgx.ErrNoRows) {
		return contract.ResponseUser{}, errUserNotFound()
	}
	if err != nil {
		return contract.ResponseUser{}, fmt.Errorf("user: read: %w", err)
	}
	return toUserDTO(row), nil
}

func getByID(ctx context.Context, db store.DBTX, actor auth.User, id string) (contract.ResponseUser, error) {
	scope, err := requestScope(ctx, db, actor)
	if err != nil {
		return contract.ResponseUser{}, err
	}
	return readUser(ctx, store.New(db), id, scope)
}

// precheckManageable is the check that runs before a write to another account, outside the transaction: the own
// account (403), then the scope (404), then the rules of fetchManageable. The scope comes before those rules, so a
// 403 for the keys or the Role of an account never tells that an account outside the scope exists.
func precheckManageable(ctx context.Context, pool *pgxpool.Pool, actor auth.User, id string) error {
	if actor.ID != "" && id == actor.ID {
		return errSelfManage()
	}
	if _, err := assertInScope(ctx, pool, actor, id); err != nil {
		return err
	}
	return fetchManageable(ctx, store.New(pool), id, actor.ID)
}

// ── manageable target rules ───────────────────────────────────────────────────

// fetchManageable refuses the own account, an unknown account, a protected account (developer or system Role),
// and, for a non-system actor, an account whose Role holds a key the actor lacks (S2-F2).
func fetchManageable(ctx context.Context, queries *store.Queries, id, actorID string) error {
	if actorID != "" && id == actorID {
		return errSelfManage()
	}
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	return assertTargetKeysHeld(ctx, queries, actorID, row.Permissions)
}

// recheckManageableLocked: the fetchManageable check runs before the transaction. A Role change that commits in
// between could make the target protected (#133). Take RBAC_GRANT, the lock every Role writer takes, then read the
// Role again inside the transaction before the write. The key rule of fetchManageable runs again here, with the
// actor keys and the target keys read under the lock. An empty actorID skips that rule (hard delete).
func recheckManageableLocked(ctx context.Context, queries *store.Queries, id, actorID string) error {
	// The same RBAC_GRANT key as accountadmin.LockRbacGrant. This function keeps its *store.Queries parameter
	// because the recheck test calls it that way, so it takes the lock through its own query.
	if err := queries.LockRbacGrant(ctx); err != nil {
		return fmt.Errorf("user: lock rbac grant: %w", err)
	}
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	return assertTargetKeysHeld(ctx, queries, actorID, row.Permissions)
}

// assertTargetKeysHeld is the delegation rule for a write to another account (S2-F2, user decision 2026-12-21):
// a non-system actor manages only an account whose Role keys the actor holds too. The actor keys come from the
// database, never from the token (spec §8). A system actor and an empty actorID pass.
func assertTargetKeysHeld(ctx context.Context, queries *store.Queries, actorID string, targetKeys []string) error {
	if actorID == "" {
		return nil
	}
	actor, err := queries.ReadActorAccess(ctx, actorID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && actor.Status != store.STATUSACTIVE) {
		return httpx.Forbidden("Akun Anda tidak aktif", "")
	}
	if err != nil {
		return fmt.Errorf("user: read actor: %w", err)
	}
	if actor.PositionIsSystem {
		return nil
	}
	if missing := rbac.MissingPermissions(actor.Permissions, targetKeys); len(missing) > 0 {
		return httpx.Forbidden("Akun target memiliki hak akses di luar akses Anda: "+strings.Join(missing, ", "), "")
	}
	return nil
}

// assertNotEmployeeAccount is BR13: the Jabatan, the status, and the delete of an account that an employee
// owns come from the employee. The reply is 409 ACCOUNT_MANAGED_BY_EMPLOYEE. A password reset and a profile
// edit do not call this.
func assertNotEmployeeAccount(ctx context.Context, queries *store.Queries, id string) error {
	owned, err := queries.AccountBelongsToEmployee(ctx, id)
	if err != nil {
		return fmt.Errorf("user: read employee link: %w", err)
	}
	if owned {
		return errManagedByEmployee()
	}
	return nil
}

// notFound maps the shared "no account" error to the 404 of this module. Other errors pass through.
func notFound(err error) error {
	if errors.Is(err, accountadmin.ErrNotFound) {
		return errUserNotFound()
	}
	return err
}

// ── writes ────────────────────────────────────────────────────────────────────

// logAccountTx writes the activity log rows of a change to one account in the caller's transaction: one row per
// company on the access list of the account, or one untagged row when the list is empty (activity-log BR-L1, BR-L8).
// The list is the one of write time. A failure fails the transaction, so no change commits without its entry (S02).
func logAccountTx(ctx context.Context, tx store.DBTX, w *activity.Writer, accountID, kind, description string) error {
	companies, err := store.New(tx).ListAccountCompanyIds(ctx, accountID)
	if err != nil {
		return fmt.Errorf("user: read account companies: %w", err)
	}
	return w.LogTxCompanies(ctx, tx, companies, kind, description)
}

// logAccountLinesTx writes several lines for one account in the caller's transaction, each line one row per company.
func logAccountLinesTx(ctx context.Context, tx store.DBTX, w *activity.Writer, accountID string, lines []string) error {
	for _, line := range lines {
		if err := logAccountTx(ctx, tx, w, accountID, activity.Update, line); err != nil {
			return err
		}
	}
	return nil
}

type createInput struct {
	email, password, roleID, firstName string
	lastName                           *string
	// companyIDs is the company access list of the new account (BR3). nil and empty both mean no company.
	companyIDs []string
}

// createUser creates an account, its profile, its company list, and its log rows in one transaction (BR3, AC9).
// The order of the failures is the one of flow.md: a company outside the scope of the actor answers 404, then an
// empty list of a non-all actor answers 422, then an unknown or inactive company answers 422, then S2-F2, then the
// taken email (409). The scope is read under RBAC_GRANT, in the transaction.
func createUser(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, in createInput, actor auth.User) (contract.ResponseUser, error) {
	hash, err := auth.HashPassword(in.password)
	if err != nil {
		return contract.ResponseUser{}, err
	}
	companyIDs := slices.Compact(slices.Sorted(slices.Values(in.companyIDs)))
	var out contract.ResponseUser
	err = db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
			return err
		}
		scope, err := requestScope(ctx, tx, actor)
		if err != nil {
			return err
		}
		// The shared check answers 404 for an id outside the scope first, then 422 for an unknown or inactive one.
		if err := accountadmin.AssertCompaniesAssignable(ctx, tx, scope, companyIDs, nil); err != nil {
			return err
		}
		if !scope.All && len(companyIDs) == 0 {
			return errValidation("too_small", "Pilih minimal satu perusahaan", "company_ids")
		}
		if err := accountadmin.AssertRoleAssignable(ctx, tx, actor.ID, "", in.roleID); err != nil {
			return err
		}
		id, err := accountadmin.Create(ctx, tx, accountadmin.CreateInput{
			Email: in.email, PasswordHash: hash, RoleID: in.roleID, Status: accountadmin.StatusActive,
			// UA-BR1: the typed password is an initial one. The flag limits the account to the change-password step
			// and starts the 30-day period of employee BR37.
			MustChangePassword: true,
			FullName:           fullNameOf(in.firstName, in.lastName),
		})
		if err != nil {
			return err
		}
		if err := queries.InsertUserProfile(ctx, store.InsertUserProfileParams{AccountID: id, FirstName: in.firstName, LastName: db.TextFromPtr(in.lastName)}); err != nil {
			return fmt.Errorf("user: insert profile: %w", err)
		}
		if err := accountadmin.InsertCompanies(ctx, tx, id, companyIDs); err != nil {
			return err
		}
		// Every id of the list is inside the scope of the actor, so the answer reads the new account in that scope.
		out, err = readUser(ctx, queries, id, scope)
		if err != nil {
			return err
		}
		return w.LogTxCompanies(ctx, tx, companyIDs, activity.Create, "User created: "+emailOrEmpty(out.Email)+" ("+out.Role.Name+")")
	})
	return out, err
}

// fullNameOf joins the profile names into the name that the generated username comes from (employee BR58).
func fullNameOf(first string, last *string) string {
	if last == nil {
		return strings.TrimSpace(first)
	}
	return strings.TrimSpace(first + " " + *last)
}

type profileInput struct {
	firstName *string
	// setLastName is true when the request named last_name; lastName nil then clears it.
	setLastName bool
	lastName    *string
}

func updateProfile(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, id string, in profileInput, actor auth.User) (contract.ResponseUser, error) {
	if err := precheckManageable(ctx, pool, actor, id); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		scope, err := assertInScope(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actor.ID); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		err = queries.UpsertUserProfile(ctx, store.UpsertUserProfileParams{
			AccountID: id, FirstName: db.TextFromPtr(in.firstName), LastName: db.TextFromPtr(in.lastName), SetLastName: in.setLastName,
		})
		if db.ErrorCode(err) == pgForeignKeyViolation {
			return httpxConflict("User tidak dapat diperbarui")
		}
		if err != nil {
			return fmt.Errorf("user: upsert profile: %w", err)
		}
		n, err := queries.TouchAccount(ctx, id)
		if err != nil {
			return fmt.Errorf("user: touch account: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		out, err = readUser(ctx, queries, id, scope)
		if err != nil {
			return err
		}
		return logAccountTx(ctx, tx, w, id, activity.Update, "User profile updated: "+id)
	})
	return out, err
}

func changeRole(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, id, roleID string, actor auth.User) (contract.ResponseUser, error) {
	if err := precheckManageable(ctx, pool, actor, id); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		// Lock order: the account session lock first, then RBAC_GRANT (D14).
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		scope, err := assertInScope(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
			return err
		}
		if err := accountadmin.LockRbacGrant(ctx, tx); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := accountadmin.AssertRoleAssignable(ctx, tx, actor.ID, id, roleID); err != nil {
			return err
		}
		n, err := queries.UpdateAccountRole(ctx, store.UpdateAccountRoleParams{RoleID: roleID, ID: id})
		if err != nil {
			return fmt.Errorf("user: update role: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		// BR3: the revocation time is written in this transaction, under the lock (L168). A Role change keeps the
		// sessions: only the access tokens end, and the next request refreshes with the new Role (SP-BR12).
		if err := notFound(accountadmin.StampSessions(ctx, tx, id)); err != nil {
			return err
		}
		out, err = readUser(ctx, queries, id, scope)
		if err != nil {
			return err
		}
		return logAccountTx(ctx, tx, w, id, activity.Update, "User role changed: "+id+" → "+out.Role.Name)
	})
	return out, err
}

func changeStatus(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, id string, status contract.Status, actor auth.User) (contract.ResponseUser, error) {
	if err := precheckManageable(ctx, pool, actor, id); err != nil {
		return contract.ResponseUser{}, err
	}
	var out contract.ResponseUser
	err := db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		scope, err := assertInScope(ctx, tx, actor, id)
		if err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actor.ID); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
			return err
		}
		if err := setStatusLocked(ctx, tx, id, status); err != nil {
			return err
		}
		// BR3: a suspend writes the revocation time in this transaction, under the lock (L168).
		if status == contract.Status(store.STATUSSUSPENDED) {
			if err := notFound(accountadmin.RevokeSessions(ctx, tx, id)); err != nil {
				return err
			}
		}
		out, err = readUser(ctx, queries, id, scope)
		if err != nil {
			return err
		}
		return logAccountTx(ctx, tx, w, id, activity.Update, "User status changed: "+id+" → "+string(out.Status))
	})
	return out, err
}

// setStatusLocked writes the new status under the session lock. An ACTIVE status first tries Reactivate: an account
// that the password deadline job locked (UA-BR1, employee BR39) comes back with the mark cleared and a new period.
// SetStatus alone would leave such an account SUSPENDED. Any other account takes the plain status write.
func setStatusLocked(ctx context.Context, tx pgx.Tx, id string, status contract.Status) error {
	if status == contract.Status(store.STATUSACTIVE) {
		err := accountadmin.Reactivate(ctx, tx, id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, accountadmin.ErrNotLocked) {
			return err
		}
	}
	return notFound(accountadmin.SetStatus(ctx, tx, id, accountadmin.Status(status)))
}

func resetPassword(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, id, newPassword string, actor auth.User) error {
	if err := precheckManageable(ctx, pool, actor, id); err != nil {
		return err
	}
	hash, err := auth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		queries := store.New(tx)
		if err := accountadmin.LockSessions(ctx, tx, id); err != nil {
			return err
		}
		if _, err := assertInScope(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, queries, id, actor.ID); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		n, err := queries.UpdateAccountPassword(ctx, store.UpdateAccountPasswordParams{Password: hash, ID: id})
		if err != nil {
			return fmt.Errorf("user: update password: %w", err)
		}
		if n == 0 {
			return errUserNotFound()
		}
		// SP-BR11: every session ends with ADMIN_RESET.
		if err := notFound(accountadmin.ResetSessions(ctx, tx, id)); err != nil {
			return err
		}
		// The activity log never holds the password.
		return logAccountTx(ctx, tx, w, id, activity.Update, "User password reset: "+id)
	})
}

// hardDelete removes a SUSPENDED account for good. A live account answers 409 and an unknown one 404.
//
// The scope check comes right after the own-account rule and before every other read of the target (BR2): an
// account outside the scope answers 404 and nothing is deleted. It runs again inside the transaction, before
// the delete.
func hardDelete(ctx context.Context, pool *pgxpool.Pool, w *activity.Writer, id string, actor auth.User) error {
	if actor.ID != "" && id == actor.ID {
		return errSelfManage()
	}
	if _, err := assertInScope(ctx, pool, actor, id); err != nil {
		return err
	}
	queries := store.New(pool)
	row, err := queries.GetAccountAccess(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return errUserNotFound()
	}
	if err != nil {
		return fmt.Errorf("user: read account: %w", err)
	}
	if rbac.IsProtectedRole(row.RoleSlug, row.PositionIsSystem) {
		return errProtectedTarget()
	}
	// BR13 comes before the status rule: an account of an employee answers the same 409 in every status.
	if err := assertNotEmployeeAccount(ctx, queries, id); err != nil {
		return err
	}
	if row.Status != store.STATUSSUSPENDED {
		return httpxConflict("User harus di-suspend terlebih dahulu")
	}
	return db.InTx(ctx, pool, func(tx pgx.Tx) error {
		if _, err := assertInScope(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := recheckManageableLocked(ctx, store.New(tx), id, ""); err != nil {
			return err
		}
		if err := recheckScopeLocked(ctx, tx, actor, id); err != nil {
			return err
		}
		if err := assertNotEmployeeAccount(ctx, store.New(tx), id); err != nil {
			return err
		}
		// The row is written before the delete, in the same transaction, with the companies that the account
		// holds now: the delete removes the list (activity-log flow, writers).
		if err := logAccountTx(ctx, tx, w, id, activity.Clean, "User hard-deleted: "+id); err != nil {
			return err
		}
		// The status is checked again in the statement: a parallel unsuspend between the guard above and
		// this delete must not purge an active account (TOCTOU).
		return notFound(accountadmin.Delete(ctx, tx, id, accountadmin.StatusSuspended))
	})
}
