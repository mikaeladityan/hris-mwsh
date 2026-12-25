// app/src/features/auth/use.auth.ts
// Hook split per frontend-dev-flow: READ / WRITE / ACTION / wrapper.
// useAuthDetail & useAuthTableState = N/A for auth.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom, useStore } from "jotai";
import { useNavigate } from "@tanstack/react-router";
import type { ApiClientError } from "@/lib/api-error";
import { clearOriginCaches } from "@/lib/clear-origin-caches";
import { dropPushSubscription } from "@/features/me/notification/push-browser";
import * as authService from "./auth.service";
import { authQueries, AUTH_ME_KEY } from "./auth.queries";
import { postAuthSignal, removePersonalCaches } from "./auth.cross-tab";
import {
  actAsSessionAtom,
  clearSessionAtom,
  currentUserAtom,
  isAuthenticatedAtom,
  setSessionAtom,
} from "./auth.store";
import type {
  RequestAuthLinkRedeemDTO,
  RequestLoginDTO,
  ResponseAuthLinkRedeemDTO,
  ResponseLoginDTO,
  ResponseLogoutDTO,
} from "./auth.schema";

/** READ — current user (/me) from the session cookie. During act-as it reads the target. */
export const useAuth = () => {
  const actAsTargetId = useAtomValue(actAsSessionAtom)?.target.id ?? null;
  return useQuery(authQueries.me(actAsTargetId));
};

/** WRITE — login. The server sets the session cookie; the answer holds the user and no token (BR2). */
export const useFormAuth = () => {
  const qc = useQueryClient();
  const store = useStore();

  const login = useMutation<ResponseLoginDTO, ApiClientError, RequestLoginDTO>({
    mutationKey: ["auth.login"],
    mutationFn: async (input) => {
      const data = await authService.login(input);
      store.set(setSessionAtom, { user: data.user });
      return data;
    },
    onSuccess: (data) => {
      // Remove, do not invalidate: the entry that the server render left has no `queryFn`, so a refetch of it fails.
      // The guard of the next navigation reads `/me` again (`resolveShell`).
      qc.removeQueries({ queryKey: [AUTH_ME_KEY] });
      // Drop any prior user's personal caches so a new login never sees stale data.
      removePersonalCaches(qc);
      // Other tabs of another account end their session (FS02: the message holds the opaque account id only).
      postAuthSignal(store, { type: "login", accountId: data.user.id });
    },
  });

  return { login };
};

/**
 * WRITE — set a password with an account link (AA-BR7). Public: no session, no cache change. The variables hold the
 * token and the password, so `gcTime: 0` drops the mutation the moment the page stops observing it. No retry: a second
 * send is the user's choice after an unknown outcome (AA-AC32).
 */
export const useFormAuthLinkRedeem = () =>
  useMutation<ResponseAuthLinkRedeemDTO, ApiClientError, RequestAuthLinkRedeemDTO>({
    mutationKey: ["auth.link-redeem"],
    mutationFn: (input) => authService.redeemLink(input),
    gcTime: 0,
    retry: false,
  });

/** ACTION — logout. */
export const useActionAuth = () => {
  const qc = useQueryClient();
  const clearSession = useSetAtom(clearSessionAtom);
  const navigate = useNavigate();
  const store = useStore();

  const logout = useMutation<ResponseLogoutDTO, ApiClientError, void>({
    mutationKey: ["auth.logout"],
    // The server revokes the refresh family, deletes the session, and clears the cookie (ADR 0033 §7). The tab clears
    // its own state in every case: a copied cookie has no session left after the server step (BR8).
    mutationFn: async () => {
      try {
        // The browser drops its push subscription first (BR40). A failure of this step never blocks the logout.
        const pushEndpointHash = await dropPushSubscription().catch(() => undefined);
        // A logout during act-as also ends the act-as session: the BFF holds its token and ends it before the logout.
        return await authService.logout(pushEndpointHash);
      } finally {
        clearSession();
        qc.removeQueries({ queryKey: [AUTH_ME_KEY] });
        // Personal caches are user-scoped only by login/logout — clear them here too.
        removePersonalCaches(qc);
        // Cache Storage of the origin too (attendance BR49). Best effort: it never blocks the logout.
        await clearOriginCaches();
      }
    },
    onSuccess: () => {
      // The session is deleted: other signed-in tabs end their session too (no token in the message, FS02).
      postAuthSignal(store, { type: "logout" });
    },
    onSettled: () => {
      // Only a tab that is still signed out goes to the login page; a login that was queued after the logout stays.
      if (!store.get(isAuthenticatedAtom)) void navigate({ to: "/login" });
    },
  });

  return { logout };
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
