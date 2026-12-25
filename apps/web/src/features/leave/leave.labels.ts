// Indonesian labels of the leave enums (leave ui.md → Names, FU07). `Record<Enum, string>` makes a new contract value a type
// error here.
import type { LeaveBucketDTO, LeaveEntryKindDTO } from "@/lib/contract-types";

export const BUCKET_LABELS: Record<LeaveBucketDTO, string> = {
    ANNUAL: "Cuti Tahunan",
    COMPENSATORY: "Cuti Pengganti",
};

export const ENTRY_KIND_LABELS: Record<LeaveEntryKindDTO, string> = {
    GRANT: "Pemberian",
    HOLD: "Ditahan",
    USE: "Dipakai",
    RELEASE: "Dilepas",
    EXPIRE: "Hangus",
    ADJUST: "Penyesuaian",
    COMP_CREDIT: "Kredit Cuti Pengganti",
    CARRY: "Dibawa",
    REVERSAL: "Pembalikan",
};
