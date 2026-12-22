// app/src/features/auth/auth.store.ts
import { atom, type Getter } from "jotai";
import { SUPER_ADMIN_ROLES, WILDCARD_PERMISSION } from "@/shared/permissions";
import type { ResponseActAsStatusDTO } from "@/lib/contract-types";
import type { AuthUser } from "./auth.schema";

export const currentUserAtom = atom<AuthUser | null>(null);

// The browser holds no token (ADR 0033 §11, BR2, AC3): a signed-in tab is a tab with a user. The access token, the
// refresh token, and the act-as token stay in the Redis session of the BFF.
export const isAuthenticatedAtom = atom((get) => !!get(currentUserAtom));

// Act-as (ADR 0007, ADR 0033 §3). The server holds the act-as token; the tab holds only the session facts (the target and
// the dates). While the session is set, `currentUserAtom` holds the target, so <Can>, the sidebar, and route guards
// use the target's permissions (BR6). The own user waits in `actAsOwnUserAtom`.
export type ActAsSessionState = NonNullable<ResponseActAsStatusDTO["session"]>;

export const actAsSessionAtom = atom<ActAsSessionState | null>(null);
export const actAsOwnUserAtom = atom<AuthUser | null>(null);
/** Set when an act-as session ends in the web app; the shell reads it to clear the cache and notify. */
export const actAsEndedAtom = atom<{ at: number } | null>(null);
/** True once the reload resume check ran for this session (Q19), so an end never resumes again. */
export const actAsResumeDoneAtom = atom(false);

/**
 * `can_start` of `GET /me/act-as` for the own session, or null while unknown. The sidebar and the
 * `/user` guard read it (BR13, UX only); the shell keeps it current (`useActAsLifecycle`).
 */
export const actAsCanStartAtom = atom<boolean | null>(null);

/** Rises on every end and on logout. A start or resume that began under an older value is stale. */
export const actAsGenerationAtom = atom(0);

/** Id of the account this tab is signed in as: the own user during act-as, else the current user. Null before sign-in. */
export const ownAccountIdAtom = atom((get) =>
  get(actAsSessionAtom) ? (get(actAsOwnUserAtom)?.id ?? null) : (get(currentUserAtom)?.id ?? null),
);

export const isActAsAtom = atom((get) => !!get(actAsSessionAtom));

/** Permission keys held by the current user (empty when unauthenticated). */
export const permissionsAtom = atom((get) => get(currentUserAtom)?.permissions ?? []);

/** True when the user bypasses every permission check (system position, wildcard perm, or super-admin role). */
export function isSuperAdminUser(user: AuthUser | null): boolean {
  if (!user) return false;
  return (
    user.is_system === true ||
    (user.permissions ?? []).includes(WILDCARD_PERMISSION) ||
    SUPER_ADMIN_ROLES.includes(user.role)
  );
}

export const isSuperAdminAtom = atom((get) => isSuperAdminUser(get(currentUserAtom)));

/** A copy of the user without the `/me` feature flags: the flag is `false` until a `/me` answer sets it again. */
const withoutFeatures = (user: AuthUser | null): AuthUser | null => {
  if (!user) return null;
  const copy = { ...user };
  delete copy.features;
  return copy;
};

/**
 * Order of the `/me` requests (N6). `meRequestSeqAtom` is the number of the latest request that started (it only rises, so a
 * number never repeats across sessions). `meAppliedSeqAtom` is the number of the last answer that was applied.
 */
const meRequestSeqAtom = atom(0);
const meAppliedSeqAtom = atom(0);

/** What a `/me` request keeps from its start: its number and the session it asked for. */
export type MeTicket = { seq: number; generation: number };

/** Numbers a `/me` request. Call it in the same step as the request starts. */
export const startMeRequestAtom = atom(null, (get, set): MeTicket => {
  const seq = get(meRequestSeqAtom) + 1;
  set(meRequestSeqAtom, seq);
  return { seq, generation: get(actAsGenerationAtom) };
});

