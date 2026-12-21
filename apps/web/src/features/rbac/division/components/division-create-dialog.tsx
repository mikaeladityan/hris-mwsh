import { useEffect } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import type { z } from "zod";
import { useSetAtom } from "jotai";
import { Building2 } from "lucide-react";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { RequestDivisionSchema, type RequestDivisionFormValues as RequestDivisionDTO } from "@hris/shared/rbac/division/division.schema";
import { useFormDivision } from "../use.division";

export function DivisionCreateDialog({ open, onOpenChange, parent }: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** `null` creates a top-level Division. */
    parent: { id: string; name: string } | null;
}) {
    const { create } = useFormDivision();
    const setError = useSetAtom(errorAtom);
    const form = useForm<z.input<typeof RequestDivisionSchema>, unknown, RequestDivisionDTO>({
        resolver: zodResolver(RequestDivisionSchema),
        defaultValues: { name: "" },
    });
    const { reset } = form;

    useEffect(() => {
        if (open) reset({ name: "" });
    }, [open, reset]);

    const onSubmit = async (values: RequestDivisionDTO) => {
        try {
            await create.mutateAsync(parent ? { name: values.name, parent_id: parent.id } : { name: values.name });
            onOpenChange(false);
        } catch (error) {
            if (!handleApiFormError(error, form.setError)) {
                setError({ message: error instanceof Error ? error.message : "Gagal menambah divisi" });
            }
        }
    };

    return (
        <Dialog open={open} onOpenChange={onOpenChange}>
            <DialogContent className="sm:max-w-sm">
                <DialogHeader className="flex flex-row items-center gap-3 text-left">
                    <div className="rounded-md bg-primary/10 p-2.5">
                        <Building2 className="size-5 text-primary" aria-hidden />
                    </div>
                    <div>
                        <DialogTitle className="text-base font-bold text-foreground">
                            {parent ? "Tambah Sub-divisi" : "Tambah Divisi Puncak"}
                        </DialogTitle>
                        <DialogDescription className="text-[11px]">
                            {parent ? `Divisi baru masuk di bawah ${parent.name}.` : "Divisi baru masuk di level paling atas bagan."}
                        </DialogDescription>
                    </div>
                </DialogHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
                    <div className="flex flex-col gap-3 py-2">
                        <InputForm
                            required
                            control={form.control}
                            name="name"
                            label="NAMA DIVISI"
                            placeholder="Contoh: Produksi"
                            error={form.formState.errors.name}
                        />
                    </div>
                    <DialogFooter className="mt-4">
                        <Button variant="outline" size="sm" type="button" onClick={() => onOpenChange(false)}>Batal</Button>
                        <Button size="sm" type="submit" variant="success" disabled={create.isPending} className="font-bold">
                            {create.isPending ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
