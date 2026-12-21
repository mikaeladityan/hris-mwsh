import { skipToken, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { ApiClientError } from "@/lib/api-error";
import { notificationAtom } from "@/shared/store";
import type { RequestActAsGrantDTO, ResponseActAsGrantDTO } from "@hris/shared/user/act-as-grant.schema";
import { ACT_AS_GRANT_KEY, actAsGrantQueries } from "./act-as-grant.queries";
import * as grantService from "./act-as-grant.service";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";

// READ — gated with skipToken until the dialog has an account id. A 404 means "no grant": no retry.
export function useActAsGrant(accountId: string | undefined) {
    const options = actAsGrantQueries.detail(accountId ?? "");
    return useQuery({
        queryKey: options.queryKey,
        queryFn: accountId ? options.queryFn : skipToken,
        retry: (failureCount, error) => !(error instanceof ApiClientError && error.status === 404) && failureCount < 2,
    });
}

// The grant badge and `can_act_as` live in the user list, so a change refreshes it too.
function useInvalidateGrantViews() {
    const qc = useQueryClient();
    return () =>
        Promise.all([
            qc.invalidateQueries({ queryKey: [ACT_AS_GRANT_KEY], type: "all" }),
            qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" }),
        ]);
}

// WRITE
export function useFormActAsGrant(accountId: string) {
    const setNotif = useSetAtom(notificationAtom);
    const invalidate = useInvalidateGrantViews();

    const save = useMutation<ResponseActAsGrantDTO, ApiClientError, RequestActAsGrantDTO>({
        mutationKey: [ACT_AS_GRANT_KEY, "save"],
        mutationFn: (body) => grantService.save(accountId, body),
        onSuccess: () => {
            setNotif({ title: "Atur act-as", message: "Hak act-as disimpan" });
            void invalidate();
        },
    });
    return { save };
}

// ACTION
export function useActionActAsGrant(accountId: string) {
    const setNotif = useSetAtom(notificationAtom);
    const invalidate = useInvalidateGrantViews();

    const revoke = useMutation<void, ApiClientError, void>({
        mutationKey: [ACT_AS_GRANT_KEY, "revoke"],
        mutationFn: () => grantService.revoke(accountId),
        onSuccess: () => {
            setNotif({ title: "Atur act-as", message: "Hak act-as dicabut" });
            void invalidate();
        },
    });
    return { revoke };
}
