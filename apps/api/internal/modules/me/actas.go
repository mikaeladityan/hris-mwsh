package me

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/contract"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/modules/me/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/activity"
	platformauth "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/auth"
	dbstore "github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/db/store"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/httpx/middleware"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/jsontime"
	"github.com/mikaeladityan/hris-mwsh/apps/api/internal/platform/rbac"
)

// Act-as (ADR 0007, docs/modules/act-as): an actor with a grant or a system Position acts as another account
// for at most 60 minutes. The session lives in Redis (platform/rbac); the act-as token is a normal access
// token of the target with the actor in `act`. Eligibility comes from the database on every call (S05).

const (
	defaultActAsTake = 25
	reasonExpired    = "waktu habis"
)

// wib is Asia/Jakarta for the text of the activity log. A fixed offset: the zone has no daylight saving,
// and a process without tzdata still works.
var wib = time.FixedZone("WIB", 7*60*60)

// clock is the wall-clock time (HH:MM, Asia/Jakarta) in the text of the activity log.
func clock(t time.Time) string { return t.In(wib).Format("15:04") }

// actAsActor is the real actor of a request: the token account, or `act` of an act-as token. The session
// entries name the actor in `email` and carry their own text, so they use the bare email.
type actAsActor struct {
	ID    string
	Email string
}

func actorOf(user platformauth.User) actAsActor {
	if user.Act != nil {
		return actAsActor{ID: user.Act.ID, Email: user.Act.Email}
	}
	return actAsActor{ID: user.ID, Email: user.Email}
}

func notEligible() error {
	return httpx.Forbidden("Akun ini tidak dapat diakses dengan act-as", "ACT_AS_NOT_ELIGIBLE")
}

func displayName(first, last pgtype.Text) string {
	var parts []string
	for _, p := range []pgtype.Text{first, last} {
		if p.Valid && p.String != "" {
			parts = append(parts, p.String)
		}
	}
	return strings.Join(parts, " ")
}

func (s *service) isActive(session *rbac.ActAsSession) bool { return !session.Expired(s.now()) }

// refusal says why the actor may not act as the target.
type refusal int

const (
	allowed refusal = iota
	// refusedRank is the rank, Division, status, or self rule of BR4, BR5 (403).
	refusedRank
	// refusedCompany is the company scope of user BR5: the target is not visible to the actor (404).
	refusedCompany
)

// eligible is BR4, BR5: the actor may act as the target. The company scope comes first, so a target outside it
// answers as a missing account whatever its rank (user BR2, BR5); a second query runs only for a refusal.
func (s *service) eligible(ctx context.Context, actorID, targetID string) (refusal, error) {
	q := dbstore.New(s.pool)
	actor, err := rbac.ReadActAsActor(ctx, q, actorID)
	if err != nil || actor == nil {
		return refusedRank, err
	}
	target, err := rbac.FindActAsTarget(ctx, q, *actor, targetID)
	if err != nil {
		return refusedRank, err
	}
	if target != nil {
		return allowed, nil
	}
	inScope, err := rbac.TargetInCompanyScope(ctx, q, *actor, targetID)
	if err != nil {
		return refusedRank, err
	}
	if !inScope {
		return refusedCompany, nil
	}
	return refusedRank, nil
}

// actAsStarted is the answer of start and resume.
type actAsStarted struct {
	Session contract.ResponseActAsSession
	// ReplacedTargetEmail names the session that a start replaced, once, for its end entry (Q20).
	ReplacedTargetEmail string
	// ReplacedTargetAccountID and TargetAccountID give the companies that tag the end and the start entry (BR-L5).
	ReplacedTargetAccountID string
	TargetAccountID         string
	// Until is the end of the session as HH:MM, for the entry.
	Until string
}

// issue builds the answer: the act-as token ends with the session (BR9). authIssuedAt is the issue time of the
// token that authenticated the request, so an account revocation after that token also ends the act-as token
// (r4-f1-F3, L168). The permission keys stay empty: authenticate reads the target's keys from the database (BR6).
func (s *service) issue(actor actAsActor, session *rbac.ActAsSession, target store.GetActAsTargetRow, authIssuedAt *time.Time) (contract.ResponseActAsSession, error) {
	expiresAt, err := time.Parse(time.RFC3339, session.ExpiresAt)
	if err != nil {
		return contract.ResponseActAsSession{}, fmt.Errorf("me: read session expiry: %w", err)
	}
	startedAt, err := time.Parse(time.RFC3339, session.StartedAt)
	if err != nil {
		return contract.ResponseActAsSession{}, fmt.Errorf("me: read session start: %w", err)
	}
	opts := platformauth.IssueOptions{ExpiresAt: expiresAt}
	if authIssuedAt != nil {
		opts.IssuedAt = *authIssuedAt
	}
	token, err := s.tokens.EncryptAccess(platformauth.AccessClaims{
		Sub: target.ID, Role: target.RoleSlug, Perms: []string{}, Email: target.Email,
		Act: &platformauth.ActClaim{Sub: actor.ID, Email: actor.Email, SID: session.SID},
	}, opts)
	if err != nil {
		return contract.ResponseActAsSession{}, err
	}
	var out contract.ResponseActAsSession
	out.Tokens.AccessToken = token
	out.Tokens.AccessTokenExpiresIn = max(1, int(expiresAt.Sub(s.now())/time.Second))
	out.StartedAt = jsontime.Time(startedAt)
	out.ExpiresAt = jsontime.Time(expiresAt)
	out.Target = contract.ActAsTargetIdentity{Id: target.ID, Email: target.Email, Name: displayName(target.FirstName, target.LastName)}
	return out, nil
}

