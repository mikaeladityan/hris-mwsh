import { useForm } from "react-hook-form";
import { useSetAtom } from "jotai";
import { zodResolver } from "@hookform/resolvers/zod";
import { Lock, Loader2 } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { Skeleton } from "@/components/ui/skeleton";
import { usePageTitle } from "@/components/providers/page-title";
import { useMe, useFormMe } from "../use.me";
import { SessionsCard } from "../sessions/components/sessions-card";
import { SignatureCard } from "../signature/components/signature-card";
import { PhotoCard } from "./photo-card";
import { ProfileCard } from "./profile-card";
import { reportFormError } from "./profile-form-error";
import { errorAtom } from "@/shared/store";
import { RequestMePasswordSchema as RequestChangePasswordSchema } from "@hris/shared/me/me.schema";
import type { RequestMePasswordFormValues as RequestChangePasswordDTO } from "@hris/shared/me/me.schema";

/** Profil Saya of the backoffice (`/account`, BR30). The employee shell shows the same cards on the pages of Akun (BR65). */
export function MeProfilePage() {
    usePageTitle("Profil Saya");
    const { data: me, isLoading } = useMe();
    const { changePassword } = useFormMe();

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
                <h1 className="text-2xl md:text-[28px] font-bold tracking-tight bg-linear-to-r from-primary to-primary/60 bg-clip-text text-transparent">
                    Pengaturan Akun
                </h1>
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

            <div className="grid grid-cols-1 md:grid-cols-3 gap-6">
                <ProfileCard me={me} className="md:col-span-2" />

                <div className="flex flex-col gap-6">
                    <PhotoCard me={me} />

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
