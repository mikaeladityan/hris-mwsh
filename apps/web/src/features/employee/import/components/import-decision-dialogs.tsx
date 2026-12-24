import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { ApiClientError } from "@/lib/api-error";
import type { ResponseEmployeeImportBatchDTO } from "@/lib/contract-types";
import {
    RequestEmployeeImportRejectSchema,
    toRequestEmployeeImportReject,
    type RequestEmployeeImportRejectFormValues,
} from "@hris/shared/employee/employee-import.schema";
import { useActionImportBatch } from "../use.import-form";

export type ImportDecision = "approve" | "reject" | "cancel" | null;

type Props = {
    batch: ResponseEmployeeImportBatchDTO;
    decision: ImportDecision;
    onClose: () => void;
};

/**
 * A 404 or a 409 on a decision means the batch moved (another decision, an expiry, a changed hash): the dialog closes and
 * the page shows the real state. Any other failure keeps the dialog open for a retry (`employee/ui.md` → Decision dialogs).
 */
const closeWhenBatchMoved = (onClose: () => void) => (error: unknown) => {
    if (error instanceof ApiClientError && (error.status === 404 || error.status === 409)) {
        onClose();
        return;
    }
    throw error;
};

function ApproveDialog({ batch, onClose }: Omit<Props, "decision">) {
    const { approve } = useActionImportBatch(batch.id);
    const positions = batch.new_position_count ?? 0;
    const jabatan = batch.new_jabatan_count ?? 0;
    return (
        <ConfirmDialog
            open
            onOpenChange={(open) => !open && onClose()}
            title={`Setujui impor ${batch.reference}?`}
            description={`${batch.ready_rows} karyawan dan akun login akan dibuat. Karyawan yang bergabung hari ini atau sebelumnya langsung aktif. Proses ini tidak dapat dibatalkan.`}
            confirmLabel="Setujui"
            isPending={approve.isPending}
            onConfirm={() =>
                approve
                    .mutateAsync({ content_hash: batch.content_hash })
                    .then(() => undefined)
                    .catch(closeWhenBatchMoved(onClose))
            }
        >
            <div className="space-y-1 text-sm text-muted-foreground">
                {(positions > 0 || jabatan > 0) && <p>{`${positions} posisi dan ${jabatan} jabatan baru akan dibuat tanpa hak akses.`}</p>}
                {batch.resign_count > 0 && <p>{`${batch.resign_count} karyawan nonaktif akan dibuat.`}</p>}
                <p>Akun dibuat tanpa kata sandi. Setelah batch selesai, buat tautan aktivasi dari Daftar Karyawan dan kirim ke tiap karyawan.</p>
            </div>
        </ConfirmDialog>
    );
}

function CancelDialog({ batch, onClose }: Omit<Props, "decision">) {
    const { cancel } = useActionImportBatch(batch.id);
    return (
        <ConfirmDialog
            open
            onOpenChange={(open) => !open && onClose()}
            title={`Batalkan impor ${batch.reference}?`}
            description="Batch dihentikan dan tidak dapat dilanjutkan."
            confirmLabel="Batalkan Batch"
            cancelLabel="Kembali"
            isPending={cancel.isPending}
            onConfirm={() =>
                cancel
                    .mutateAsync()
                    .then(() => undefined)
                    .catch(closeWhenBatchMoved(onClose))
            }
        />
    );
}

function RejectDialog({ batch, onClose }: Omit<Props, "decision">) {
    const { reject } = useActionImportBatch(batch.id);
    const form = useForm<RequestEmployeeImportRejectFormValues>({
        resolver: zodResolver(RequestEmployeeImportRejectSchema),
        defaultValues: { reason: "" },
    });
    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await reject.mutateAsync(toRequestEmployeeImportReject(RequestEmployeeImportRejectSchema.parse(values)));
            onClose();
        } catch (error) {
            // The hook already shows the message; a moved batch closes the dialog, any other failure keeps it open.
            try {
                closeWhenBatchMoved(onClose)(error);
            } catch {
                /* keep the dialog open */
            }
        }
    });
    return (
        <Dialog open onOpenChange={(open) => !open && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle>{`Tolak impor ${batch.reference}?`}</DialogTitle>
                    <DialogDescription>Tulis alasan penolakan. Pengunggah membacanya di halaman batch.</DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} noValidate className="space-y-4">
                    <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} error={form.formState.errors.reason} />
                    <DialogFooter>
                        <Button type="button" variant="outline" size="sm" onClick={onClose} disabled={reject.isPending}>
                            Batal
                        </Button>
                        <Button type="submit" size="sm" className="font-bold" disabled={reject.isPending}>
                            {reject.isPending ? "Memproses..." : "Tolak"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}

/** The three decision dialogs of the batch page. Each has one primary action (DS-W04, DS-M03). */
export function ImportDecisionDialogs({ batch, decision, onClose }: Props) {
    if (decision === "approve") return <ApproveDialog batch={batch} onClose={onClose} />;
    if (decision === "reject") return <RejectDialog batch={batch} onClose={onClose} />;
    if (decision === "cancel") return <CancelDialog batch={batch} onClose={onClose} />;
    return null;
}
