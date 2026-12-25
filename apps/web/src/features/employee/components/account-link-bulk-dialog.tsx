import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";

type Props = {
    open: boolean;
    /** The number of ids that the preview call got. */
    selected: number;
    /** `null` while the preview runs. */
    eligible: number | null;
    previewFailed: boolean;
    pending: boolean;
    onConfirm: () => void;
    onCancel: () => void;
    /** Asks the preview again for the same ids. */
    onRetryPreview: () => void;
};

/**
 * Confirm "Buat tautan akun" for a selection (AA-AC19, AA-AC20). The count comes from the preview of the exact ids. It is
 * advisory: the run decides again. Without a count the confirm button stays disabled, and a failed preview offers
 * "Hitung Ulang" for the same ids (AA-AC38). With 0 eligible employees the button stays disabled too.
 */
export function AccountLinkBulkDialog({ open, selected, eligible, previewFailed, pending, onConfirm, onCancel, onRetryPreview }: Props) {
    const none = eligible === 0;
    return (
        <Dialog open={open} onOpenChange={(next) => !next && !pending && onCancel()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>Buat tautan akun?</DialogTitle>
                    <DialogDescription>
                        {selected} karyawan dipilih. Karyawan yang sudah punya tautan berlaku, sudah aktif, atau tidak bisa masuk akan dilewati. Hasilnya tampil sekali.
                    </DialogDescription>
                </DialogHeader>
                {previewFailed ? (
                    <Alert variant="destructive">
                        <AlertDescription>Jumlah karyawan yang dapat dibuatkan tautan belum bisa dihitung. Hitung ulang sebelum melanjutkan.</AlertDescription>
                    </Alert>
                ) : eligible === null ? (
                    <p className="text-sm text-muted-foreground" aria-live="polite">Menghitung…</p>
                ) : (
                    <p className="text-sm font-medium" aria-live="polite">
                        {none ? "Tidak ada karyawan yang dapat dibuatkan tautan." : `${eligible} dari ${selected} dapat dibuatkan tautan.`}
                    </p>
                )}
                <DialogFooter>
                    <Button variant="outline" size="sm" onClick={onCancel} disabled={pending}>
                        Batal
                    </Button>
                    {previewFailed && (
                        <Button variant="outline" size="sm" onClick={onRetryPreview} disabled={pending}>
                            Hitung Ulang
                        </Button>
                    )}
                    <Button size="sm" className="font-bold" onClick={onConfirm} disabled={pending || previewFailed || eligible === null || none}>
                        {pending ? "Memproses..." : "Buat Tautan"}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
