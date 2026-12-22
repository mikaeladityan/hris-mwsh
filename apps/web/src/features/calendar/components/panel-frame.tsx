import type { FormEvent, ReactNode } from "react";
import type { FieldValues, UseFormReturn } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { SheetDescription, SheetFooter, SheetHeader, SheetTitle } from "@/components/ui/sheet";
import { usePanelGuard } from "@/hooks/use-panel-guard";

interface FrameProps<TValues extends FieldValues> {
    title: string;
    description: string;
    form: UseFormReturn<TValues>;
    onSubmit: (event: FormEvent) => void;
    submitLabel: string;
    pending: boolean;
    /** Edit keeps Simpan off until a field changes. */
    submitDisabled?: boolean;
    formMessage: string | null;
    onClose: () => void;
    children: ReactNode;
}

/** Header, fields area, footer, and the "Buang perubahan?" guard (DS-O05) that every calendar side panel shares. */
export function PanelFrame<TValues extends FieldValues>({
    title, description, form, onSubmit, submitLabel, pending, submitDisabled = false, formMessage, onClose, children,
}: FrameProps<TValues>) {
    const guard = usePanelGuard({ dirty: form.formState.isDirty, onClose });
    return (
        <>
            <SheetHeader className="border-b border-border p-4 pr-12">
                <SheetTitle className="text-base font-bold text-foreground">{title}</SheetTitle>
                <SheetDescription className="text-xs">{description}</SheetDescription>
            </SheetHeader>
            <Form methods={form} onSubmit={onSubmit} noValidate className="flex min-h-0 flex-1 flex-col">
                <div className="flex flex-1 flex-col gap-4 overflow-y-auto p-4">
                    {formMessage && (
                        <Alert variant="destructive">
                            <AlertDescription>{formMessage}</AlertDescription>
                        </Alert>
                    )}
                    {children}
                </div>
                <SheetFooter className="flex-row justify-end gap-2 border-t border-border p-4">
                    <Button type="button" variant="outline" onClick={guard.requestClose} disabled={pending}>
                        Batal
                    </Button>
                    <Button type="submit" className="font-bold" disabled={pending || submitDisabled}>
                        {pending ? "Menyimpan..." : submitLabel}
                    </Button>
                </SheetFooter>
            </Form>
            {[guard.discard, guard.leave].map((state, index) => (
                <ConfirmDialog
                    key={index}
                    open={state.open}
                    onOpenChange={state.onOpenChange}
                    title="Buang perubahan?"
                    description="Perubahan yang belum disimpan akan hilang."
                    confirmLabel="Buang"
                    onConfirm={state.onConfirm}
                />
            ))}
        </>
    );
}
