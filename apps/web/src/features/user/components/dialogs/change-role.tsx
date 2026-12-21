import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { UserCog } from "lucide-react";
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
import { useActionUser, useRoleOptions } from "@/features/user/use.user";
import { RequestUserSchema, type ResponseUserDTO } from "@/features/user/user.schema";

const ChangeRoleSchema = RequestUserSchema.pick({ role_id: true });
type Props = { user: ResponseUserDTO; open: boolean; onClose: () => void };

export function ChangeRoleDialog({ user, open, onClose }: Props) {
    const { options, isLoading } = useRoleOptions({ excludeSystem: true });
    const { changeRole } = useActionUser(user.id);

    const form = useForm<z.input<typeof ChangeRoleSchema>>({
        resolver: zodResolver(ChangeRoleSchema),
        defaultValues: { role_id: user.role.id },
    });

    const onSubmit = (data: z.input<typeof ChangeRoleSchema>) => {
        changeRole.mutate(data, { onSuccess: onClose, onError: (error) => handleApiFormError(error, form.setError) });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <UserCog className="size-5 text-primary" /> Ganti Jabatan
                    </DialogTitle>
                    <DialogDescription>
                        Ubah jabatan untuk <strong>{user.email}</strong>. Sesi aktif user akan
                        dicabut otomatis setelah perubahan.
                    </DialogDescription>
                </DialogHeader>
                <Form
                    methods={form}
                    onSubmit={form.handleSubmit(onSubmit)}
                    className="flex flex-col gap-3"
                >
                    <SelectForm
                        control={form.control}
                        error={form.formState.errors.role_id}
                        name="role_id"
                        label="Jabatan"
                        placeholder="Pilih jabatan"
                        options={options}
                        isLoading={isLoading}
                        canSearching
                        required
                    />
                    <DialogFooter>
                        <Button type="button" variant="ghost" onClick={onClose}>
                            Batal
                        </Button>
                        <Button type="submit" disabled={changeRole.isPending}>
                            Simpan
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
