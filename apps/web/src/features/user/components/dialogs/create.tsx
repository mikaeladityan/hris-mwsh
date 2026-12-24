import { useEffect, useMemo, useRef, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { z } from "zod";
import { Wand2 } from "lucide-react";
import { toRequestUserCreate } from "@hris/shared/user/user.schema";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { SelectForm } from "@/components/ui/form/select";
import { Sheet, SheetContent, SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { usePermissions } from "@/features/auth/use.permissions";
import { USER_LIST_KEY } from "@/features/rbac/rbac-keys";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { ApiClientError } from "@/lib/api-error";
import { generateStrongPassword } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";
import { PERMISSIONS } from "@/shared/permissions";
import { errorAtom } from "@/shared/store";
import { useFormUser, useRoleOptions } from "@/features/user/use.user";
import { RequestUserSchema } from "@/features/user/user.schema";
import { CreateCompanyField, useCompanyOptions } from "./create-company-field";

const CreateUserBaseSchema = RequestUserSchema.omit({ status: true });
type CreateUserValues = z.input<typeof CreateUserBaseSchema>;

const COMPANY_REQUIRED_MESSAGE = "Pilih minimal satu perusahaan";
const COMPANY_INACTIVE_MESSAGE = "Perusahaan tidak aktif";
const COMPANY_NOT_FOUND_MESSAGE = "Perusahaan tidak ditemukan";
const LOST_ANSWER_MESSAGE =
    "Hasil penyimpanan belum pasti. Daftar user dimuat ulang. Periksa daftar sebelum Anda menyimpan lagi.";

/** A caller without `company:access:all` must pick at least one company (BR3, AC7). The API checks it again. */
const createUserSchema = (companyRequired: boolean) =>
    CreateUserBaseSchema.superRefine((values, ctx) => {
        if (companyRequired && (values.company_ids?.length ?? 0) === 0) {
            ctx.addIssue({ code: "custom", path: ["company_ids"], message: COMPANY_REQUIRED_MESSAGE });
        }
    });

/** True when a 400 or 422 body of the API names `company_ids` in its details (FT03: narrowed, not cast). */
const hasCompanyIdsDetail = (error: ApiClientError): boolean => {
    const body = error.body;
    if (typeof body !== "object" || body === null || !("details" in body) || !Array.isArray(body.details)) return false;
    return body.details.some((issue: unknown) => typeof issue === "object" && issue !== null && "path" in issue && issue.path === "company_ids");
};

type Props = { open: boolean; onClose: () => void };

/**
 * Side panel "Tambah User" (`user/ui.md` → Create panel; DS-F04, known deviation recorded there). It replaces the old
 * create dialog. The export keeps its name so the list page does not change.
 */
export function CreateUserDialog({ open, onClose }: Props) {
    // Escape, a click outside, and "Batal" all go through the guard of the body (DS-O05).
    const requestClose = useRef<() => void>(onClose);
    return (
        <Sheet open={open} onOpenChange={(next) => !next && requestClose.current()}>
            <SheetContent className="w-full gap-0 p-0 sm:max-w-md">
                {open && <CreateUserPanel onClose={onClose} requestClose={requestClose} />}
            </SheetContent>
        </Sheet>
    );
}

function CreateUserPanel({ onClose, requestClose }: { onClose: () => void; requestClose: React.MutableRefObject<() => void> }) {
    const [showPassword, setShowPassword] = useState(false);
    const [lostAnswer, setLostAnswer] = useState(false);
    const qc = useQueryClient();
    const setToast = useSetAtom(errorAtom);
    const { has } = usePermissions();
    const companyOptional = has(PERMISSIONS.company.accessAll);
    const { options: roleOptions, isLoading: rolesLoading } = useRoleOptions({ excludeSystem: true });
    const companies = useCompanyOptions();
    const { create } = useFormUser();

    const schema = useMemo(() => createUserSchema(!companyOptional), [companyOptional]);
    const form = useForm<CreateUserValues>({
        resolver: zodResolver(schema),
        defaultValues: { email: "", password: "", role_id: "", first_name: "", last_name: undefined, company_ids: [] },
    });
    const guard = usePanelGuard({ dirty: form.formState.isDirty, onClose });
    const busy = create.isPending;
    requestClose.current = () => {
        if (!busy) guard.requestClose();
    };

    // One company in scope: the actor has no other choice, so it is preselected (AC23).
    const onlyCompany = companies.options.length === 1 ? companies.options[0]?.value : undefined;
    useEffect(() => {
        if (onlyCompany && !companies.isLoading) form.setValue("company_ids", [onlyCompany]);
    }, [onlyCompany, companies.isLoading, form]);

    const reportError = (error: unknown) => {
        if (!(error instanceof ApiClientError)) {
            // A lost answer: the account may exist. Keep the draft and reload the list (DS-M07, no idempotency key).
            setLostAnswer(true);
            void qc.invalidateQueries({ queryKey: USER_LIST_KEY, type: "all" });
            return;
        }
        if (error.status === 404) {
            // A company outside the scope answers 404 before 422 (AC7): drop the choice and read the lookup again.
            setToast({ message: COMPANY_NOT_FOUND_MESSAGE });
            form.setValue("company_ids", [], { shouldDirty: true });
            companies.refetch();
            return;
        }
        handleApiFormError(error, form.setError);
        if (error.status === 422 && hasCompanyIdsDetail(error)) {
            const picked = form.getValues("company_ids")?.length ?? 0;
            form.setError("company_ids", { type: "server", message: picked === 0 ? COMPANY_REQUIRED_MESSAGE : COMPANY_INACTIVE_MESSAGE });
        }
    };

    const onSubmit = form.handleSubmit(async (values) => {
        setLostAnswer(false);
        try {
            await create.mutateAsync(toRequestUserCreate(values));
            onClose();
        } catch (error) {
            reportError(error);
        }
    });

    const handleGeneratePassword = () => {
        form.setValue("password", generateStrongPassword(16), { shouldValidate: true });
        setShowPassword(true);
    };

    const errors = form.formState.errors;
    // An actor with no company cannot save: the API would answer 422 (ui.md → States).
    const saveBlocked = !companyOptional && companies.isEmpty;

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">Tambah User</SheetTitle>
                <SheetDescription>Buat akun user baru. User langsung berstatus aktif sesuai jabatan yang dipilih.</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={onSubmit} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {lostAnswer && (
                        <Alert>
                            <AlertDescription>{LOST_ANSWER_MESSAGE}</AlertDescription>
                        </Alert>
                    )}
                    <InputForm
                        control={form.control}
                        error={errors.email}
                        name="email"
                        label="Email"
                        type="email"
                        placeholder="user@domain.com"
                        required
                    />
                    <div className="space-y-1">
                        <InputForm
                            control={form.control}
                            error={errors.password}
                            name="password"
                            label="Password"
                            type={showPassword ? "text" : "password"}
                            placeholder="Min 8 karakter, ada huruf besar/kecil/angka/simbol"
                            showVisibilityToggle
                            isVisible={showPassword}
                            onToggleVisibility={() => setShowPassword(!showPassword)}
                            required
                        />
                        <Button
                            type="button"
                            variant="link"
                            size="sm"
                            className="h-auto p-0 text-[10px] font-bold uppercase text-primary hover:text-primary/80"
                            onClick={handleGeneratePassword}
                        >
                            <Wand2 className="mr-1 size-3" /> Buat Password
                        </Button>
                        {/* A new employee gets a link, not a typed password (UA-AC1). */}
                        <p className="text-xs text-muted-foreground">
                            Karyawan baru memakai tautan dari halaman karyawan. Kata sandi ini harus diganti saat masuk pertama.
                        </p>
                    </div>
                    <SelectForm
                        control={form.control}
                        error={errors.role_id}
                        name="role_id"
                        label="Jabatan"
                        placeholder="Pilih jabatan"
                        options={roleOptions}
                        isLoading={rolesLoading}
                        canSearching
                        required
                    />
                    <InputForm
                        control={form.control}
                        error={errors.first_name}
                        name="first_name"
                        label="Nama Depan"
                        placeholder="Mis. Budi"
                        required
                    />
                    <InputForm
                        control={form.control}
                        error={errors.last_name}
                        name="last_name"
                        label="Nama Belakang"
                        placeholder="Opsional"
                    />
                    <CreateCompanyField
                        control={form.control}
                        error={errors.company_ids}
                        companies={companies}
                        optional={companyOptional}
                    />
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={() => requestClose.current()} disabled={busy}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={busy || saveBlocked}>
                        {busy ? "Menyimpan..." : "Simpan"}
                    </Button>
                </SheetFooter>
            </Form>
            <ConfirmDialog
                open={guard.discard.open}
                onOpenChange={guard.discard.onOpenChange}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={guard.discard.onConfirm}
            />
            <ConfirmDialog
                open={guard.leave.open}
                onOpenChange={guard.leave.onOpenChange}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={guard.leave.onConfirm}
            />
        </>
    );
}
