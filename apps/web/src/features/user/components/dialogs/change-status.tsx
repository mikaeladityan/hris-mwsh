import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { ShieldCheck } from "lucide-react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { handleApiFormError } from "@/lib/utils/error";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { useActionUser } from "@/features/user/use.user";
import {
    RequestUserSchema,
    STATUS_OPTIONS,
    type ResponseUserDTO,
} from "@/features/user/user.schema";

const ChangeStatusSchema = RequestUserSchema.pick({ status: true });
type Props = { user: ResponseUserDTO; open: boolean; onClose: () => void };

export function ChangeStatusDialog({ user, open, onClose }: Props) {
    const { changeStatus } = useActionUser(user.id);

    const form = useForm<z.input<typeof ChangeStatusSchema>>({
        resolver: zodResolver(ChangeStatusSchema),
        defaultValues: { status: user.status },
    });

    const onSubmit = (data: z.input<typeof ChangeStatusSchema>) => {
        changeStatus.mutate(data, { onSuccess: onClose, onError: (error) => handleApiFormError(error, form.setError) });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <ShieldCheck className="size-5 text-primary" /> Ubah Status
                    </DialogTitle>
                    <DialogDescription>
                        Ubah status untuk <strong>{user.email}</strong>. Menyetel ke{" "}
                        <strong>SUSPENDED</strong> mencabut semua sesi aktif user.
                    </DialogDescription>
                </DialogHeader>
                <Form
                    methods={form}
                    onSubmit={form.handleSubmit(onSubmit)}
                    className="flex flex-col gap-3"
                >
                    <SelectForm
                        control={form.control}
                        error={form.formState.errors.status}
                        name="status"
                        label="Status"
                        placeholder="Pilih status"
                        options={STATUS_OPTIONS}
                        required
                    />
                    <DialogFooter>
                        <Button type="button" variant="ghost" onClick={onClose}>
                            Batal
                        </Button>
                        <Button type="submit" disabled={changeStatus.isPending}>
                            Simpan
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
