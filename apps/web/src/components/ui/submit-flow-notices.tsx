import { Alert, AlertDescription } from "@/components/ui/alert";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import type { SubmitFlow } from "@/hooks/use-submit-flow";

/** The notices above the fields of a form that uses `useSubmitFlow`: uncertain outcome, locked by another form, form message. */
export function SubmitFlowNotices({ flow }: { flow: Pick<SubmitFlow, "uncertain" | "lockedByOther" | "formMessage" | "periksaData"> }) {
    return (
        <>
            {flow.uncertain && (
                <MutationOutcomeNotice
                    title="Status penyimpanan belum pasti"
                    description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali."
                    actionLabel="Periksa Data"
                    onAction={() => void flow.periksaData()}
                />
            )}
            {flow.lockedByOther && (
                <MutationOutcomeNotice
                    title="Perubahan lain belum pasti"
                    description="Ada perubahan lain yang status penyimpanannya belum pasti. Selesaikan itu dulu sebelum mengirim ini."
                />
            )}
            {flow.formMessage && (
                <Alert variant="destructive">
                    <AlertDescription>{flow.formMessage}</AlertDescription>
                </Alert>
            )}
        </>
    );
}
