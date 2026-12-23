import { useForm } from "react-hook-form";
import type { FieldValues, UseFormSetError } from "react-hook-form";
import { useSetAtom } from "jotai";
import { zodResolver } from "@hookform/resolvers/zod";
import { User, Lock, Camera, Save, Loader2, Trash2 } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { Skeleton } from "@/components/ui/skeleton";
import { usePageTitle } from "@/components/providers/page-title";
import { useMe, useFormMe } from "../use.me";
import { SessionsCard } from "../sessions/components/sessions-card";
import { SignatureCard } from "../signature/components/signature-card";
import { UsernameForm } from "./username-form";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import {
    RequestMeProfileSchema as RequestUpdateProfileSchema,
    RequestMePasswordSchema as RequestChangePasswordSchema,
} from "@hris/shared/me/me.schema";
import type {
    RequestMeProfileFormValues as RequestUpdateProfileDTO,
    RequestMePasswordFormValues as RequestChangePasswordDTO,
} from "@hris/shared/me/me.schema";

interface MeProfilePageProps {
    /**
     * One column and no page heading, for the employee shell (ADR 0039): its column is narrow at every viewport width, and its
     * top bar shows the title. The backoffice `/account` page keeps the wide layout (BR30: one component set).
     */
    compact?: boolean;
}

export function MeProfilePage({ compact = false }: MeProfilePageProps = {}) {
    usePageTitle(compact ? "Akun" : "Profil Saya");
    const { data: me, isLoading } = useMe();
    const { updateProfile, changePassword, uploadPhoto, deletePhoto } = useFormMe();

    if (isLoading || !me) {
        return (
            <div className="flex w-full flex-col gap-6">
                <Skeleton className="h-8 w-56" />
                <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
                    <div className="md:col-span-2 space-y-4">
                        <Skeleton className="h-48 w-full rounded-md" />
                    </div>
                    <div className="space-y-4">
                        <Skeleton className="h-48 w-full rounded-md" />
                        <Skeleton className="h-48 w-full rounded-md" />
                    </div>
                </div>
            </div>
        );
    }

    return (
        <div className="flex w-full flex-col gap-6">
            <div className="flex flex-col gap-1">
                {!compact && (
                    <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                        Pengaturan Akun
                    </h1>
                )}
                <div className="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-muted-foreground">
                    <span className="font-mono">{me.account.email}</span>
                    <span className="text-border">•</span>
                    <span className="font-semibold text-foreground">
                        {me.account.role.name}
                    </span>
                    <span
                        className={`rounded-full px-2 py-0.5 text-[9px] font-black uppercase tracking-widest ${
                            me.account.status === "ACTIVE"
                                ? "bg-success/10 text-success"
                                : me.account.status === "SUSPENDED"
                                  ? "bg-destructive/10 text-destructive"
                                  : "bg-warning/10 text-warning"
                        }`}
                    >
                        {me.account.status}
                    </span>
                </div>
            </div>

            <div className={compact ? "grid grid-cols-1 gap-6" : "grid grid-cols-1 md:grid-cols-3 gap-6"}>
                <Card className={compact ? "border-border rounded-md shadow-none" : "md:col-span-2 border-border rounded-md shadow-none"}>
                    <CardHeader className="flex flex-row items-center gap-3">
                        <div className="p-2.5 bg-primary/10 rounded-md">
                            <User className="w-5 h-5 text-primary" />
                        </div>
                        <div>
                            <CardTitle className="text-base font-bold text-foreground">
                                Profil
                            </CardTitle>
                            <p className="text-[11px] text-muted-foreground">
                                Kelola informasi dasar Anda
                            </p>
                        </div>
                    </CardHeader>
                    <CardContent>
                        <ProfileForm
                            defaultValues={{
                                first_name: me.profile.first_name,
                                last_name: me.profile.last_name || "",
                                phone: me.profile.phone || "",
                                whatsapp: me.profile.whatsapp || "",
                            }}
                            onSubmit={async (data) => {
                                await updateProfile.mutateAsync(data);
                            }}
                            isPending={updateProfile.isPending}
                        />
                        <div className="mt-6 border-t border-border pt-6">
                            <UsernameForm username={me.account.username} nextChangeAt={me.account.username_next_change_at} />
                        </div>
                    </CardContent>
                </Card>

                <div className="flex flex-col gap-6">
                    <Card className="border-border rounded-md shadow-none">
                        <CardHeader className="flex flex-row items-center gap-3">
                            <div className="p-2.5 bg-primary/10 rounded-md">
                                <Camera className="w-5 h-5 text-primary" />
                            </div>
                            <div>
                                <CardTitle className="text-base font-bold text-foreground">
                                    Foto
                                </CardTitle>
                            </div>
                        </CardHeader>
                        <CardContent className="flex flex-col items-center gap-4">
                            <div className="relative group">
                                <div className="w-32 h-32 rounded-full bg-muted border-2 border-border overflow-hidden">
                                    {me.profile.photo ? (
                                        <img
                                            src={me.profile.photo}
                                            alt="Profile"
                                            className="w-full h-full object-cover"
                                        />
                                    ) : (
                                        <div className="w-full h-full flex items-center justify-center text-muted-foreground">
                                            <User className="w-12 h-12" />
                                        </div>
                                    )}
                                </div>
                                <label className="absolute inset-0 flex items-center justify-center bg-foreground/50 opacity-0 group-hover:opacity-100 rounded-full cursor-pointer transition-opacity">
                                    <Camera className="w-6 h-6 text-primary-foreground" />
                                    <input
                                        type="file"
                                        className="hidden"
                                        accept="image/*"
                                        onChange={(e) => {
                                            const file = e.target.files?.[0];
                                            if (file) uploadPhoto.mutate(file);
                                        }}
                                    />
                                </label>
                            </div>
                            <p className="text-[10px] text-muted-foreground text-center">
                                Format: JPG, PNG, WEBP. Max 5MB.
                            </p>
                            {me.profile.photo && (
                                <Button
                                    variant="ghost"
                                    size="sm"
                                    type="button"
                                    disabled={deletePhoto.isPending}
                                    onClick={() => deletePhoto.mutate()}
                                    className="text-destructive hover:bg-destructive/10 hover:text-destructive font-bold"
                                >
                                    {deletePhoto.isPending ? (
                                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                                    ) : (
                                        <Trash2 className="mr-2 h-4 w-4" />
                                    )}
                                    Hapus Foto
                                </Button>
                            )}
                        </CardContent>
                    </Card>

                    <SignatureCard />

                    <Card className="border-border rounded-md shadow-none">
                        <CardHeader className="flex flex-row items-center gap-3">
                            <div className="p-2.5 bg-primary/10 rounded-md">
                                <Lock className="w-5 h-5 text-primary" />
                            </div>
                            <div>
                                <CardTitle className="text-base font-bold text-foreground">
                                    Password
                                </CardTitle>
                            </div>
                        </CardHeader>
                        <CardContent>
                            <PasswordForm
                                onSubmit={async (data) => {
                                    // The API ends every other session and answers a new session for this device: the BFF
                                    // stores it, so this device stays signed in (SP-BR10).
                                    await changePassword.mutateAsync(data);
                                }}
                                isPending={changePassword.isPending}
                            />
                        </CardContent>
                    </Card>
                </div>
            </div>

            <SessionsCard />
        </div>
    );
}

