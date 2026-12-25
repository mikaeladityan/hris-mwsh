import { skipToken, useQuery } from "@tanstack/react-query";
import { useSettingsScope } from "../settings-keys";
import { nameTidyQueries } from "./name-tidy.queries";

// ── READ ──────────────────────────────────────────────────────────────────────
// The save uses `useFormParameterVersion` of the parameter feature with the key `name_tidy.rules`: it is the
// `useForm*` hook with `<ResponseDTO, ApiClientError, RequestDTO>` behind the outcome layer, it invalidates the
// parameter roots, and it keeps one `idempotency_key` for "Kirim Ulang" (DS-M07).

/** The summary of the page. `enabled` is the `settings:read` check of the screen (FD10). */
export function useNameTidySummary(enabled = true) {
    const options = nameTidyQueries.summary(useSettingsScope());
    return useQuery({ ...options, queryFn: enabled ? options.queryFn : skipToken });
}