// actAsStatus: whether the caller may start, and the active session. An act-as token reads the session of its actor.
func (s *service) actAsStatus(ctx context.Context, user platformauth.User) (contract.ResponseActAsStatus, error) {
	actorID := actorOf(user).ID
	actor, err := rbac.ReadActAsActor(ctx, dbstore.New(s.pool), actorID)
	if err != nil {
		return contract.ResponseActAsStatus{}, err
	}
	session, err := s.actAs.Read(ctx, actorID)
	if err != nil {
		return contract.ResponseActAsStatus{}, err
	}
	out := contract.ResponseActAsStatus{CanStart: actor != nil && actor.CanStart()}
	if session == nil || !s.isActive(session) {
		return out, nil
	}
	target, err := s.q().GetActAsTarget(ctx, session.TargetAccountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return contract.ResponseActAsStatus{}, fmt.Errorf("me: read act-as target: %w", err)
	}
	startedAt, _ := time.Parse(time.RFC3339, session.StartedAt)
	expiresAt, _ := time.Parse(time.RFC3339, session.ExpiresAt)
	alloc(&out.Session)
	out.Session.Target = contract.ActAsTargetIdentity{Id: target.ID, Email: target.Email, Name: displayName(target.FirstName, target.LastName)}
	out.Session.StartedAt = jsontime.Time(startedAt)
	out.Session.ExpiresAt = jsontime.Time(expiresAt)
	return out, nil
}

// escapeLike escapes % _ and \ so a search term is literal text in ILIKE.
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// actAsTargets pages the accounts the actor may act as: one query with the eligibility condition in `where`
// (D09, BR13). An actor that may act as nobody gets an empty page.
func (s *service) actAsTargets(ctx context.Context, actorID, search string, page, take int) (contract.ResponseActAsTargetList, error) {
	out := contract.ResponseActAsTargetList{Items: []contract.ResponseActAsTarget{}, Page: page, Take: take, Query: contract.QueryEcho{"page": page, "take": take}}
	if search != "" {
		out.Query["search"] = search
	}
	actor, err := rbac.ReadActAsActor(ctx, dbstore.New(s.pool), actorID)
	if err != nil {
		return out, err
	}
	if actor == nil || (!actor.IsSystem && (actor.Rank == nil || len(actor.CoveredDivisionIDs) == 0)) {
		return out, nil
	}
	divisions := actor.CoveredDivisionIDs
	if divisions == nil {
		divisions = []string{}
	}
	var rank pgtype.Int4
	if actor.Rank != nil {
		rank = pgtype.Int4{Int32: *actor.Rank, Valid: true}
	}
	var like pgtype.Text
	if search != "" {
		like = textOf(escapeLike(search))
	}
	scopeAll, companyIDs := actor.CompanyParams()
	rows, err := s.q().ListActAsTargets(ctx, store.ListActAsTargetsParams{
		ActorID: actorID, ActorIsSystem: actor.IsSystem, DivisionIds: divisions, ActorRank: rank, Search: like,
		ScopeAll: scopeAll, CompanyIds: companyIDs,
		Skip: int32((page - 1) * take), Take: int32(take), //nolint:gosec // the handler calls httpx.CheckListWindow: page × take is at most 10 000
	})
	if err != nil {
		return out, fmt.Errorf("me: list act-as targets: %w", err)
	}
	total, err := s.q().CountActAsTargets(ctx, store.CountActAsTargetsParams{
		ActorID: actorID, ActorIsSystem: actor.IsSystem, DivisionIds: divisions, ActorRank: rank, Search: like,
		ScopeAll: scopeAll, CompanyIds: companyIDs,
	})
	if err != nil {
		return out, fmt.Errorf("me: count act-as targets: %w", err)
	}
	for _, r := range rows {
		out.Items = append(out.Items, contract.ResponseActAsTarget{
			Id: r.ID, Email: r.Email, Name: displayName(r.FirstName, r.LastName),
			RoleName: r.DivisionName + roleNameSeparator + r.PositionName, DivisionName: r.DivisionName,
		})
	}
	out.Total = int(total)
	return out, nil
}

