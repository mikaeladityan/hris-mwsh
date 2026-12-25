// The form of the cancellation sheet (permohonan ui.md → Own detail, Forms). Each future claim of the server is one choice,
// keyed `date|PART`. The server stores the chosen claims at submit (BR17), so the form sends only what the user chose.
import { z } from "zod";
import type { PermohonanCancellationClaimDTO } from "@/lib/contract-types";
import type { PermohonanCancellationCommand } from "./use.permohonan";

export const CancellationFormSchema = z.object({
    // The keys `date|PART` of the chosen claims. The field is named like the wire field, so a server issue on `days` lands here.
    days: z.array(z.string()).min(1, "Pilih minimal satu tanggal"),
    reason: z.string().trim().max(1000, "Alasan maksimal 1.000 karakter"),
});
export type CancellationFormValues = z.input<typeof CancellationFormSchema>;

export const cancellationFormDefaults = (): CancellationFormValues => ({ days: [], reason: "" });

export const claimKey = (claim: Pick<PermohonanCancellationClaimDTO, "work_date" | "day_part">): string => `${claim.work_date}|${claim.day_part}`;

/** The command without its key. The days keep the order of the server list; an empty reason is a missing key. */
export function toCancellationCommand(values: z.output<typeof CancellationFormSchema>, claims: readonly PermohonanCancellationClaimDTO[]): PermohonanCancellationCommand {
    const days = claims.filter((claim) => values.days.includes(claimKey(claim))).map(({ work_date, day_part }) => ({ work_date, day_part }));
    return { days, ...(values.reason === "" ? {} : { reason: values.reason }) };
}
