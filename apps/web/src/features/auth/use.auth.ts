// app/src/features/auth/use.auth.ts
// Hook split per frontend-dev-flow: READ / WRITE / ACTION / wrapper.
// useAuthDetail & useAuthTableState = N/A for auth.
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAtomValue, useSetAtom, useStore } from "jotai";
import { useNavigate } from "@tanstack/react-router";
import { ApiClientError } from "@/lib/api";
import * as authService from "./auth.service";
import { authQueries, AUTH_ME_KEY } from "./auth.queries";
import { postAuthSignal, removePersonalCaches } from "./auth.cross-tab";
import { useActionActAs } from "@/features/me/act-as/use.act-as";
import {
  actAsTokenAtom,
  clearSessionAtom,
  currentUserAtom,
  endActAsAtom,
  isActAsAtom,
  isAuthenticatedAtom,
  setSessionAtom,
} from "./auth.store";
import type { ResponseLoginDTO, RequestLoginDTO, ResponseLogoutDTO } from "./auth.schema";

/** READ — current user (/me) from the session cookie. During act-as (legacy until T20) it reads the target. */
export const useAuth = () => {
  const actAsToken = useAtomValue(actAsTokenAtom);
  return useQuery(authQueries.me(actAsToken));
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
      void qc.invalidateQueries({ queryKey: [AUTH_ME_KEY], type: "all" });
      // Drop any prior user's personal caches so a new login never sees stale data.
      removePersonalCaches(qc);
      // Other tabs of another account end their session (FS02: the message holds the opaque account id only).
      postAuthSignal(store, { type: "login", accountId: data.user.id });
    },
  });

  return { login };
};

/** ACTION — logout. */
export const useActionAuth = () => {
  const qc = useQueryClient();
  const clearSession = useSetAtom(clearSessionAtom);
  const navigate = useNavigate();
  const store = useStore();
  const { end: endActAs } = useActionActAs();

  const logout = useMutation<ResponseLogoutDTO, ApiClientError, void>({
    mutationKey: ["auth.logout"],
    // The server revokes the refresh family, deletes the session, and clears the cookie (ADR 0033 §7). The tab clears
    // its own state in every case: a copied cookie has no session left after the server step (BR8).
    mutationFn: async () => {
      try {
        // Logout during act-as ends the act-as session first (best effort; legacy until T20 moves act-as to the BFF).
        // The act-as token is captured before it is released and sent as the explicit Authorization of the DELETE:
        // it needs no own token and no refresh.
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
