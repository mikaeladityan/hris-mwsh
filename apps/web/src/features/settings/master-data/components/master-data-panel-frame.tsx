import { useState, type MutableRefObject, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { useSetAtom } from "jotai";
import type { FieldValues, Path, UseFormReturn } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { usePanelGuard } from "@/hooks/use-panel-guard";
import { errorAtom } from "@/shared/store";
import { CloseUncertainDialog, UncertainOutcomeNotice, useUncertainWrite } from "@/features/settings/components/uncertain-outcome";
import { reportSettingsWriteError } from "@/features/settings/components/write-error";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { MASTER_DATA_DEPENDENTS } from "@/features/settings/settings-keys";
import { DUPLICATE_CODE_MESSAGE } from "../master-data.labels";

interface Props<TValues extends FieldValues> {
    title: string;
    description: string;
    form: UseFormReturn<TValues>;
    /** The `code` field that the API keeps unique (BR30): a 409 shows there. */
    codeField?: Path<TValues>;
    pending: boolean;
    /** "Tambah" on create, "Simpan" on edit (`ui.md` → Master data panel). */
    submitLabel: string;
    send: (values: TValues) => Promise<unknown>;
    onClose: () => void;
    requestClose: MutableRefObject<() => void>;
    children: ReactNode;
}

/**
 * The shell that the three master data forms share: header, fields area, footer, the "Buang perubahan?" guard
 * (DS-O05), the uncertain outcome of a save (DS-M07), and the mapping of a failed save (`ui.md` → Forms).
 */
export function MasterDataPanelFrame<TValues extends FieldValues>({
    title, description, form, codeField, pending, submitLabel, send, onClose, requestClose, children,
}: Props<TValues>) {
    const qc = useQueryClient();
    const setToast = useSetAtom(errorAtom);
    const write = useUncertainWrite<TValues>();
    const [confirmClose, setConfirmClose] = useState(false);
    const guard = usePanelGuard({ dirty: form.formState.isDirty, onClose });
    const busy = pending || form.formState.isSubmitting;

    requestClose.current = () => (write.isUncertain ? setConfirmClose(true) : guard.requestClose());

    const submit = async (values: TValues) => {
        try {
            const outcome = await write.attempt(values, send);
            if (!outcome.uncertain) onClose();
        } catch (error) {
            reportSettingsWriteError(error, {
                setFieldError: form.setError,
                setToast,
                fallback: "Data gagal disimpan. Coba lagi.",
                ...(codeField ? { conflictField: { field: codeField, message: DUPLICATE_CODE_MESSAGE } } : {}),
            });
        }
    };

    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{title}</SheetTitle>
                <SheetDescription>{description}</SheetDescription>
            </SheetHeader>
            <Form methods={form} noValidate onSubmit={form.handleSubmit(submit)} className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {write.isUncertain && <UncertainOutcomeNotice onCheck={() => invalidateKeys(qc, MASTER_DATA_DEPENDENTS)} />}
                    <fieldset disabled={write.isUncertain} className="flex flex-col gap-4">
                        {children}
                    </fieldset>
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={() => requestClose.current()} disabled={busy}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={busy}>
                        {busy ? "Menyimpan..." : write.isUncertain ? "Kirim Ulang" : submitLabel}
                    </Button>
                </SheetFooter>
            </Form>
            <DiscardDialog state={guard.discard} />
            <DiscardDialog state={guard.leave} />
            <CloseUncertainDialog open={confirmClose} onOpenChange={setConfirmClose} onClose={onClose} />
        </>
    );
}

function DiscardDialog({ state }: { state: { open: boolean; onOpenChange: (open: boolean) => void; onConfirm: () => void } }) {
    return (
        <ConfirmDialog
            open={state.open}
            onOpenChange={state.onOpenChange}
            title="Buang perubahan?"
            description="Perubahan yang belum disimpan akan hilang."
            confirmLabel="Buang"
            onConfirm={state.onConfirm}
        />
    );
}