/** A `/me` answer, success or failure, counts only for its own session and only when no newer answer was applied (N6). */
const isMeTicketCurrent = (get: Getter, ticket: MeTicket): boolean =>
  ticket.generation === get(actAsGenerationAtom) && ticket.seq > get(meAppliedSeqAtom);

/**
 * Ends the session state after a `/me` 401 and returns whether it did. A late 401 of a replaced session or of an
 * older request is dropped, like a late success: it must not clear the session of a newer sign-in.
 */
export const applyMeUnauthorizedAtom = atom(null, (get, set, payload: { ticket: MeTicket }): boolean => {
  if (!isMeTicketCurrent(get, payload.ticket)) return false;
  set(clearSessionAtom);
  return true;
});

/**
 * Applies a `/me` answer to the current user and returns whether it was applied. The answer is dropped when its session was
 * replaced meanwhile, and when a newer answer was applied already.
 * `replaceUser` hydrates the whole user (the shell bootstrap); otherwise only `features` change (a refetch).
 */
export const applyMeAnswerAtom = atom(
  null,
  (get, set, payload: { ticket: MeTicket; account: AuthUser; replaceUser: boolean }): boolean => {
    const { ticket, account, replaceUser } = payload;
    if (!isMeTicketCurrent(get, ticket)) return false;
    set(meAppliedSeqAtom, ticket.seq);
    const current = get(currentUserAtom);
    set(currentUserAtom, replaceUser || !current ? account : { ...current, features: account.features });
    return true;
  },
);

/** Set the session after sign-in. The answer holds the user and no token (BR2). */
export const setSessionAtom = atom(
  null,
  (get, set, payload: { user: AuthUser }) => {
    // A new login starts a new session: the generation moves, so a request of the previous session is stale.
    set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
    // The act-as state of the previous session ends with it, in the same update that installs the new session.
    set(actAsSessionAtom, null);
    set(actAsOwnUserAtom, null);
    set(actAsResumeDoneAtom, false);
    set(actAsCanStartAtom, null);
    // The login payload carries no feature flags: the flag stays false until /me answers.
    set(currentUserAtom, withoutFeatures(payload.user));
  },
);

/** Start (or resume) act-as: show the target's user and keep the own user for the restore. */
export const beginActAsAtom = atom(
  null,
  (get, set, payload: { user: AuthUser; session: ActAsSessionState }) => {
    // Starting an act-as session is a change of session identity (login, logout and act-as end move it too): the generation
    // moves, so a request or a decision of the previous session is stale.
    set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
    set(actAsOwnUserAtom, get(actAsOwnUserAtom) ?? get(currentUserAtom));
    set(actAsSessionAtom, payload.session);
    set(currentUserAtom, payload.user);
  },
);

/** End act-as in the web app: drop the session facts and restore the own user. Does nothing without a session. */
export const endActAsAtom = atom(null, (get, set) => {
  if (!get(actAsSessionAtom)) return;
  set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
  // The own flag may be older than the mode now: it is false until the shell reads /me for the own account again.
  set(currentUserAtom, withoutFeatures(get(actAsOwnUserAtom)));
  set(actAsSessionAtom, null);
  set(actAsOwnUserAtom, null);
  set(actAsEndedAtom, { at: Date.now() });
});

/** The API answered 403 `PASSWORD_CHANGE_REQUIRED`: remember the flag in the tab. The session stays. */
export const markPasswordChangeRequiredAtom = atom(null, (get, set) => {
  const user = get(currentUserAtom);
  if (user) set(currentUserAtom, { ...user, must_change_password: true });
});

/** Clear all session state — post-logout / failed 401 retry. */
export const clearSessionAtom = atom(null, (get, set) => {
  set(actAsGenerationAtom, get(actAsGenerationAtom) + 1);
  set(currentUserAtom, null);
  set(actAsSessionAtom, null);
  set(actAsOwnUserAtom, null);
  set(actAsResumeDoneAtom, false);
  set(actAsCanStartAtom, null);
});
