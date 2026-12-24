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
};

/**
 * Confirm "Buat tautan akun" for a selection (AA-AC19, AA-AC20). The count comes from the preview of the exact ids. It is
 * advisory: the run decides again. With 0 eligible employees the confirm button stays disabled.
 */
export function AccountLinkBulkDialog({ open, selected, eligible, previewFailed, pending, onConfirm, onCancel }: Props) {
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
                        <AlertDescription>Jumlah karyawan yang dapat dibuatkan tautan belum bisa dihitung. Anda tetap dapat melanjutkan.</AlertDescription>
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
                    <Button size="sm" className="font-bold" onClick={onConfirm} disabled={pending || none || (eligible === null && !previewFailed)}>
                        {pending ? "Memproses..." : "Buat Tautan"}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
