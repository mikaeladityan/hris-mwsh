import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import type { z } from "zod";
import { Pencil } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { RequestPositionSchema } from "@hris/shared/rbac/position/position.schema";
import type { ResponsePositionDTO } from "@/lib/contract-types";
import { useFormPosition } from "../use.position";

// Same name rules as create (RbacEntityNameSchema via the shared request schema).
const RenameSchema = RequestPositionSchema.pick({ name: true });
type RenameInput = z.input<typeof RenameSchema>;
type RenameOutput = z.output<typeof RenameSchema>;

/** "Ubah nama" for a non-system Position. PATCH /rbac/positions/:id { name }. Render inside `<Can perm={positionManage}>`. */
export function PositionRenameDialog({ position, open, onOpenChange }: {
    position: ResponsePositionDTO;
    open: boolean;
    onOpenChange: (open: boolean) => void;
}) {
    const { update } = useFormPosition();
    const form = useForm<RenameInput, unknown, RenameOutput>({
        resolver: zodResolver(RenameSchema),
        defaultValues: { name: position.name },
    });
    const { reset } = form;

    useEffect(() => {
        if (open) reset({ name: position.name });
    }, [open, position.name, reset]);

    const onSubmit = async (values: RenameOutput) => {
        if (values.name === position.name) {
            onOpenChange(false);
            return;
        }
        try {
            await update.mutateAsync({ id: position.id, body: { name: values.name } });
            onOpenChange(false);
        } catch (error) {
            if (handleApiFormError(error, form.setError)) return;
            if (error instanceof ApiClientError && error.status === 409) {
                form.setError("name", { type: "server", message: error.message || "Nama posisi sudah dipakai" });
            }
        }
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-sm">
                <DialogHeader className="flex flex-row items-center gap-3 text-left">
                    <div className="rounded-md bg-primary/10 p-2.5">
                        <Pencil className="size-5 text-primary" aria-hidden />
                    </div>
                    <div>
                        <DialogTitle className="text-base font-bold text-foreground">Ubah Nama Posisi</DialogTitle>
                        <DialogDescription className="text-[11px]">
                            Nama baru tampil di semua jabatan yang memakai posisi ini ({position.role_count} jabatan).
                        </DialogDescription>
                    </div>
                </DialogHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
                    <div className="flex flex-col gap-3 py-2">
                        <InputForm
                            required
                            control={form.control}
                            name="name"
                            label="NAMA POSISI"
                            placeholder="Contoh: Kepala Unit"
                            error={form.formState.errors.name}
                        />
                    </div>
                    <DialogFooter className="mt-4">
                        <Button variant="outline" size="sm" type="button" onClick={() => onOpenChange(false)}>Batal</Button>
                        <Button size="sm" type="submit" variant="success" disabled={update.isPending} className="font-bold">
                            {update.isPending ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
