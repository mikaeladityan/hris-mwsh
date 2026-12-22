import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";

/** Another Settings write of this page waits for its outcome, so this form cannot send (FS12, one slot). */
export function LockedByOtherNotice() {
    return (
        <MutationOutcomeNotice
            title="Perubahan lain belum pasti"
            description="Ada perubahan lain yang status penyimpanannya belum pasti. Selesaikan itu dulu sebelum mengirim ini."
        />
    );
}
