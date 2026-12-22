import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import type { ResponseAssignmentDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestAssignmentCancelSchema,
    toRequestAssignmentCancel,
    type RequestAssignmentCancelFormValues,
} from "@hris/shared/organization/assignment.schema";
import { useActionOrganization } from "../use.organization";

type Props = { assignment: ResponseAssignmentDTO; open: boolean; onClose: () => void };

/**
 * Dialog "Batalkan Penempatan": a required reason (BR10). A cancelled row never applies and never blocks an overlap.
 * Open it only for a holder of `employee:manage`.
 */
export function AssignmentCancelDialog({ assignment, open, onClose }: Props) {
    const { cancelAssignment } = useActionOrganization();
    const form = useForm<RequestAssignmentCancelFormValues>({
        resolver: zodResolver(RequestAssignmentCancelSchema),
        defaultValues: { reason: "" },
    });

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await cancelAssignment.mutateAsync({ id: assignment.id, body: toRequestAssignmentCancel(RequestAssignmentCancelSchema.parse(values)) });
            onClose();
        } catch (error) {
            // A 422 shows on the field; any other failure already shows its toast (useActionOrganization).
            handleApiFormError(error, form.setError);
        }
    });

    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle>Batalkan Penempatan</DialogTitle>
                    <DialogDescription>
                        {assignment.division.name} · {assignment.position.name}. Penempatan yang dibatalkan tidak pernah berlaku. Data lama tetap tersimpan sebagai riwayat.
                    </DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
                    <TextareaForm control={form.control} name="reason" label="Alasan" required maxLength={500} error={form.formState.errors.reason} />
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={onClose} disabled={cancelAssignment.isPending}>
                            Kembali
                        </Button>
                        <Button type="submit" variant="destructive" disabled={cancelAssignment.isPending}>
                            {cancelAssignment.isPending ? "Menyimpan..." : "Batalkan Penempatan"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
