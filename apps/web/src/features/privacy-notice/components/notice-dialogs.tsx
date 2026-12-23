import { useState, type ReactNode } from "react";
import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import type { ResponsePrivacyNoticeStepDTO, ResponsePrivacyNoticeVersionDTO } from "@/lib/contract-types";
import { handleApiFormError } from "@/lib/utils/error";
import {
    RequestPrivacyNoticeRejectSchema,
    toRequestPrivacyNoticeReject,
    type RequestPrivacyNoticeRejectFormValues,
} from "@hris/shared/privacy-notice/decision.schema";
import { NOTICE_ACTION_ERRORS, permissionLabel } from "../privacy-notice.labels";
import { useActionPrivacyNotice } from "../use.privacy-notice";

export type NoticeDialogKind = "approve" | "reject" | "delete";

const FALLBACK_ERROR = "Aksi gagal dikirim. Coba lagi.";

/** The text of a refused action: the text of its code, else the API message (P-AC4, P-AC10). */
function actionErrorMessage(error: unknown): string {
    if (error instanceof ApiClientError) {
        const code = apiErrorCode(error);
        return (code !== undefined && NOTICE_ACTION_ERRORS[code]) || error.message || FALLBACK_ERROR;
    }
    return error instanceof Error && error.message ? error.message : FALLBACK_ERROR;
}

const ErrorAlert = ({ message }: { message: string | null }) =>
    message ? (
        <Alert variant="destructive">
            <AlertDescription>{message}</AlertDescription>
        </Alert>
    ) : null;

/** The step that waits for a decision, and whether it is the last one (the last approval publishes, BR7). */
export function currentStepOf(version: Pick<ResponsePrivacyNoticeVersionDTO, "steps">): { step: ResponsePrivacyNoticeStepDTO | undefined; isLast: boolean } {
    const waiting = version.steps.filter((step) => step.status === "WAITING").sort((a, b) => a.step_order - b.step_order)[0];
    const last = Math.max(0, ...version.steps.map((step) => step.step_order));
    return { step: waiting, isLast: waiting !== undefined && waiting.step_order === last };
}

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
                    setMessage(actionErrorMessage(error));
                    throw error;
                }
            }}
        >
            {children}
            <ErrorAlert message={message} />
        </ConfirmDialog>
    );
}

/** "Ajukan versi ini?": the step labels and the warning that the text becomes read-only (ui.md → Dialogs, P-AC2). */
export function NoticeSubmitDialog({
    open, onOpenChange, steps, onConfirm,
}: {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    steps: Array<{ step_order: number; approver_permission: string }>;
    onConfirm: () => Promise<void>;
}) {
    const flow = steps.map((step) => `${step.step_order}. ${permissionLabel(step.approver_permission)}`).join(" > ");
    return (
        <ConfirmDialog
            open={open}
            onOpenChange={onOpenChange}
            title="Ajukan versi ini?"
            description={`Alur peninjauan: ${flow || "belum ada langkah"}. Setelah diajukan, teks tidak bisa diubah sampai versi dikembalikan menjadi draf.`}
            confirmLabel="Ajukan"
            onConfirm={onConfirm}
        />
    );
}

type Props = {
    version: ResponsePrivacyNoticeVersionDTO;
    /** The dialog that is open, or null. The page owns it, so a refresh after a 409 never closes it. */
    open: NoticeDialogKind | null;
    onClose: () => void;
    /** A deleted draft has no page any more. */
    onDeleted: () => void;
};

/** The three dialogs of the version detail (privacy-notice/ui.md → Dialogs): approve, reject, delete a draft. */
export function NoticeDecisionDialogs({ version, open, onClose, onDeleted }: Props) {
    const { approve, remove } = useActionPrivacyNotice();
    const { step, isLast } = currentStepOf(version);
    const stepLabel = step ? `Langkah ${step.step_order}: ${permissionLabel(step.approver_permission)}` : "Langkah ini";
    return (
        <>
            <ConfirmWithError
                open={open === "approve"}
                onClose={onClose}
                title="Setujui langkah ini?"
                description={`${stepLabel}.${isLast ? " Versi akan dipublikasikan dan karyawan diberi tahu." : ""}`}
                confirmLabel="Setujui"
                run={() => approve.mutateAsync(version.id)}
            />
            <ConfirmWithError
                open={open === "delete"}
                onClose={onClose}
                title="Hapus draf ini?"
                description={`Draf "${version.title}" akan dihapus.`}
                confirmLabel="Hapus Draf"
                cancelLabel="Kembali"
                run={async () => {
                    await remove.mutateAsync(version.id);
                    onDeleted();
                }}
            />
            <RejectDialog version={version} open={open === "reject"} onClose={onClose} />
        </>
    );
}

function RejectDialog({ version, open, onClose }: { version: ResponsePrivacyNoticeVersionDTO; open: boolean; onClose: () => void }) {
    const { reject } = useActionPrivacyNotice();
    const [message, setMessage] = useState<string | null>(null);
    const form = useForm<RequestPrivacyNoticeRejectFormValues>({
        resolver: zodResolver(RequestPrivacyNoticeRejectSchema),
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
            await reject.mutateAsync({ id: version.id, body: toRequestPrivacyNoticeReject(RequestPrivacyNoticeRejectSchema.parse(values)) });
            close();
        } catch (error) {
            if (handleApiFormError(error, form.setError)) return;
            setMessage(actionErrorMessage(error));
        }
    });

    return (
        <Dialog open={open} onOpenChange={(next) => !next && !reject.isPending && close()}>
            <DialogContent className="sm:max-w-md">
                <DialogHeader>
                    <DialogTitle>Tolak versi ini?</DialogTitle>
                    <DialogDescription>Versi kembali menjadi draf. Alasan wajib diisi.</DialogDescription>
                </DialogHeader>
                <Form methods={form} onSubmit={onSubmit} noValidate className="space-y-4">
                    <TextareaForm control={form.control} name="reason" label="Alasan" required maxLength={500} error={form.formState.errors.reason} />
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
