import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";

/** Warning at the top of a form body when a save lost its answer (DS-M07). */
export function UncertainOutcomeNotice({ onCheck, disabled }: { onCheck?: () => void; disabled?: boolean }) {
    return (
        <MutationOutcomeNotice
            title="Status penyimpanan belum pasti"
            description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali."
            actionLabel={onCheck ? "Periksa Data" : undefined}
            onAction={onCheck}
            disabled={disabled}
        />
    );
}

/** The question of a close while the outcome is uncertain (DS-M07). */
export function CloseUncertainDialog({
    open,
    onOpenChange,
    onClose,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    onClose: () => void;
}) {
    return (
        <ConfirmDialog
            open={open}
            onOpenChange={onOpenChange}
            title="Tutup tanpa memastikan status?"
            description="Perubahan mungkin sudah tersimpan. Pilih Batal, lalu Kirim Ulang atau Periksa Data."
            confirmLabel="Tutup"
            onConfirm={onClose}
        />
    );
}
