import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { useSetAtom } from "jotai";
import { Button } from "@/components/ui/button";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { MutationOutcomeNotice } from "@/components/ui/mutation-outcome-notice";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { MultiSelectForm, type Option } from "@/components/ui/form/multi.select";
import { Skeleton } from "@/components/ui/skeleton";
import { ApiClientError, ApiOutcomeUnknownError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";
import { RequestRbacAccountCompaniesSchema } from "@hris/shared/settings/company-access.schema";
import { useAccountCompanies, useFormAccountCompanies, type CompanyAccessSlot } from "@/features/rbac/account/use.account";

// The hook owns the idempotency key (FS10), so the form holds `company_ids` only.
const CompanyAccessFormSchema = RequestRbacAccountCompaniesSchema.omit({ idempotency_key: true });
type CompanyAccessFormValues = { company_ids: string[] };

const FORBIDDEN_MESSAGE = "Anda tidak punya akses untuk mengatur akses perusahaan.";
const NOT_FOUND_MESSAGE = "Perusahaan tidak ditemukan atau di luar akses Anda.";
const SAVE_FAILED_MESSAGE = "Akses perusahaan gagal disimpan. Coba lagi.";
const SESSION_CHANGED_MESSAGE = "Sesi berubah sebelum data dikirim. Muat ulang halaman, lalu coba lagi.";

const isStatus = (error: unknown, status: number): boolean => error instanceof ApiClientError && error.status === status;

/** What a rejected write call means for the dialog: a confirmed `failure` it shows, the `identity` stop, or `uncertain`. */
const writeAnswer = (error: unknown): "failure" | "identity" | "uncertain" =>
    error instanceof ApiOutcomeUnknownError && error.reason === "identity" ? "identity" : classifyMutationOutcome(error);

type Props = {
    account: { id: string; name: string };
    open: boolean;
    onClose: () => void;
    /** The attempt slot of the section that stays mounted while this dialog hides (FS12). */
    slot: CompanyAccessSlot;
};

/** Dialog "Akses Perusahaan" (D2): one multi-select field. Open it only for a holder of `system:account:assign`. */
export function CompanyAccessDialog({ account, open, onClose, slot }: Props) {
    const access = useAccountCompanies(open ? account.id : undefined, open);
    const write = useFormAccountCompanies(slot, account.id);
    const setError = useSetAtom(errorAtom);
    // A lost answer keeps the dialog open and read-only; "Kirim Ulang" sends the same list with the same key (DS-M07, FS12).
    const uncertain = write.uncertain;
    const [confirmClose, setConfirmClose] = useState(false);
    // An attempt in the slot (the dialog opens again after a lost answer) shows its list again.
    const attempt = write.attempt?.payload;
    const form = useForm<CompanyAccessFormValues>({
        resolver: zodResolver(CompanyAccessFormSchema),
        defaultValues: { company_ids: attempt?.company_ids ?? [] },
    });
    const data = access.data;
    const forbidden = isStatus(access.error, 403);
    const holdsAttempt = attempt !== undefined;

    // The form follows the loaded list (accepted effect, FT05). It never overwrites the list of a held attempt.
    useEffect(() => {
        if (open && data && !holdsAttempt) form.reset({ company_ids: data.company_ids });
    }, [open, data, form, holdsAttempt]);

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
    const canSave = Boolean(data) && !empty && !write.isSaving && !write.lockedByOther;

    // One close flow for Escape, a click outside, "Batal", and the X (DS-M07): never drop the attempt silently.
    const requestClose = () => {
        if (write.isSaving) return;
        if (uncertain) setConfirmClose(true);
        else onClose();
    };

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setError({ message: SESSION_CHANGED_MESSAGE });
        write.settle();
        if (isStatus(error, 403)) {
            setError({ message: FORBIDDEN_MESSAGE });
            onClose();
            return;
        }
        if (isStatus(error, 404)) {
            setError({ message: NOT_FOUND_MESSAGE });
            return;
        }
        if (handleApiFormError(error, form.setError)) return;
        setError({ message: error instanceof Error && error.message ? error.message : SAVE_FAILED_MESSAGE });
    };

    const run = async (send: () => Promise<{ sent: boolean }>) => {
        try {
            const result = await send();
            if (result.sent) onClose();
        } catch (error) {
            reportError(error);
        }
    };

    const submitForm = form.handleSubmit((values) => run(() => write.submit({ id: account.id, company_ids: values.company_ids })));
    // An uncertain form resends the stored attempt: the field is read-only and the stored list stays as it is.
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    return (
        <Dialog open={open} onOpenChange={(next) => !next && requestClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="text-base font-bold text-foreground">Akses Perusahaan — {account.name}</DialogTitle>
                    <DialogDescription className="text-[11px] text-muted-foreground">
                        Perusahaan yang boleh diakses akun ini. Perubahan berlaku pada permintaan akun berikutnya.
                    </DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} className="flex flex-col gap-4">
                    {uncertain && (
                        <MutationOutcomeNotice
                            title="Status penyimpanan belum pasti"
                            description="Server belum memberi jawaban yang dapat dibaca. Pilih Kirim Ulang untuk memastikan. Data tidak akan tersimpan dua kali."
                            actionLabel="Periksa Data"
                            onAction={() => void write.periksaData()}
                        />
                    )}
                    {write.lockedByOther && (
                        <MutationOutcomeNotice
                            title="Perubahan lain belum pasti"
                            description="Ada perubahan lain yang status penyimpanannya belum pasti. Selesaikan itu dulu sebelum mengirim ini."
                        />
                    )}
                    <fieldset disabled={uncertain || write.lockedByOther} className="contents">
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
                        <p className="text-xs text-muted-foreground">Belum ada perusahaan. Tambahkan perusahaan di Data Master › Perusahaan & Lokasi.</p>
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
                        <Button type="button" variant="outline" onClick={requestClose} disabled={write.isSaving}>
                            Batal
                        </Button>
                        <Button type="submit" variant="success" disabled={!canSave}>
                            {write.isSaving ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Simpan"}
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
