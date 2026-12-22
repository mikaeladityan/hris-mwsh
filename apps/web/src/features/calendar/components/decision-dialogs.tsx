import { useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponseCalendarChangeDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestCalendarChangeRejectSchema,
    toRequestCalendarChangeReject,
    type RequestCalendarChangeRejectFormValues,
} from "@hris/shared/calendar/decision.schema";
import { CHANGE_DECISION_ERRORS } from "../calendar.labels";
import { useActionCalendarChange } from "../use.calendar";

export type DecisionKind = "approve" | "reject" | "cancel";

const FALLBACK_ERROR = "Keputusan gagal dikirim. Coba lagi.";

/** The text of a refused decision: the text of its 409 code, else the API message (C-AC14). */
function decisionErrorMessage(error: unknown): string {
    if (error instanceof ApiClientError) {
        const code = apiErrorCode(error);
        return (code !== undefined && CHANGE_DECISION_ERRORS[code]) || error.message || FALLBACK_ERROR;
    }
    return error instanceof Error && error.message ? error.message : FALLBACK_ERROR;
}

const ErrorAlert = ({ message }: { message: string | null }) =>
    message ? (
        <Alert variant="destructive">
            <AlertDescription>{message}</AlertDescription>
        </Alert>
    ) : null;

type Props = {
    change: ResponseCalendarChangeDTO;
    /** The dialog that is open, or null. The page owns it, so a refresh after a 409 never closes it. */
    open: DecisionKind | null;
    onClose: () => void;
};

/**
 * The three decision dialogs of the request detail (calendar/ui.md → Dialogs). Approve and cancel confirm; reject asks the
 * optional reason. A refused answer shows an `Alert` in the dialog and keeps it open (DS-M01, C-AC14).
 */
export function DecisionDialogs({ change, open, onClose }: Props) {
    return (
        <>
            <ApproveDialog change={change} open={open === "approve"} onClose={onClose} />
            <RejectDialog change={change} open={open === "reject"} onClose={onClose} />
            <CancelDialog change={change} open={open === "cancel"} onClose={onClose} />
        </>
    );
}

type DialogProps = { change: ResponseCalendarChangeDTO; open: boolean; onClose: () => void };

/** One confirm dialog that runs `run`; a refusal stays in the dialog as an alert and is thrown on so the dialog stays open. */
function ConfirmWithError({
    open, onClose, title, description, confirmLabel, cancelLabel, run, children,
}: {
    open: boolean;
    onClose: () => void;
    title: string;
    description: string;
    confirmLabel: string;
    cancelLabel?: string;
    run: () => Promise<unknown>;
    children?: ReactNode;
}) {
    const [message, setMessage] = useState<string | null>(null);
    return (
        <ConfirmDialog
            open={open}
            onOpenChange={(next) => {
                setMessage(null);
                if (!next) onClose();
            }}
            title={title}
            description={description}
            confirmLabel={confirmLabel}
            cancelLabel={cancelLabel}
            onConfirm={async () => {
                setMessage(null);
                try {
                    await run();
                } catch (error) {
                    setMessage(decisionErrorMessage(error));
                    throw error;
                }
            }}
        >
            {children}
            <ErrorAlert message={message} />
        </ConfirmDialog>
    );
}

function ApproveDialog({ change, open, onClose }: DialogProps) {
    const { approve } = useActionCalendarChange();
    return (
        <ConfirmWithError
            open={open}
            onClose={onClose}
            title="Setujui perubahan kalender?"
            description={`${change.item_count} item akan diterapkan ke kalender ${change.calendar.name}. Keputusan ini tidak bisa dibatalkan.`}
            confirmLabel="Setujui"
            run={() => approve.mutateAsync(change.id)}
        />
    );
}

function CancelDialog({ change, open, onClose }: DialogProps) {
    const { cancel } = useActionCalendarChange();
    return (
        <ConfirmWithError
            open={open}
            onClose={onClose}
            title="Batalkan permintaan?"
            description={`Permintaan perubahan untuk kalender ${change.calendar.name} akan dibatalkan.`}
            confirmLabel="Batalkan Permintaan"
            cancelLabel="Kembali"
            run={() => cancel.mutateAsync(change.id)}
        />
    );
}

function RejectDialog({ change, open, onClose }: DialogProps) {
    const { reject } = useActionCalendarChange();
    const [message, setMessage] = useState<string | null>(null);
    const form = useForm<RequestCalendarChangeRejectFormValues>({
        resolver: zodResolver(RequestCalendarChangeRejectSchema),
        defaultValues: { reason: "" },
    });
    const close = () => {
        form.reset();
        setMessage(null);
        onClose();
    };

    const onSubmit = form.handleSubmit(async (values) => {
        setMessage(null);
        try {
            await reject.mutateAsync({ id: change.id, body: toRequestCalendarChangeReject(RequestCalendarChangeRejectSchema.parse(values)) });
            close();
        } catch (error) {
            if (handleApiFormError(error, form.setError)) return;
            setMessage(decisionErrorMessage(error));
        }
    });

    return (
        <Dialog open={open} onOpenChange={(next) => !next && !reject.isPending && close()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>Tolak perubahan kalender?</DialogTitle>
                    <DialogDescription>{`Permintaan untuk kalender ${change.calendar.name} akan ditolak. Alasan boleh dikosongkan.`}</DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} noValidate className="space-y-4">
                    <TextareaForm control={form.control} name="reason" label="Alasan" maxLength={500} error={form.formState.errors.reason} />
                    <ErrorAlert message={message} />
                    <DialogFooter>
                        <Button type="button" variant="outline" size="sm" onClick={close} disabled={reject.isPending}>
                            Batal
                        </Button>
                        <Button type="submit" variant="destructive" size="sm" className="font-bold" disabled={reject.isPending}>
                            {reject.isPending ? "Memproses..." : "Tolak"}
                        </Button>
                    </DialogFooter>
                </Form>
            </DialogContent>
        </Dialog>
    );
}
