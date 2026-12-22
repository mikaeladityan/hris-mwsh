import { queryOptions, skipToken } from "@tanstack/react-query";
import { ApiClientError } from "@/lib/api-error";
import type { ResponsePushSubscriptionDTO } from "@/lib/contract-types";
import * as pushService from "./push.service";

export const PUSH_KEY = "me.push";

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
