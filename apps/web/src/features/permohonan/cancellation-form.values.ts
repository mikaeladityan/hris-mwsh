// The form of the cancellation sheet (permohonan ui.md → Own detail, Forms). Each future claim of the server is one choice,
// keyed `date|PART`. The server stores the chosen claims at submit (BR17), so the form sends only what the user chose.
// The bounds of the days and of the reason come from `@hris/shared` (one source, FF02).
import { RequestPermohonanCancellationSchema } from "@hris/shared/permohonan/decision.schema";
import { z } from "zod";
import type { PermohonanCancellationClaimDTO } from "@/lib/contract-types";
import type { PermohonanCancellationCommand } from "./use.permohonan";

// The shared schema also holds the key. The form has no key yet (the hook adds it), so a fixed valid one stands in.
const PLACEHOLDER_KEY = "00000000-0000-4000-8000-000000000000";
export const CANCELLATION_CHOICE_CHANGED_MESSAGE = "Pilihan tanggal berubah. Tinjau kembali tanggal yang dibatalkan.";

// The keys `date|PART` of the chosen claims. The field is named like the wire field, so a server issue on `days` lands here.
const FormShape = z.object({ days: z.array(z.string()), reason: z.string() });
export type CancellationFormValues = z.input<typeof FormShape>;

export const cancellationFormDefaults = (): CancellationFormValues => ({ days: [], reason: "" });

export const claimKey = (claim: Pick<PermohonanCancellationClaimDTO, "work_date" | "day_part">): string => `${claim.work_date}|${claim.day_part}`;

/**
 * The form schema for the claims on screen. A choice that is no longer a claim of the server (the list reloaded under the
 * user) is an error at `days`: the form never sends a part of the choice (BR17).
 */
export const cancellationFormSchemaFor = (claims: readonly PermohonanCancellationClaimDTO[]) =>
    FormShape.superRefine((values, ctx) => {
        const known = new Map(claims.map((claim) => [claimKey(claim), claim]));
        if (values.days.some((key) => !known.has(key))) {
            ctx.addIssue({ code: "custom", path: ["days"], message: CANCELLATION_CHOICE_CHANGED_MESSAGE });
            return;
        }
        const reason = values.reason.trim();
        const shared = RequestPermohonanCancellationSchema.safeParse({
            idempotency_key: PLACEHOLDER_KEY,
            days: claims.filter((claim) => values.days.includes(claimKey(claim))).map(({ work_date, day_part }) => ({ work_date, day_part })),
            ...(reason === "" ? {} : { reason }),
        });
        if (shared.success) return;
        const seen = new Set<string>();
        for (const issue of shared.error.issues) {
            const field = issue.path[0];
            if ((field !== "days" && field !== "reason") || seen.has(field)) continue;
            seen.add(field);
            ctx.addIssue({ code: "custom", path: [field], message: issue.message });
        }
    });

/** The command without its key. The days keep the order of the server list; an empty reason is a missing key. */
export function toCancellationCommand(values: CancellationFormValues, claims: readonly PermohonanCancellationClaimDTO[]): PermohonanCancellationCommand {
    const days = claims.filter((claim) => values.days.includes(claimKey(claim))).map(({ work_date, day_part }) => ({ work_date, day_part }));
    const reason = values.reason.trim();
    return { days, ...(reason === "" ? {} : { reason }) };
}
