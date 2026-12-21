// app/src/features/auth/auth.queries.ts
import { queryOptions } from "@tanstack/react-query";
import * as authService from "./auth.service";

export const AUTH_ME_KEY = "auth.me";

export const authQueries = {
  /** Current user. Token suffix in the key → each rotation gets a fresh cache entry. */
  me: (accessToken: string | null) =>
    queryOptions({
      queryKey: [AUTH_ME_KEY, accessToken?.slice(-12) ?? null] as const,
      queryFn: () => authService.me(accessToken!),
      enabled: !!accessToken,
      staleTime: 60_000,
      retry: false,
    }),
};
