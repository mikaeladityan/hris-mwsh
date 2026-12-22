import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ApiClientError } from "@/lib/api-error";
import type {
    RequestPushSubscriptionDTO,
    ResponsePushSubscriptionDeletedDTO,
    ResponsePushSubscriptionDTO,
} from "@/lib/contract-types";
import * as pushService from "./push.service";
import { PUSH_KEY, pushQueries } from "./push.queries";

/** READ: `enabled` and the VAPID public key. */
export function usePushConfig() {
    return useQuery(pushQueries.config());
}

/** READ: this browser's row. `null` hash blocks the query until the browser subscription is known. */
export function usePushStatus(endpointHash: string | null) {
    return useQuery(pushQueries.status(endpointHash));
}

/** WRITE: register or refresh the subscription of this browser (upsert). The component maps the error to a toast. */
export function useFormPushRegister() {
    const queryClient = useQueryClient();

    return useMutation<ResponsePushSubscriptionDTO, ApiClientError, RequestPushSubscriptionDTO>({
        mutationFn: (body) => pushService.register(body),
        onSuccess: () => queryClient.invalidateQueries({ queryKey: [PUSH_KEY], type: "all" }),
    });
}

/** ACTION: remove the row of this browser by its endpoint hash. */
export function useActionPushRemove() {
    const queryClient = useQueryClient();

    return useMutation<ResponsePushSubscriptionDeletedDTO, ApiClientError, string>({
        mutationFn: (endpointHash) => pushService.remove(endpointHash),
        onSuccess: () => queryClient.invalidateQueries({ queryKey: [PUSH_KEY], type: "all" }),
    });
}
