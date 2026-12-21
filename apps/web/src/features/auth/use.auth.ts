// app/src/features/auth/use.auth.ts
// Hook split per frontend-dev-flow: READ / WRITE / ACTION / wrapper.
// useAuthDetail & useAuthTableState = N/A for auth.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom, useStore } from "jotai";
import { useNavigate } from "@tanstack/react-router";
import { ApiClientError } from "@/lib/api";
import { useActionActAs } from "@/features/me/act-as/use.act-as";
import * as authService from "./auth.service";
import { authQueries } from "./auth.queries";
import { postAuthSignal, removePersonalCaches } from "./auth.cross-tab";
import { assertRefreshForOwnAccount, dedupRefresh, enqueueCookieRequest, StaleRefreshSessionError } from "./auth.refresh-lock";
import { currentRefreshSessionKey, refreshSessionOf } from "./auth.refresh-session";
import {
  actAsTokenAtom,
  clearSessionAtom,
  currentUserAtom,
  effectiveTokenAtom,
  endActAsAtom,
  isActAsAtom,
  isAuthenticatedAtom,
  setSessionAtom,
  setTokensAtom,
} from "./auth.store";
import type {
  ResponseLoginDTO,
  RequestLoginDTO,
  ResponseLogoutDTO,
  ResponseRefreshDTO,
} from "./auth.schema";
import { AUTH_ME_KEY } from "./auth.queries";

/** READ — current user (/me), enabled when an access token exists. Reads the act-as token during act-as. */
export const useAuth = () => {
  const accessToken = useAtomValue(effectiveTokenAtom);
  return useQuery(authQueries.me(accessToken));
};

/** WRITE — login. */
export const useFormAuth = () => {
  const qc = useQueryClient();
  const store = useStore();

  const login = useMutation<ResponseLoginDTO, ApiClientError, RequestLoginDTO>({
    mutationKey: ["auth.login"],
    // Login changes the refresh cookie: it runs in the order of the tab, after any refresh or logout queued before it.
    // The new session is installed inside its queue entry, before the entry is released: the server has already swapped
    // the cookie, so no later entry (an automatic logout bound to the previous session) may run in the gap before the
    // session of this login exists in the store.
    mutationFn: (input) =>
      enqueueCookieRequest(async () => {
        const data = await authService.login(input);
        store.set(setSessionAtom, {
          user: data.user,
          tokens: {
            accessToken: data.accessToken,
            refreshToken: data.refreshToken,
            accessTokenExpiresIn: data.accessTokenExpiresIn,
            refreshTokenExpiresIn: data.refreshTokenExpiresIn,
          },
        });
        return data;
      }),
    onSuccess: (data) => {
      void qc.invalidateQueries({ queryKey: [AUTH_ME_KEY], type: "all" });
      // Drop any prior user's personal caches so a new login never sees stale data.
      removePersonalCaches(qc);
      // Other tabs of another account end their session (FS02: the message holds the opaque account id only).
      postAuthSignal(store, { type: "login", accountId: data.user.id });
    },
  });

  return { login };
};

/** ACTION — refresh + logout. */
export const useActionAuth = () => {
  const qc = useQueryClient();
  const clearSession = useSetAtom(clearSessionAtom);
  const navigate = useNavigate();
  const store = useStore();
  const { end: endActAs } = useActionActAs();

  const refreshMutation = useMutation<ResponseRefreshDTO, ApiClientError, { sessionKey: string }>({
    mutationKey: ["auth.refresh"],
    // Bound to the session that called it, not to whichever session is live later. The session identity is captured when
    // `mutate` is called and travels as the mutation variable: Query may wait (`onMutate`, a paused offline mutation) before
    // it runs this function, and the session can change in that gap. The variable is the plain generation number of the
    // session, never a token: the mutation cache keeps variables after the mutation, and must not keep a bearer credential.
    // The tokens are applied only to that session, in the same step as the last check of it. If it was replaced meanwhile,
    // the action ends with a stale error and touches nothing: it never starts a refresh for the new session and never clears
    // it. A failure clears the session only when it belongs to the caller's session still, and never for a rate limit (429),
    // which says nothing about it.
    mutationFn: async ({ sessionKey }) => {
      const session = refreshSessionOf(store, sessionKey);
      try {
        const tokens = await dedupRefresh(() => authService.refresh(), session);
        if (!session.isCurrent()) throw new StaleRefreshSessionError();
        assertRefreshForOwnAccount(store, tokens);
        store.set(setTokensAtom, tokens);
        return tokens;
      } catch (error) {
        const rateLimited = error instanceof ApiClientError && error.status === 429;
        if (!(error instanceof StaleRefreshSessionError) && !rateLimited && session.isCurrent()) {
          clearSession();
          void navigate({ to: "/login" });
        }
        throw error;
      }
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: [AUTH_ME_KEY], type: "all" });
    },
  });
  // The caller keeps the same `mutate()` and `mutateAsync()`; the session is captured here, at the call.
  const refresh = {
    ...refreshMutation,
    mutate: () => refreshMutation.mutate({ sessionKey: currentRefreshSessionKey(store) }),
    mutateAsync: () => refreshMutation.mutateAsync({ sessionKey: currentRefreshSessionKey(store) }),
  };

  const logout = useMutation<ResponseLogoutDTO, ApiClientError, void>({
    mutationKey: ["auth.logout"],
    // The whole logout, including the act-as end that comes first, is one entry of the cookie queue, taken before the
    // first await. A login or refresh made around it runs strictly before or after it, so a logout never revokes the
    // cookie of a login that came later, and the local session is cleared inside the entry, before the next one starts.
    mutationFn: () =>
      enqueueCookieRequest(async () => {
        try {
          // Logout during act-as ends the server session first (best effort). The act-as token is captured before it is
          // released and sent as the explicit Authorization of the DELETE: the transport never refreshes such a call, so it
          // cannot wait for a refresh that sits behind this very queue entry (an expired own token would deadlock it).
          if (store.get(isActAsAtom)) {
            const actAsToken = store.get(actAsTokenAtom) ?? undefined;
            store.set(endActAsAtom);
            await endActAs.mutateAsync(actAsToken).catch(() => undefined);
          }
          return await authService.logout();
        } finally {
          clearSession();
          qc.removeQueries({ queryKey: [AUTH_ME_KEY] });
          // Personal caches are user-scoped only by login/logout — clear them here too.
          removePersonalCaches(qc);
        }
      }),
    onSuccess: () => {
      // The cookie is revoked: other signed-in tabs end their session too (no token in the message, FS02).
      postAuthSignal(store, { type: "logout" });
    },
    onSettled: () => {
      // Only a tab that is still signed out goes to the login page; a login that was queued after the logout stays.
      if (!store.get(isAuthenticatedAtom)) void navigate({ to: "/login" });
    },
  });

  return { refresh, logout };
};

/** Wrapper — component-ready bundled state. */
export const useAuthQuery = () => {
  const me = useAuth();
  const userInStore = useAtomValue(currentUserAtom);
  const isAuthenticated = useAtomValue(isAuthenticatedAtom);

  return {
    user: me.data?.account ?? userInStore ?? null,
    isAuthenticated,
    isLoading: me.isLoading,
    isError: me.isError,
    error: me.error,
  };
};
