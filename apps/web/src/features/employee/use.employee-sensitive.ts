import { useCallback, useEffect } from "react";
import { useMutation } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeSensitiveDTO } from "@/lib/contract-types";
import { errorAtom } from "@/shared/store";
import * as employeeService from "./employee.service";

/** The revealed values stay in memory this long (employee/ui.md → Tampilkan Data Sensitif). */
export const SENSITIVE_VISIBLE_MS = 60_000;

/**
 * The reveal of the NIK and the addresses (BR44). A mutation, not a query: each call is one audited read, and no cache
 * entry, URL, or storage holds the values. The values hide after 60 seconds, when the tab hides, and when the page
 * unmounts (the mutation state lives in this hook only).
 */
export function useActionEmployeeSensitive(id: string) {
    const setErr = useSetAtom(errorAtom);
    const reveal = useMutation<ResponseEmployeeSensitiveDTO, ApiClientError, void>({
        mutationFn: () => employeeService.sensitive(id),
        gcTime: 0,
        // A 403 or a 404 has no field: the API message shows in the error channel.
        onError: (err) => setErr({ message: err.message }),
    });
    const { data, reset, isSuccess } = reveal;
    const hide = useCallback(() => reset(), [reset]);

    useEffect(() => {
        if (!isSuccess) return;
        const timer = window.setTimeout(hide, SENSITIVE_VISIBLE_MS);
        const onVisibility = () => {
            if (document.visibilityState === "hidden") hide();
        };
        document.addEventListener("visibilitychange", onVisibility);
        return () => {
            window.clearTimeout(timer);
            document.removeEventListener("visibilitychange", onVisibility);
        };
    }, [isSuccess, hide]);

    return { values: data, reveal, hide };
}
