import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import type { ResponseContractDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestContractCancelSchema,
    toRequestContractCancel,
    type RequestContractCancelFormValues,
} from "@hris/shared/organization/contract.schema";
import { useActionOrganization } from "../use.organization";

type Props = { contract: ResponseContractDTO; open: boolean; onClose: () => void };

/** Dialog "Batalkan Kontrak": a required reason (BR20, BR10). Open it only for a holder of `employee:manage`. */
export function ContractCancelDialog({ contract, open, onClose }: Props) {
    const { cancelContract } = useActionOrganization();
    const form = useForm<RequestContractCancelFormValues>({
        resolver: zodResolver(RequestContractCancelSchema),
        defaultValues: { reason: "" },
    });

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await cancelContract.mutateAsync({ id: contract.id, body: toRequestContractCancel(RequestContractCancelSchema.parse(values)) });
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
                    <DialogTitle>Batalkan Kontrak</DialogTitle>
                    <DialogDescription>
                        {contract.contract_number} · {contract.contract_type.name}. Kontrak yang dibatalkan tidak pernah berlaku. Data lama tetap tersimpan sebagai riwayat.
                    </DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} noValidate className="flex flex-col gap-4">
                    <TextareaForm control={form.control} name="reason" label="Alasan" required maxLength={500} error={form.formState.errors.reason} />
                    <DialogFooter>
                        <Button type="button" variant="outline" onClick={onClose} disabled={cancelContract.isPending}>
                            Kembali
                        </Button>
                        <Button type="submit" variant="destructive" disabled={cancelContract.isPending}>
                            {cancelContract.isPending ? "Menyimpan..." : "Batalkan Kontrak"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
