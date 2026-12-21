// app/src/features/auth/auth.queries.ts
import { queryOptions } from "@tanstack/react-query";
import * as authService from "./auth.service";

export const AUTH_ME_KEY = "auth.me";

export const authQueries = {
  /**
   * The account of the session cookie. No token is involved: the server function reads the session (BR4).
   * `actAsTargetId` reads the target of the open act-as session instead; it enters the key, so each target gets its own entry.
   */
  me: (actAsTargetId: string | null = null) =>
    queryOptions({
      queryKey: [AUTH_ME_KEY, actAsTargetId] as const,
      queryFn: () => (actAsTargetId ? authService.meOfActAs() : authService.me()),
      staleTime: 60_000,
      retry: false,
    }),
};