function ProfileForm({
    defaultValues,
    onSubmit,
    isPending,
}: {
    defaultValues: RequestUpdateProfileDTO;
    onSubmit: (data: RequestUpdateProfileDTO) => Promise<void>;
    isPending: boolean;
}) {
    const setErr = useSetAtom(errorAtom);
    const form = useForm<RequestUpdateProfileDTO>({
        resolver: zodResolver(RequestUpdateProfileSchema),
        defaultValues,
    });

    const handleSubmit = async (data: RequestUpdateProfileDTO) => {
        try {
            await onSubmit(data);
        } catch (error) {
            reportFormError(error, form.setError, setErr);
        }
    };

    return (
        <Form methods={form} onSubmit={form.handleSubmit(handleSubmit)}>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
                <InputForm control={form.control} name="first_name" label="Nama Depan" required />
                <InputForm control={form.control} name="last_name" label="Nama Belakang" />
                <InputForm control={form.control} name="phone" label="No. Telepon" />
                <InputForm control={form.control} name="whatsapp" label="WhatsApp" />
            </div>
            <div className="flex justify-end mt-6">
                <Button
                    size="sm"
                    type="submit"
                    disabled={isPending}
                    className="font-bold px-8 bg-success hover:bg-success text-success-foreground"
                >
                    {isPending ? (
                        <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                    ) : (
                        <Save className="mr-2 h-4 w-4" />
                    )}
                    Simpan Profil
                </Button>
            </div>
        </Form>
    );
}

function PasswordForm({
    onSubmit,
    isPending,
}: {
    onSubmit: (data: RequestChangePasswordDTO) => Promise<void>;
    isPending: boolean;
}) {
    const setErr = useSetAtom(errorAtom);
    const form = useForm<RequestChangePasswordDTO>({
        resolver: zodResolver(RequestChangePasswordSchema),
        defaultValues: { current_password: "", new_password: "" },
    });

    const handleActualSubmit = async (data: RequestChangePasswordDTO) => {
        try {
            await onSubmit(data);
            form.reset();
        } catch (error) {
            reportFormError(error, form.setError, setErr);
        }
    };

    return (
        <Form methods={form} onSubmit={form.handleSubmit(handleActualSubmit)}>
            <div className="space-y-4">
                <InputForm
                    control={form.control}
                    name="current_password"
                    label="Password Lama"
                    type="password"
                    required
                />
                <InputForm
                    control={form.control}
                    name="new_password"
                    label="Password Baru"
                    type="password"
                    required
                />
            </div>
            <Button size="sm" type="submit" disabled={isPending} className="w-full font-bold mt-4">
                {isPending ? (
                    <Loader2 className="mr-2 h-4 w-4 animate-spin" />
                ) : (
                    <Lock className="mr-2 h-4 w-4" />
                )}
                Ganti Password
            </Button>
        </Form>
    );
}

function reportFormError<T extends FieldValues>(
    error: unknown,
    setError: UseFormSetError<T>,
    setErr: ReturnType<typeof useSetAtom<typeof errorAtom>>,
): void {
    const handled = handleApiFormError(error, setError, {
        onUnmappedIssue: (message) => setErr({ message }),
    });
    if (!handled) {
        setErr({
            message: error instanceof ApiClientError ? error.message : "Terjadi kesalahan. Silakan coba lagi.",
        });
    }
}