// startActAs is BR4, BR5. A start replaces the old session of the actor; ReplacedTargetEmail names it once (Q20).
func (s *service) startActAs(ctx context.Context, actor actAsActor, targetID string, authIssuedAt *time.Time) (actAsStarted, error) {
	target, err := s.q().GetActAsTarget(ctx, targetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return actAsStarted{}, notFound("Akun target tidak ditemukan")
	}
	if err != nil {
		return actAsStarted{}, fmt.Errorf("me: read act-as target: %w", err)
	}
	why, err := s.eligible(ctx, actor.ID, target.ID)
	if err != nil {
		return actAsStarted{}, err
	}
	switch why {
	case refusedCompany:
		return actAsStarted{}, notFound("Akun target tidak ditemukan")
	case refusedRank:
		return actAsStarted{}, notEligible()
	}
	session, replaced, err := s.actAs.Start(ctx, actor.ID, target.ID, s.now())
	if err != nil {
		return actAsStarted{}, err
	}
	res := actAsStarted{TargetAccountID: target.ID}
	if replaced != nil {
		res.ReplacedTargetEmail = s.accountEmail(ctx, replaced.TargetAccountID)
		res.ReplacedTargetAccountID = replaced.TargetAccountID
	}
	if res.Session, err = s.issue(actor, session, target, authIssuedAt); err != nil {
		return actAsStarted{}, err
	}
	res.Until = clock(time.Time(res.Session.ExpiresAt))
	return res, nil
}

// accountEmail names an account in an entry. A missing account is named by its id.
func (s *service) accountEmail(ctx context.Context, id string) string {
	email, err := s.q().GetAccountEmail(ctx, id)
	if err != nil {
		return id
	}
	return email
}

// resumeActAs issues a new token for the active session, after a reload (Q19). When the right is gone (BR10)
// the session ends: only the call whose compare-and-delete wins writes the end entry (BR11).
func (s *service) resumeActAs(ctx context.Context, actor actAsActor, authIssuedAt *time.Time) (actAsStarted, error) {
	session, err := s.actAs.Read(ctx, actor.ID)
	if err != nil {
		return actAsStarted{}, err
	}
	if session == nil || !s.isActive(session) {
		return actAsStarted{}, notFound("Tidak ada sesi act-as yang aktif")
	}
	target, err := s.q().GetActAsTarget(ctx, session.TargetAccountID)
	found := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return actAsStarted{}, fmt.Errorf("me: read act-as target: %w", err)
	}
	why := refusedRank
	if found {
		if why, err = s.eligible(ctx, actor.ID, target.ID); err != nil {
			return actAsStarted{}, err
		}
	}
	if why != allowed {
		targetEmail := session.TargetAccountID
		if found {
			targetEmail = target.Email
		}
		s.endLogged(ctx, actor, session, targetEmail, "tidak berhak lagi")
		if why == refusedCompany {
			return actAsStarted{}, notFound("Akun target tidak ditemukan")
		}
		return actAsStarted{}, notEligible()
	}
	res := actAsStarted{TargetAccountID: target.ID}
	if res.Session, err = s.issue(actor, session, target, authIssuedAt); err != nil {
		return actAsStarted{}, err
	}
	res.Until = clock(time.Time(res.Session.ExpiresAt))
	return res, nil
}

// endLogged ends the session and writes the end entry, once: the delete that wins writes it.
func (s *service) endLogged(ctx context.Context, actor actAsActor, session *rbac.ActAsSession, targetEmail, reason string) {
	ended, err := s.actAs.End(ctx, actor.ID, session.SID)
	if err != nil {
		s.log.ErrorContext(ctx, "act-as end did not complete", "error", err.Error())
		return
	}
	if !ended {
		return
	}
	if err := s.logForCompanies(ctx, actor, session.TargetAccountID, activity.Logout, endText(targetEmail, reason)); err != nil {
		s.log.ErrorContext(ctx, "act-as end entry was not written", "error", err.Error())
	}
}

func endText(targetEmail, reason string) string {
	text := "Selesai act-as sebagai " + targetEmail
	if reason != "" {
		text += " (" + reason + ")"
	}
	return text
}

// actAsEnd is the answer of an end.
type actAsEnd struct {
	Ended       bool
	TargetEmail string
	// TargetAccountID gives the companies that tag the end entry (BR-L5).
	TargetAccountID string
	// Reason is "waktu habis" when the session had run out, else "".
	Reason string
}

