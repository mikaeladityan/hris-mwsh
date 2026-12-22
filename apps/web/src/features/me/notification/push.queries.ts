import { queryOptions, skipToken, type QueryClient } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePushSubscriptionDTO } from "@/lib/contract-types";
import { hashEndpoint } from "./push-browser";
import { browserPort, runPushSync } from "./push-sync";
import * as pushService from "./push.service";

export const PUSH_KEY = "me.push";

/** Root of the shell sync. It is not under `PUSH_KEY`: a register or remove invalidates `PUSH_KEY` and must not rerun the sync. */
export const PUSH_SYNC_KEY = "me.push.sync";

// The config changes only with the environment or a Settings change: five minutes. The status of this browser is
// checked on every popover open: thirty seconds, like the list of the popover (ui.md → List loading mode).
const CONFIG_STALE_TIME = 300_000;
const STATUS_STALE_TIME = 30_000;

export const pushQueries = {
    config: () =>
        queryOptions({
            queryKey: [PUSH_KEY, "config"],
            queryFn: () => pushService.config(),
            staleTime: CONFIG_STALE_TIME,
        }),
    /** `null` means this browser has no row (the API answers 404): the state `off`, not an error. */
    status: (endpointHash: string | null) =>
        queryOptions({
            queryKey: [PUSH_KEY, "status", endpointHash],
            queryFn:
                endpointHash === null
                    ? skipToken
                    : async (): Promise<ResponsePushSubscriptionDTO | null> => {
                          try {
                              return await pushService.status(endpointHash);
                          } catch (error) {
                              if (error instanceof ApiClientError && error.status === 404) return null;
                              throw error;
                          }
                      },
            staleTime: STATUS_STALE_TIME,
        }),
};

export const pushSyncQueries = {
    /** The shell-load steps (N6). `null` blocks the run: no support, no permission, act-as, or no signed-in account. */
    sync: (input: { accountId: string; queryClient: QueryClient } | null) =>
        queryOptions({
            queryKey: [PUSH_SYNC_KEY, input?.accountId ?? null],
            queryFn:
                input === null
                    ? skipToken
                    : () =>
                          runPushSync({
                              accountId: input.accountId,
                              port: browserPort(),
                              config: () => input.queryClient.fetchQuery(pushQueries.config()),
                              status: pushService.status,
                              register: pushService.register,
                          }),
            // Once per page load: the cache of the page lives as long as the page.
            staleTime: Infinity,
            retry: false,
        }),
    /** The endpoint hash of the browser subscription, or `null` when this browser has none. */
    browser: (enabled: boolean) =>
        queryOptions({
            queryKey: [PUSH_KEY, "browser"],
            // A local read of the browser: always fresh when the control mounts.
            staleTime: 0,
            queryFn: enabled
                ? async (): Promise<string | null> => {
                      const subscription = await browserPort().currentSubscription();
                      return subscription ? hashEndpoint(subscription.endpoint) : null;
                  }
                : skipToken,
        }),
};
