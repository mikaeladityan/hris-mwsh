import { useForm } from "react-hook-form";
import { useSetAtom } from "jotai";
import { zodResolver } from "@hookform/resolvers/zod";
import { User, Save, Loader2 } from "lucide-react";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import type { ResponseMeProfileDTO } from "@/lib/contract-types";
import { cn } from "@/lib/utils";
import { errorAtom } from "@/shared/store";
import { RequestMeProfileSchema as RequestUpdateProfileSchema } from "@hris/shared/me/me.schema";
import type { RequestMeProfileFormValues as RequestUpdateProfileDTO } from "@hris/shared/me/me.schema";
import { useFormMe } from "../use.me";
import { reportFormError } from "./profile-form-error";
import { UsernameForm } from "./username-form";

/** The card "Profil" of `/account`: name, phone, and username. The employee app has one form for them (`EmployeeProfileForm`, BR65). */
export function ProfileCard({ me, className }: { me: ResponseMeProfileDTO; className?: string }) {
    const { updateProfile } = useFormMe();
    return (
        <Card className={cn("border-border rounded-md shadow-none", className)}>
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
