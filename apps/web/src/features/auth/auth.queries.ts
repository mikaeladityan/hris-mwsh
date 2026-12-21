// app/src/features/auth/auth.queries.ts
import { queryOptions } from "@tanstack/react-query";
import * as authService from "./auth.service";

export const AUTH_ME_KEY = "auth.me";

export const authQueries = {
  /**
   * The account of the session cookie. No token is involved: the server function reads the session (BR4).
   * `actAsToken` is legacy until T20 moves act-as to the BFF: it reads the target's `/me` with the act-as token,
   * and only its last characters enter the key, so each act-as session gets its own entry.
   */
  me: (actAsToken: string | null = null) =>
    queryOptions({
      queryKey: [AUTH_ME_KEY, actAsToken?.slice(-12) ?? null] as const,
      queryFn: () => (actAsToken ? authService.meWithActAsToken(actAsToken) : authService.me()),
      staleTime: 60_000,
      retry: false,
    }),
};
