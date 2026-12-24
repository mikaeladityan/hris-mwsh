import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { Pencil } from "lucide-react";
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
import { InputForm } from "@/components/ui/form/input";
import { useFormUser } from "@/features/user/use.user";
import { RequestUserSchema, type ResponseUserDTO } from "@/features/user/user.schema";
import { UserAccountState } from "./user-account-state";

const UpdateProfileSchema = RequestUserSchema.pick({
    first_name: true,
    last_name: true,
})
    .partial()
    .refine((d) => d.first_name !== undefined || d.last_name !== undefined, {
        message: "Minimal satu field harus diisi",
    });
type Props = { user: ResponseUserDTO; open: boolean; onClose: () => void };

export function EditProfileDialog({ user, open, onClose }: Props) {
    const { updateProfile } = useFormUser(user.id);

    const form = useForm<z.input<typeof UpdateProfileSchema>>({
        resolver: zodResolver(UpdateProfileSchema),
        defaultValues: {
            first_name: user.profile.first_name,
            last_name: user.profile.last_name ?? undefined,
        },
    });

    const onSubmit = (data: z.input<typeof UpdateProfileSchema>) => {
        updateProfile.mutate(data, { onSuccess: onClose, onError: (error) => handleApiFormError(error, form.setError) });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <Pencil className="size-5 text-primary" /> Edit Profil
                    </DialogTitle>
                    <DialogDescription>
                        Ubah nama untuk <strong>{user.email}</strong>.
                    </DialogDescription>
                </DialogHeader>
                <UserAccountState user={user} />
                <Form
                    methods={form}
                    onSubmit={form.handleSubmit(onSubmit)}
                    className="flex flex-col gap-3"
                >
                    <InputForm
                        control={form.control}
                        error={form.formState.errors.first_name}
                        name="first_name"
                        label="Nama Depan"
                        placeholder="Mis. Budi"
                    />
                    <InputForm
                        control={form.control}
                        error={form.formState.errors.last_name}
                        name="last_name"
                        label="Nama Belakang"
                        placeholder="Opsional"
                    />
                    <DialogFooter>
                        <Button type="button" variant="ghost" onClick={onClose}>
                            Batal
                        </Button>
                        <Button type="submit" disabled={updateProfile.isPending}>
                            Simpan
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