// endActAs ends the session of the actor. Without a key (never started, ended, or past the cleanup TTL) it answers
// Ended false and the caller writes no entry (Q21). With a sid it ends only that session: an act-as token ends the
// session of its own sid, and the own token (sid "") ends the current one. Only the call that deletes the key
// reports Ended.
func (s *service) endActAs(ctx context.Context, actorID, sid string) (actAsEnd, error) {
	session, err := s.actAs.Read(ctx, actorID)
	if err != nil || session == nil {
		return actAsEnd{}, err
	}
	if sid != "" && session.SID != sid {
		return actAsEnd{}, nil
	}
	ended, err := s.actAs.End(ctx, actorID, session.SID)
	if err != nil || !ended {
		return actAsEnd{}, err
	}
	res := actAsEnd{Ended: true, TargetEmail: s.accountEmail(ctx, session.TargetAccountID), TargetAccountID: session.TargetAccountID}
	if !s.isActive(session) {
		res.Reason = reasonExpired
	}
	return res, nil
}

func (h *handler) actAsStatus(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	out, err := h.svc.actAsStatus(r.Context(), user)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) actAsTargets(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	page, take := pagingValue(r, "page", 1), pagingValue(r, "take", defaultActAsTake)
	if err := httpx.CheckListWindow(page, take); err != nil {
		return err
	}
	out, err := h.svc.actAsTargets(r.Context(), user.ID, strings.TrimSpace(r.URL.Query().Get("search")), page, take)
	if err != nil {
		return err
	}
	httpx.WriteSuccess(w, http.StatusOK, out)
	return nil
}

func (h *handler) actAsStart(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	var in contract.RequestActAsSessionStart
	if err := decodeBody(r, &in); err != nil {
		return err
	}
	actor := actorOf(user)
	res, err := h.svc.startActAs(r.Context(), actor, in.TargetAccountId, user.IssuedAt)
	if err != nil {
		return err
	}
	if res.ReplacedTargetEmail != "" {
		h.svc.logFor(r.Context(), actor, res.ReplacedTargetAccountID, activity.Logout, endText(res.ReplacedTargetEmail, "diganti"))
	}
	h.svc.logFor(r.Context(), actor, res.TargetAccountID, activity.Login, "Mulai act-as sebagai "+res.Session.Target.Email+" sampai "+res.Until)
	httpx.WriteSuccess(w, http.StatusCreated, res.Session)
	return nil
}

func (h *handler) actAsResume(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	actor := actorOf(user)
	res, err := h.svc.resumeActAs(r.Context(), actor, user.IssuedAt)
	if err != nil {
		return err
	}
	// A resume issues a new act-as token, so it is logged (every write has an entry).
	h.svc.logFor(r.Context(), actor, res.TargetAccountID, activity.Login, "Lanjut act-as sebagai "+res.Session.Target.Email+" sampai "+res.Until)
	httpx.WriteSuccess(w, http.StatusOK, res.Session)
	return nil
}

func (h *handler) actAsEnd(w http.ResponseWriter, r *http.Request) error {
	user, err := middleware.UserFromRequest(r)
	if err != nil {
		return err
	}
	actor := actorOf(user)
	sid := ""
	if user.Act != nil {
		sid = user.Act.SID
	}
	res, err := h.svc.endActAs(r.Context(), actor.ID, sid)
	if err != nil {
		return err
	}
	if res.Ended {
		h.svc.logFor(r.Context(), actor, res.TargetAccountID, activity.Logout, endText(res.TargetEmail, res.Reason))
	}
	httpx.WriteSuccess(w, http.StatusOK, contract.ResponseActAsSessionEnd{Ended: res.Ended})
	return nil
}

// logFor writes an entry in the name of the real actor, with no act-as prefix, tagged with the companies of the
// target account (BR-L5, BR-L8). It is fail-safe.
func (s *service) logFor(ctx context.Context, actor actAsActor, targetAccountID, kind, description string) {
	if err := s.logForCompanies(ctx, actor, targetAccountID, kind, description); err != nil {
		s.log.ErrorContext(ctx, "failed to write activity log", "activity", kind, "error", err.Error())
	}
}

// logForCompanies writes one entry per company on the access list of the target; a target with an empty list
// gives one untagged entry. A failed read of the list writes the untagged entry (fail closed).
func (s *service) logForCompanies(ctx context.Context, actor actAsActor, targetAccountID, kind, description string) error {
	var companies []string
	if targetAccountID != "" {
		ids, err := s.q().ListAccountCompanyIds(ctx, targetAccountID)
		if err != nil {
			s.log.ErrorContext(ctx, "act-as entry companies were not read", "error", err.Error())
		} else {
			companies = ids
		}
	}
	return s.activity.LogAsTxCompanies(ctx, s.pool, actor.Email, "", companies, kind, description)
}
