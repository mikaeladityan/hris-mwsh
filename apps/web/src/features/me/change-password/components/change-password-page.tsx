import { useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useNavigate } from "@tanstack/react-router";
import { useAtomValue, useSetAtom } from "jotai";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardFooter, CardHeader, CardTitle } from "@/components/ui/card";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { usePageTitle } from "@/components/providers/page-title";
import { currentUserAtom } from "@/features/auth/auth.store";
import { useActionAuth } from "@/features/auth/use.auth";
import { ApiClientError } from "@/lib/api-error";
import { cn } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import {
    ChangePasswordFormSchema,
    toChangePasswordRequest,
    type ChangePasswordFormValues,
} from "../change-password.schema";
import { useFormChangePassword } from "../use.change-password";
import { employeeCards } from "@/features/me/components/account-page";

const WRONG_CURRENT_PASSWORD = "Kata sandi saat ini salah. Periksa lalu coba lagi.";

/**
 * `/me/change-password`: a single-form page for the account that must replace its default password (employee/ui.md,
 * DS-F04: one group of three fields). `compact` is the employee shell: its page head shows the title (BR65). The page is the only route a flagged session may use (BR23).
 */
export function ChangePasswordPage({ compact = false }: { compact?: boolean } = {}) {
    usePageTitle("Ganti Kata Sandi");
    const navigate = useNavigate();
    const setErr = useSetAtom(errorAtom);
    const flagged = useAtomValue(currentUserAtom)?.must_change_password === true;
    const { changePassword } = useFormChangePassword();
    const { logout } = useActionAuth();
    const [formMessage, setFormMessage] = useState<string | null>(null);

    const form = useForm<ChangePasswordFormValues>({
        resolver: zodResolver(ChangePasswordFormSchema),
        defaultValues: { current_password: "", new_password: "", confirm_password: "" },
    });

    const onSubmit = async (values: ChangePasswordFormValues) => {
        setFormMessage(null);
        try {
            await changePassword.mutateAsync(toChangePasswordRequest(ChangePasswordFormSchema.parse(values)));
            await navigate({ to: "/" });
        } catch (error) {
            reportError(error);
        }
    };

    // The API answers 401 for a wrong current password (the session stays), 422 with details for the policy.
    const reportError = (error: unknown) => {
        if (error instanceof ApiClientError && error.status === 401) {
            form.setError("current_password", { type: "server", message: WRONG_CURRENT_PASSWORD });
            return;
        }
        const unmapped: string[] = [];
        const handled = handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) });
        if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
        if (!handled) setErr({ message: error instanceof ApiClientError ? error.message : "Kata sandi belum tersimpan. Coba lagi." });
    };

    return (
        <section className={cn("flex w-full flex-col gap-5", compact && employeeCards)}>
            {!compact && <h1 className="text-xl font-semibold">Ganti Kata Sandi</h1>}
            {flagged && (
                <Alert variant="warning">
                    <AlertDescription>
                        Akun Anda masih memakai kata sandi default. Ganti kata sandi sebelum memakai fitur lain.
                    </AlertDescription>
                </Alert>
            )}
            <Card className="w-full md:max-w-md">
                <CardHeader>
                    <CardTitle>Kata Sandi Baru</CardTitle>
                </CardHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)}>
                    <CardContent className="space-y-4">
                        <InputForm control={form.control} name="current_password" label="Kata Sandi Saat Ini" type="password" autoComplete="current-password" required />
                        <InputForm control={form.control} name="new_password" label="Kata Sandi Baru" type="password" autoComplete="new-password" required />
                        <InputForm control={form.control} name="confirm_password" label="Ulangi Kata Sandi Baru" type="password" autoComplete="new-password" required />
                        {formMessage && <p role="alert" className="text-sm text-destructive">{formMessage}</p>}
                    </CardContent>
                    <CardFooter className={cn("flex justify-between gap-2", compact && "pt-5")}>
                        {/* In the shell an account that is not locked leaves by the back link; Akun has the logout. */}
                        {(flagged || !compact) && (
                            <Button type="button" variant="ghost" onClick={() => logout.mutate()} disabled={logout.isPending}>
                                Keluar
                            </Button>
                        )}
                        <Button type="submit" className={cn(compact && "min-h-11 flex-1 rounded-md")} disabled={changePassword.isPending}>
                            {changePassword.isPending ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </CardFooter>
                </Form>
            </Card>
        </section>
    );
}
