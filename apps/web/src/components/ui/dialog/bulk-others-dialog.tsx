import { useLayoutEffect, useRef, useState } from "react";
import type { RowSelectionState } from "@tanstack/react-table";
import type { z } from "zod";
import { zodResolver } from "@hookform/resolvers/zod";
import { useForm, useWatch } from "react-hook-form";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle, DialogTrigger } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { SelectForm } from "@/components/ui/form/select";
import { formatNumber } from "@/lib/utils";
import { handleApiFormError } from "@/lib/utils/error";

const OPTIONS = [
    { value: "KEEP", label: "Pertahankan Nilai" },
    { value: "ACTIVE", label: "Aktif" },
    { value: "INACTIVE", label: "Nonaktif" },
];

interface BulkOthersFormValues {
    slugs: string[];
    is_others: "KEEP" | "ACTIVE" | "INACTIVE";
}

interface Props {
    schema: z.ZodType<BulkOthersFormValues, BulkOthersFormValues>;
    itemLabel: string;
    selection: RowSelectionState;
    slugs: string[];
    selectedCount: number;
    currentValue?: boolean | "mixed";
    isPending: boolean;
    isFetching: boolean;
    onApply: (slugs: string[], isOthers: boolean) => Promise<unknown>;
}

interface SelectionSnapshot {
    selection: RowSelectionState;
    scope: string;
    initialValue: BulkOthersFormValues["is_others"];
}

export function BulkOthersDialog({ schema, itemLabel, selection, slugs, selectedCount, currentValue, isPending, isFetching, onApply }: Props) {
    const [snapshot, setSnapshot] = useState<SelectionSnapshot | null>(null);
    const activeSnapshot = useRef<SelectionSnapshot | null>(null);
    const submitting = useRef(false);
    const form = useForm<BulkOthersFormValues>({
        resolver: zodResolver(schema),
        defaultValues: { slugs: [], is_others: "KEEP" },
    });
    const value = useWatch({ control: form.control, name: "is_others" });
    const scope = JSON.stringify([...slugs].sort());
    const open = snapshot !== null && snapshot.selection === selection && snapshot.scope === scope;
    const busy = isPending || form.formState.isSubmitting;
    const canOpen = slugs.length > 0 && !isFetching && !busy;
    const scopeCount = slugs.length === selectedCount
        ? formatNumber(slugs.length)
        : `${formatNumber(slugs.length)} dari ${formatNumber(selectedCount)}`;

    // Discard the draft when the user leaves its selection, even if they return to the same page.
    if (snapshot && !open) setSnapshot(null);

    useLayoutEffect(() => {
        activeSnapshot.current = open ? snapshot : null;
        return () => { activeSnapshot.current = null; };
    }, [open, snapshot]);

    function closeDialog() {
        activeSnapshot.current = null;
        setSnapshot(null);
    }

    function handleOpenChange(nextOpen: boolean) {
        if (busy || submitting.current) return;
        if (!nextOpen) {
            closeDialog();
            return;
        }
        if (!canOpen) return;
        const initialValue = currentValue === true ? "ACTIVE" : currentValue === false ? "INACTIVE" : "KEEP";
        form.reset({ slugs: [...slugs], is_others: initialValue });
        setSnapshot({ selection, scope, initialValue });
    }

    async function submit({ slugs: submittedSlugs, is_others }: BulkOthersFormValues) {
        if (!snapshot || activeSnapshot.current !== snapshot || submitting.current || isPending || isFetching) return;
        if (is_others === "KEEP" || is_others === snapshot.initialValue) return;

        submitting.current = true;
        try {
            await onApply(submittedSlugs, is_others === "ACTIVE");
            if (activeSnapshot.current === snapshot) closeDialog();
        } catch (error) {
            if (activeSnapshot.current !== snapshot) return;
            handleApiFormError(error, (path, issue) => {
                form.setError(path === "is_others" ? "is_others" : "root.server", issue);
            }, {
                onUnmappedIssue: (message) => form.setError("root.server", { type: "server", message }),
            });
        } finally {
            submitting.current = false;
        }
    }

    return (
        <Dialog open={open} onOpenChange={handleOpenChange}>
            <DialogTrigger asChild>
                <Button type="button" variant="outline" size="sm" disabled={!canOpen}>Ubah Others</Button>
            </DialogTrigger>
            {slugs.length === 0 && <span className="text-xs text-muted-foreground">Pilih {itemLabel} di halaman ini.</span>}

            <DialogContent className="sm:max-w-md" showCloseButton={false}>
                <DialogHeader>
                    <DialogTitle>Ubah Others</DialogTitle>
                    <DialogDescription>Perubahan berlaku untuk {scopeCount} {itemLabel} terpilih di halaman ini.</DialogDescription>
                </DialogHeader>

                <Form methods={form} onSubmit={form.handleSubmit(submit)} className="space-y-4">
                    <SelectForm
                        name="is_others"
                        label="Nilai Others"
                        placeholder="Pilih nilai Others"
                        options={OPTIONS}
                        error={form.formState.errors.is_others}
                        onValueChange={() => form.clearErrors()}
                        disabled={busy}
                    />
                    {form.formState.errors.root?.server?.message && (
                        <p role="alert" className="text-sm text-destructive">{form.formState.errors.root.server.message}</p>
                    )}
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={busy} onClick={() => handleOpenChange(false)}>
                            Batal
                        </Button>
                        <Button type="submit" variant="success" disabled={!open || busy || isFetching || value === "KEEP" || value === snapshot?.initialValue}>
                            {busy ? "Menyimpan..." : "Simpan"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
