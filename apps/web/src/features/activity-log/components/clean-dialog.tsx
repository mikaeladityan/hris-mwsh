import { useEffect, useRef, useState } from "react";
import { Loader2, Trash2 } from "lucide-react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { handleApiFormError } from "@/lib/utils/error";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Label } from "@/components/ui/label";
import { Form } from "@/components/ui/form/main";
import { InputForm } from "@/components/ui/form/input";
import { useActionCleanActivityLogs, useCleanStatus } from "../use.activity-log";
import { z } from "zod";
import { RequestActivityLogSchema } from "@hris/shared/activity-log/activity-log.schema";
import type { RequestActivityLogDTO } from "../activity-log.schema";

const DAY_PRESETS = [365, 730, 1095];
const MIN_DAYS = 365;
const MAX_DAYS = 36500;
const DEFAULT_DAYS = 365;

type Props = {
    open: boolean;
    onClose: () => void;
};

// Form-only messages: the field is replaced, so the shared "days minimal/maksimal" checks do not run first.
const FormSchema = RequestActivityLogSchema.extend({
    days: z
        .number({ message: "Minimal 365 hari" })
        .int("Minimal 365 hari")
        .min(MIN_DAYS, "Minimal 365 hari")
        .max(MAX_DAYS, "Maksimal 36500 hari"),
});
type FormDTO = z.infer<typeof FormSchema>;

const EMPTY: FormDTO = { mode: "olderThan", days: DEFAULT_DAYS };

export function CleanActivityLogDialog({ open, onClose }: Props) {
    const { mutate, isPending, jobId, resetJob } = useActionCleanActivityLogs();
    const { data: pollData } = useCleanStatus(jobId);

    const form = useForm<FormDTO>({
        resolver: zodResolver(FormSchema),
        defaultValues: EMPTY,
    });

    const days = form.watch("days") ?? DEFAULT_DAYS;

    const jobState = pollData?.status;
    const deletedCount = pollData?.deleted ?? 0;
    const isProcessing = jobState === "waiting" || jobState === "active";
    const terminalHandled = useRef(false);
    const [confirmOpen, setConfirmOpen] = useState(false);
    const [pendingDays, setPendingDays] = useState<number | null>(null);

    useEffect(() => {
        if (!jobId || !jobState || terminalHandled.current) return;
        if (jobState === "completed" || jobState === "failed") {
            terminalHandled.current = true;
        }
    }, [jobId, jobState]);

    const close = () => {
        if (isProcessing) return; // Block close while processing
        form.reset(EMPTY);
        terminalHandled.current = false;
        resetJob();
        onClose();
    };

    // Validation passed: ask for confirmation first. Nothing is sent until the confirm.
    const onSubmit = (data: FormDTO) => {
        setPendingDays(data.days);
        setConfirmOpen(true);
    };

    // A second confirm click during the dialog close animation must not send a second clean.
    const confirmClean = () => {
        if (!confirmOpen || pendingDays === null) return;
        terminalHandled.current = false;
        const payload: RequestActivityLogDTO = { mode: "olderThan", days: pendingDays };

        mutate(payload, {
            onError: (err) => handleApiFormError(err, form.setError),
        });
    };

    const isCompleted = jobState === "completed";

    return (
        <Dialog open={open} onOpenChange={(v) => !v && close()}>
            <DialogContent
                className="max-w-md"
                onInteractOutside={(e) => isProcessing && e.preventDefault()}
                onEscapeKeyDown={(e) => isProcessing && e.preventDefault()}
            >
                <Form methods={form} onSubmit={form.handleSubmit(onSubmit)} noValidate className="flex flex-col gap-4">
                    <DialogHeader>
                        <DialogTitle className="flex items-center gap-2">
                            <Trash2 className="size-5 text-destructive" /> Bersihkan Log Aktivitas
                        </DialogTitle>
                        <DialogDescription>
                            Pembersihan berjalan asinkron di latar belakang.
                        </DialogDescription>
                    </DialogHeader>

                    {isCompleted ? (
                        <div className="rounded-md border border-success/25 bg-success/10 p-4 text-sm text-success">
                            Selesai — <strong>{deletedCount}</strong> log dihapus.
                        </div>
                    ) : isProcessing ? (
                        <div className="flex items-center gap-3 rounded-md border border-border bg-muted/40 p-4 text-sm">
                            <Loader2 className="size-4 animate-spin text-primary" />
                            <span>
                                Memproses pembersihan… <span className="text-muted-foreground">({jobState ?? "waiting"})</span>
                            </span>
                        </div>
                    ) : (
                        <div className="flex flex-col gap-2">
                            <span className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground">
                                Hapus log lebih lama dari:
                            </span>
                            <div className="flex gap-2">
                                {DAY_PRESETS.map((d) => (
                                    <Button
                                        key={d}
                                        type="button"
                                        size="sm"
                                        variant={days === d ? "default" : "outline"}
                                        onClick={() => form.setValue("days", d, { shouldValidate: true })}
                                        className="text-xs"
                                    >
                                        {d} hari
                                    </Button>
                                ))}
                            </div>
                            <Label
                                htmlFor="days"
                                className="text-[10px] font-bold uppercase tracking-wider text-muted-foreground mt-2"
                            >
                                Atau jumlah hari kustom
                            </Label>
                            <InputForm
                                control={form.control}
                                name="days"
                                type="number"
                                min={MIN_DAYS}
                                max={MAX_DAYS}
                                className="h-9 w-32 text-xs"
                                error={form.formState.errors.days}
                            />
                            <p className="text-xs text-muted-foreground mt-1">
                                Log 365 hari terakhir selalu disimpan.
                            </p>
                        </div>
                    )}

                    <DialogFooter className="mt-2">
                        <Button type="button" variant="ghost" onClick={close} disabled={isProcessing}>
                            {isCompleted ? "Tutup" : "Batal"}
                        </Button>
                        {!isCompleted ? (
                            <Button type="submit" variant="destructive" disabled={isPending || isProcessing}>
                                {(isPending || isProcessing) && (
                                    <Loader2 className="size-4 animate-spin mr-2" />
                                )}
                                Bersihkan
                            </Button>
                        ) : null}
                    </DialogFooter>
                </Form>
            </DialogContent>
            <ConfirmDialog
                open={confirmOpen}
                onOpenChange={setConfirmOpen}
                title={`Hapus log lebih lama dari ${pendingDays ?? days} hari?`}
                description="Log yang sudah dihapus tidak dapat dikembalikan."
                confirmLabel="Bersihkan"
                cancelLabel="Batal"
                variant="destructive"
                onConfirm={confirmClean}
            />
        </Dialog>
    );
}
