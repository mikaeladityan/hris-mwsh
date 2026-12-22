package rbac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	goredis "github.com/redis/go-redis/v9"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
)

// ActAsSessionMax is the longest act-as session (ADR 0007).
const ActAsSessionMax = 60 * time.Minute

// cleanupTTL keeps the key a day past its end, so an expired session can still be ended with its log entry.
const cleanupTTL = 24 * time.Hour

// ActAsSession is the Redis value of one act-as session. One key per actor: `act-as:session:<actorId>`.
type ActAsSession struct {
	SID             string `json:"sid"`
	TargetAccountID string `json:"target_account_id"`
	StartedAt       string `json:"started_at"`
	ExpiresAt       string `json:"expires_at"`
}

// Expired reports whether the session is at or past `expires_at`. A value that does not parse counts as expired.
func (s ActAsSession) Expired(now time.Time) bool {
	expires, err := time.Parse(time.RFC3339, s.ExpiresAt)
	return err != nil || !expires.After(now)
}

// ActAsStore is the Redis store of the act-as sessions.
type ActAsStore struct{ rdb *goredis.Client }

// NewActAsStore returns the store on a Redis client.
func NewActAsStore(rdb *goredis.Client) *ActAsStore { return &ActAsStore{rdb: rdb} }

func sessionKey(actorID string) string { return "act-as:session:" + actorID }

// startScript replaces the key and returns the old value in one step, so a replaced session is reported once.
var startScript = goredis.NewScript(`
local old = redis.call('GET', KEYS[1])
redis.call('SET', KEYS[1], ARGV[1], 'EX', ARGV[2])
return old
`)

// endScript deletes the key only when its session still has this sid. A new start or a parallel end wins by order.
var endScript = goredis.NewScript(`
local value = redis.call('GET', KEYS[1])
if not value then return 0 end
local ok, session = pcall(cjson.decode, value)
if not ok or type(session) ~= 'table' or session.sid ~= ARGV[1] then return 0 end
return redis.call('DEL', KEYS[1])
`)

func parseSession(value string) *ActAsSession {
	var s ActAsSession
	if err := json.Unmarshal([]byte(value), &s); err != nil {
		return nil
	}
	if s.SID == "" || s.TargetAccountID == "" || s.StartedAt == "" || s.ExpiresAt == "" {
		return nil
	}
	return &s
}

// Read returns the session of the actor, or nil when there is none or the value is unusable.
func (a *ActAsStore) Read(ctx context.Context, actorID string) (*ActAsSession, error) {
	value, err := a.rdb.Get(ctx, sessionKey(actorID)).Result()
	if errors.Is(err, goredis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("act-as: read session: %w", err)
	}
	return parseSession(value), nil
}

// Start stores a new session of at most 60 minutes. replaced is the old session of the actor, once.
func (a *ActAsStore) Start(ctx context.Context, actorID, targetAccountID string, now time.Time) (session *ActAsSession, replaced *ActAsSession, err error) {
	session = &ActAsSession{
		SID:             auth.NewFamilyID(),
		TargetAccountID: targetAccountID,
		StartedAt:       jsontime.Format(now),
		ExpiresAt:       jsontime.Format(now.Add(ActAsSessionMax)),
	}
	payload, err := json.Marshal(session)
	if err != nil {
		return nil, nil, fmt.Errorf("act-as: encode session: %w", err)
	}
	ttl := int((ActAsSessionMax + cleanupTTL) / time.Second)
	old, err := startScript.Run(ctx, a.rdb, []string{sessionKey(actorID)}, string(payload), ttl).Text()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return nil, nil, fmt.Errorf("act-as: start session: %w", err)
	}
	if old != "" {
		replaced = parseSession(old)
	}
	return session, replaced, nil
}

// End deletes the session when it still has this sid. It is true only for the one call that deletes the key.
func (a *ActAsStore) End(ctx context.Context, actorID, sid string) (bool, error) {
	n, err := endScript.Run(ctx, a.rdb, []string{sessionKey(actorID)}, sid).Int()
	if err != nil {
		return false, fmt.Errorf("act-as: end session: %w", err)
	}
	return n == 1, nil
}

// DivisionParent is one row of the Division tree. ParentID is "" for a root.
type DivisionParent struct {
	ID       string
	ParentID string
}

// DescendantIDs returns the IDs of every level below id. id itself is not in the result. It is safe on cyclic data.
func DescendantIDs(rows []DivisionParent, id string) []string {
	children := map[string][]string{}
	for _, row := range rows {
		if row.ParentID != "" {
			children[row.ParentID] = append(children[row.ParentID], row.ID)
		}
	}
	seen := map[string]bool{}
	var result []string
	stack := []string{id}
	for len(stack) > 0 {
		current := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, child := range children[current] {
			if child == id || seen[child] {
				continue
			}
			seen[child] = true
			result = append(result, child)
			stack = append(stack, child)
		}
	}
	return result
}

// ActAsActor is the account that wants to act as another (ADR 0007, BR3 to BR5).
type ActAsActor struct {
	ID       string
	IsSystem bool
	// Rank is nil for a Position with no rank.
	Rank *int32
	// GrantedDivisionIDs are the Divisions named in the grant.
	GrantedDivisionIDs []string
	// CoveredDivisionIDs are the granted Divisions and every sub-Division of them (BR3).
	CoveredDivisionIDs []string
	// ScopeAll is true for a system actor and for an actor whose Role holds company:access:all (ADR 0035 §3).
	ScopeAll bool
	// CompanyIDs is the company access list of an actor without ScopeAll. It is never nil then.
	CompanyIDs []string
}

