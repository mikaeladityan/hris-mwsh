import { useEffect, useMemo, useState } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { invalidateKeys, RBAC_KEYS } from "@/features/rbac/rbac-keys";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { MultiSelectForm, type Option } from "@/components/ui/form/multi.select";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { RequestRbacAccountCompaniesSchema } from "@hris/shared/settings/company-access.schema";
import { useAccountCompanies, useFormAccountCompanies } from "@/features/rbac/account/use.account";

// The hook owns the idempotency key (FS10), so the form holds `company_ids` only.
const CompanyAccessFormSchema = RequestRbacAccountCompaniesSchema.omit({ idempotency_key: true });
type CompanyAccessFormValues = { company_ids: string[] };

const FORBIDDEN_MESSAGE = "Anda tidak punya akses untuk mengatur akses perusahaan.";
const NOT_FOUND_MESSAGE = "Perusahaan tidak ditemukan atau di luar akses Anda.";
const SAVE_FAILED_MESSAGE = "Akses perusahaan gagal disimpan. Coba lagi.";

const isStatus = (error: unknown, status: number): boolean => error instanceof ApiClientError && error.status === status;

type Props = {
    account: { id: string; name: string };
    open: boolean;
    onClose: () => void;
};

/** Dialog "Akses Perusahaan" (D2): one multi-select field. Open it only for a holder of `system:account:assign`. */
export function CompanyAccessDialog({ account, open, onClose }: Props) {
    const access = useAccountCompanies(open ? account.id : undefined, open);
    const { replaceCompanies, resetKey } = useFormAccountCompanies();
    const setError = useSetAtom(errorAtom);
    const qc = useQueryClient();
    // A lost answer keeps the dialog open and read-only; "Kirim Ulang" sends the same list with the same key (DS-M07, FS12).
    // The state lives here and not in `settings`: `rbac` does not import `settings` (FA03).
    const [uncertain, setUncertain] = useState(false);
    const [confirmClose, setConfirmClose] = useState(false);
    const form = useForm<CompanyAccessFormValues>({
        resolver: zodResolver(CompanyAccessFormSchema),
        defaultValues: { company_ids: [] },
    });
    const data = access.data;
    const forbidden = isStatus(access.error, 403);

    // A new dialog open starts a new command: renew the idempotency key (FS10).
    useEffect(() => {
        if (open) resetKey();
    }, [open, resetKey]);

    // The form follows the loaded list (accepted effect, FT05).
    useEffect(() => {
        if (open && data) form.reset({ company_ids: data.company_ids });
    }, [open, data, form]);

    // A 403 on open closes the dialog with a toast (ui.md → States).
    useEffect(() => {
        if (open && forbidden) {
            setError({ message: FORBIDDEN_MESSAGE });
            onClose();
        }
    }, [open, forbidden, setError, onClose]);

    const options = useMemo<Option[]>(
        () => (data?.companies ?? []).map((company) => ({ value: company.id, label: `${company.code} · ${company.legal_name}` })),
        [data],
    );

    const loading = access.isLoading;
    const loadFailed = !loading && !data && Boolean(access.error) && !forbidden;
    const empty = Boolean(data) && options.length === 0;
    const canSave = Boolean(data) && !empty && !replaceCompanies.isPending;

    const onSubmit = async (values: CompanyAccessFormValues) => {
        try {
            await replaceCompanies.mutateAsync({ id: account.id, company_ids: values.company_ids });
            setUncertain(false);
            onClose();
        } catch (error) {
            if (isStatus(error, 403)) {
                setError({ message: FORBIDDEN_MESSAGE });
                onClose();
                return;
            }
            if (isStatus(error, 404)) {
                setError({ message: NOT_FOUND_MESSAGE });
                return;
            }
            if (classifyMutationOutcome(error) === "uncertain") {
                setUncertain(true);
                return;
            }
            setUncertain(false);
            if (handleApiFormError(error, form.setError)) return;
            setError({ message: error instanceof Error && error.message ? error.message : SAVE_FAILED_MESSAGE });
        }
    };

    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="text-base font-bold text-foreground">Akses Perusahaan — {account.name}</DialogTitle>
                    <DialogDescription className="text-[11px] text-muted-foreground">
                        Perusahaan yang boleh diakses akun ini. Perubahan berlaku pada permintaan akun berikutnya.
                    </DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)} className="flex flex-col gap-4">
                    {uncertain && (
                        <MutationOutcomeNotice
                            title="Status penyimpanan belum pasti"
                            description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali."
                            actionLabel="Periksa Data"
                            onAction={() => invalidateKeys(qc, [RBAC_KEYS.account])}
                        />
                    )}
                    <fieldset disabled={uncertain} className="contents">
                    {loading ? (
                        <Skeleton data-testid="company-access-skeleton" className="h-9 w-full" />
                    ) : loadFailed ? (
                        <div className="flex items-center gap-2 text-xs text-destructive">
                            Akses perusahaan gagal dimuat.
                            <Button type="button" variant="link" size="sm" className="h-auto p-0 text-xs" onClick={() => void access.refetch()}>
                                Coba Lagi
                            </Button>
                        </div>
                    ) : empty ? (
                        <p className="text-xs text-muted-foreground">Belum ada perusahaan. Tambahkan perusahaan di Pengaturan › Data Master.</p>
                    ) : data ? (
                        <>
                            {data.has_all_companies && (
                                <Alert>
                                    <AlertDescription>Jabatan ini punya akses semua perusahaan</AlertDescription>
                                </Alert>
                            )}
                            <MultiSelectForm
                                name="company_ids"
                                label="Perusahaan"
                                placeholder="Pilih perusahaan"
                                options={options}
                                error={form.formState.errors.company_ids}
                            />
                        </>
                    ) : null}
                    </fieldset>
                    <DialogFooter className="gap-2 sm:gap-2">
                        <Button type="button" variant="outline" onClick={uncertain ? () => setConfirmClose(true) : onClose}>
                            Batal
                        </Button>
                        <Button type="submit" variant="success" disabled={!canSave}>
                            {replaceCompanies.isPending ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Simpan"}
                        </Button>
                    </DialogFooter>
                </Form>
                <ConfirmDialog
                    open={confirmClose}
                    onOpenChange={setConfirmClose}
                    title="Tutup tanpa memastikan status?"
                    description="Perubahan mungkin sudah tersimpan. Pilih Batal, lalu Kirim Ulang atau Periksa Data."
                    confirmLabel="Tutup"
                    onConfirm={onClose}
                />
            </DialogContent>
        </Dialog>
    );
}
