import { useState, type FormEvent } from "react";
import type { FieldValues, Path, UseFormReturn } from "react-hook-form";
import { useSetAtom } from "jotai";
import type { CommandOutcomeResult } from "@/hooks/use-command-outcome";
import { ApiClientError, ApiOutcomeUnknownError, apiErrorCode } from "@/lib/api-error";
import { classifyMutationOutcome } from "@/lib/mutation-outcome";
import { handleApiFormError } from "@/lib/utils/error";
import { errorAtom } from "@/shared/store";

export const SESSION_CHANGED_MESSAGE = "Sesi berubah sebelum data dikirim. Muat ulang halaman, lalu coba lagi.";

/** The part of a session command write hook that the submit flow reads. */
export interface SubmitWrite<TCommand, TResponse> {
    submit: (command: TCommand) => Promise<CommandOutcomeResult<TResponse>>;
    resend: () => Promise<CommandOutcomeResult<TResponse>>;
    settle: () => boolean;
    periksaData: () => Promise<void>;
    uncertain: boolean;
    lockedByOther: boolean;
    isSaving: boolean;
}

interface Options<TValues extends FieldValues, TCommand, TResponse> {
    form: UseFormReturn<TValues>;
    write: SubmitWrite<TCommand, TResponse>;
    /** Builds the wire command from the validated form values. */
    toCommand: (values: TValues) => TCommand;
    /** Runs after a confirmed save, also after a replay answer (a 201 with the first result). */
    onSent: (response: TResponse) => Promise<void> | void;
    /** The toast text for an error without a message. */
    failedMessage: string;
    /** A 409 that is not a key problem shows on this field. Without it, the 409 shows as a toast. */
    conflictField?: Path<TValues>;
    /** A 422 without field details (a rule answer) shows on this field. Without it, the 422 shows as a toast. */
    unprocessableField?: Path<TValues>;
    /** A 403 shows in the form with this text (or the server text). Without it, the 403 shows as a toast. */
    forbiddenMessage?: string;
}

/**
 * The submit flow of a create form that sends a session command: one `submit` handler, error mapping, the uncertain
 * state with "Kirim Ulang", and the form message. A lost answer resends the stored attempt; it never builds a new key
 * (FS12, DS-M07). Call it in the component that stays mounted while the form shows.
 */
export function useSubmitFlow<TValues extends FieldValues, TCommand, TResponse>(options: Options<TValues, TCommand, TResponse>) {
    const { form, write, toCommand, onSent, failedMessage, conflictField, unprocessableField, forbiddenMessage } = options;
    const setErr = useSetAtom(errorAtom);
    const [formMessage, setFormMessage] = useState<string | null>(null);

    const reportError = (error: unknown) => {
        if (error instanceof ApiOutcomeUnknownError && error.reason === "identity") return setErr({ message: SESSION_CHANGED_MESSAGE });
        if (classifyMutationOutcome(error) === "uncertain") return;
        write.settle();
        if (forbiddenMessage !== undefined && error instanceof ApiClientError && error.status === 403) {
            return setFormMessage(error.message || forbiddenMessage);
        }
        const unmapped: string[] = [];
        if (handleApiFormError(error, form.setError, { onUnmappedIssue: (message) => unmapped.push(message) })) {
            if (unmapped.length > 0) setFormMessage(unmapped.join(" "));
            return;
        }
        // Another 409 is a key problem, not a field problem.
        if (conflictField && error instanceof ApiClientError && error.status === 409 && apiErrorCode(error) !== "IDEMPOTENCY_KEY_REUSED") {
            return form.setError(conflictField, { type: "server", message: error.message });
        }
        if (unprocessableField && error instanceof ApiClientError && error.status === 422) {
            return form.setError(unprocessableField, { type: "server", message: error.message });
        }
        setErr({ message: error instanceof Error && error.message ? error.message : failedMessage });
    };

    const run = async (send: () => Promise<CommandOutcomeResult<TResponse>>) => {
        setFormMessage(null);
        try {
            const result = await send();
            if (result.sent) await onSent(result.response);
        } catch (error) {
            reportError(error);
        }
    };

    const submitForm = form.handleSubmit((values) => run(() => write.submit(toCommand(values))));
    const onSubmit = (event: FormEvent) => {
        if (!write.uncertain) return submitForm(event);
        event.preventDefault();
        return run(write.resend);
    };

    return {
        onSubmit,
        formMessage,
        uncertain: write.uncertain,
        lockedByOther: write.lockedByOther,
        isSaving: write.isSaving,
        /** The fieldset of the fields is disabled while this is true. */
        readOnly: write.uncertain || write.lockedByOther,
        periksaData: write.periksaData,
        /** The label of the submit button. */
        submitLabel: write.isSaving ? "Menyimpan..." : write.uncertain ? "Kirim Ulang" : "Simpan",
    };
}

export type SubmitFlow = ReturnType<typeof useSubmitFlow>;