// CompanyParams returns the company scope arguments (scope_all, company_ids) of the act-as queries. The list is
// never nil: a nil slice binds as NULL and the predicate would then refuse every target for the wrong reason.
func (a ActAsActor) CompanyParams() (scopeAll bool, companyIDs []string) {
	if a.CompanyIDs == nil {
		return a.ScopeAll, []string{}
	}
	return a.ScopeAll, a.CompanyIDs
}

// CanStart is BR4, BR5: the actor is a system account, or holds a grant with a Division.
func (a ActAsActor) CanStart() bool { return a.IsSystem || len(a.GrantedDivisionIDs) > 0 }

// ReadActAsActor reads the actor in at most four queries: the account with its Position, the company list
// of an actor without the all-companies scope, then the grant and the Division tree when a grant exists. It returns nil for a missing or inactive account.
// Eligibility comes from the database on every call, never from a token claim (S05).
func ReadActAsActor(ctx context.Context, q *store.Queries, accountID string) (*ActAsActor, error) {
	row, err := q.ReadActAsActor(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("act-as: read actor: %w", err)
	}
	if row.Status != store.STATUSACTIVE {
		return nil, nil
	}
	actor := &ActAsActor{ID: accountID, IsSystem: row.IsSystem, Rank: rankOf(row.Rank), ScopeAll: row.CompanyAll}
	// The actor own scope, read on every call and never from a token: the guard re-checks an act-as session on
	// each request, so a change of this list applies on the next request (user BR6).
	if !actor.ScopeAll {
		if actor.CompanyIDs, err = q.ReadCompanyScope(ctx, accountID); err != nil {
			return nil, fmt.Errorf("act-as: read company scope: %w", err)
		}
	}
	if row.IsSystem {
		return actor, nil
	}
	if actor.GrantedDivisionIDs, err = q.ListActAsGrantDivisionIDs(ctx, accountID); err != nil {
		return nil, fmt.Errorf("act-as: read grant: %w", err)
	}
	if len(actor.GrantedDivisionIDs) == 0 {
		return actor, nil
	}
	parents, err := q.ListDivisionParents(ctx)
	if err != nil {
		return nil, fmt.Errorf("act-as: read divisions: %w", err)
	}
	rows := make([]DivisionParent, len(parents))
	for i, p := range parents {
		rows[i] = DivisionParent{ID: p.ID, ParentID: p.ParentID.String}
	}
	covered := map[string]bool{}
	for _, id := range actor.GrantedDivisionIDs {
		covered[id] = true
		for _, child := range DescendantIDs(rows, id) {
			covered[child] = true
		}
	}
	for id := range covered {
		actor.CoveredDivisionIDs = append(actor.CoveredDivisionIDs, id)
	}
	return actor, nil
}

func rankOf(v pgtype.Int4) *int32 {
	if !v.Valid {
		return nil
	}
	return &v.Int32
}

// ActAsTarget is the account an act-as token names, as the database holds it.
type ActAsTarget struct {
	Email    string
	RoleSlug string
	Perms    []string
}

// TargetInCompanyScope reports whether the company list of the target is inside the scope of the actor (user BR5):
// the actor has the all-companies scope, or the target list is not empty, lies inside the actor list, and the
// target Role holds no all-companies key. It does not check rank or Division. A caller that FindActAsTarget
// refused uses it to answer 404 for a company refusal and 403 for any other refusal. An unknown target is false.
func TargetInCompanyScope(ctx context.Context, q *store.Queries, actor ActAsActor, targetID string) (bool, error) {
	scopeAll, companyIDs := actor.CompanyParams()
	ok, err := q.TargetInCompanyScope(ctx, store.TargetInCompanyScopeParams{TargetID: targetID, ScopeAll: scopeAll, CompanyIds: companyIDs})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("act-as: check target company scope: %w", err)
	}
	return ok, nil
}

// FindActAsTarget returns the target when the actor may act as it (BR4, BR5), else nil. One query.
func FindActAsTarget(ctx context.Context, q *store.Queries, actor ActAsActor, targetID string) (*ActAsTarget, error) {
	// A non-system actor with no rank or no covered Division may act as nobody.
	if !actor.IsSystem && (actor.Rank == nil || len(actor.CoveredDivisionIDs) == 0) {
		return nil, nil
	}
	scopeAll, companyIDs := actor.CompanyParams()
	params := store.FindActAsTargetParams{
		TargetID:      targetID,
		ActorID:       actor.ID,
		ActorIsSystem: actor.IsSystem,
		DivisionIds:   actor.CoveredDivisionIDs,
		ScopeAll:      scopeAll,
		CompanyIds:    companyIDs,
	}
	if actor.Rank != nil {
		params.ActorRank = pgtype.Int4{Int32: *actor.Rank, Valid: true}
	}
	if params.DivisionIds == nil {
		params.DivisionIds = []string{}
	}
	row, err := q.FindActAsTarget(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("act-as: find target: %w", err)
	}
	return &ActAsTarget{Email: row.Email, RoleSlug: row.RoleSlug, Perms: row.Permissions}, nil
}
