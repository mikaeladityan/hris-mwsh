import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { z } from "zod";
import { UserPlus, Wand2 } from "lucide-react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { generateStrongPassword } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";
import { useFormUser, useRoleOptions } from "@/features/user/use.user";
import { RequestUserSchema } from "@/features/user/user.schema";

const CreateUserSchema = RequestUserSchema.omit({ status: true });
type Props = { open: boolean; onClose: () => void };

export function CreateUserDialog({ open, onClose }: Props) {
    const [showPassword, setShowPassword] = useState(false);
    const { options, isLoading } = useRoleOptions({ excludeSystem: true });
    const { create } = useFormUser();

    const form = useForm<z.input<typeof CreateUserSchema>>({
        resolver: zodResolver(CreateUserSchema),
        defaultValues: {
            email: "",
            password: "",
            role_id: "",
            first_name: "",
            last_name: undefined,
        },
    });

    const close = () => {
        form.reset();
        setShowPassword(false);
        onClose();
    };

    const onSubmit = (data: z.input<typeof CreateUserSchema>) => {
        create.mutate(data, { onSuccess: close, onError: (error) => handleApiFormError(error, form.setError) });
    };

    const handleGeneratePassword = () => {
        form.setValue("password", generateStrongPassword(16), { shouldValidate: true });
        setShowPassword(true);
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && close()}>
            <DialogContent className="max-w-lg">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <UserPlus className="size-5 text-primary" /> Tambah User
                    </DialogTitle>
                    <DialogDescription>
                        Buat akun user baru. User langsung berstatus aktif sesuai jabatan yang
                        dipilih.
                    </DialogDescription>
                </DialogHeader>
                <Form
                    methods={form}
                    onSubmit={form.handleSubmit(onSubmit)}
                    className="grid grid-cols-1 gap-4 md:grid-cols-2"
                >
                    <InputForm
                        control={form.control}
                        error={form.formState.errors.email}
                        name="email"
                        label="Email"
                        type="email"
                        placeholder="user@domain.com"
                        required
                    />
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
                    <div className="md:col-span-2 w-full space-y-2">
                        <div className="flex items-center justify-between">
                            <label htmlFor="password" className="block uppercase text-[10px] font-extrabold text-muted-foreground">
                                Password Awal <span className="text-destructive ml-1">*</span>
                            </label>
                            <Button
                                type="button"
                                variant="link"
                                size="sm"
                                className="h-auto p-0 text-[10px] font-bold uppercase text-primary hover:text-primary/80"
                                onClick={handleGeneratePassword}
                            >
                                <Wand2 className="size-3 mr-1" /> Auto Generate
                            </Button>
                        </div>
                        <InputForm
                            control={form.control}
                            error={form.formState.errors.password}
                            name="password"
                            id="password"
                            type={showPassword ? "text" : "password"}
                            placeholder="Min 8 karakter, ada huruf besar/kecil/angka/simbol"
                            showVisibilityToggle
                            isVisible={showPassword}
                            onToggleVisibility={() => setShowPassword(!showPassword)}
                            required
                        />
                    </div>
                    <InputForm
                        control={form.control}
                        error={form.formState.errors.first_name}
                        name="first_name"
                        label="Nama Depan"
                        placeholder="Mis. Budi"
                        required
                    />
                    <InputForm
                        control={form.control}
                        error={form.formState.errors.last_name}
                        name="last_name"
                        label="Nama Belakang"
                        placeholder="Opsional"
                    />
                    <DialogFooter className="md:col-span-2">
                        <Button type="button" variant="ghost" onClick={close}>
                            Batal
                        </Button>
                        <Button type="submit" disabled={create.isPending}>
                            <UserPlus className="size-4" /> Buat User
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
