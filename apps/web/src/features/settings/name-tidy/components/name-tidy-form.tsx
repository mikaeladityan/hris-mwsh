import { useState, type FormEvent } from "react";
import { zodResolver } from "@hookform/resolvers/zod";
import { useQueryClient } from "@tanstack/react-query";
import { NAME_TIDY_MAX_WORDS, parseFixedWordLines } from "@hris/shared/settings/name-tidy.schema";
import { format } from "date-fns";
import { useSetAtom } from "jotai";
import { useForm } from "react-hook-form";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { DatePickerForm } from "@/components/ui/form/date-picker";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { TextareaForm } from "@/components/ui/form/text.area";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Textarea } from "@/components/ui/textarea";
import { invalidateKeys } from "@/features/rbac/rbac-keys";
import { UncertainOutcomeNotice } from "@/features/settings/components/uncertain-outcome";
import { useFormParameterVersion, useParameterDetail, type VersionSlot } from "@/features/settings/parameter/use.parameter";
import { SESSION_CHANGED_MESSAGE, writeAnswer } from "@/features/settings/settings-command";
import { SETTINGS_KEYS } from "@/features/settings/settings-keys";
import { ACT_AS_BLOCKED_MESSAGE, ApiClientError, apiErrorCode } from "@/lib/api-error";
import { errorAtom } from "@/shared/store";
import {
    NAME_TIDY_KEY,
    NameTidyPageFormSchema,
    nameTidyFormDefaults,
    parseNameTidyValue,
    splitNameTidyIssues,
    toNameTidyBody,
    type NameTidyFormInput,
    type NameTidyValue,
} from "../name-tidy.form";
import {
    NAME_TIDY_CONFLICT,
    NAME_TIDY_FORBIDDEN,
    NAME_TIDY_FORM_ERROR,
    NAME_TIDY_LIMIT_HELP,
    NAME_TIDY_REFRESH_ERROR,
    NAME_TIDY_SAVE_FAILED,
    NAME_TIDY_WORDS_HELP,
    NAME_TIDY_WORDS_NOTE,
} from "../name-tidy.labels";

/**
 * Region "Form": the maker form. It waits for the catalog entry (the earliest start date) before it mounts the fields.
 * The attempt slot comes from the page, which stays mounted when a read fails, so a lost answer keeps its key and
 * body for "Kirim Ulang" (FS12).
 */
export function NameTidyForm({ current, slot }: { current: NameTidyValue | null; slot: VersionSlot }) {
    const detail = useParameterDetail(NAME_TIDY_KEY);
    if (detail.isLoading) return <Skeleton className="h-72 w-full" />;
    // Without data the form cannot mount. After a failed re-read the last data stays: the form keeps its draft and the
    // error shows beside it.
    if (!detail.data) return <DetailError message={NAME_TIDY_FORM_ERROR} onRetry={() => void detail.refetch()} />;
    return (
        <div className="flex flex-col gap-5">
            {detail.isError && <DetailError message={NAME_TIDY_REFRESH_ERROR} onRetry={() => void detail.refetch()} />}
            <NameTidyFormBody current={current} earliest={detail.data.earliest_effective_from} slot={slot} />
        </div>
    );
}

function DetailError({ message, onRetry }: { message: string; onRetry: () => void }) {
    return (
        <Alert variant="destructive">
            <AlertDescription className="flex flex-wrap items-center gap-3">
                <span>{message}</span>
                <Button type="button" variant="outline" size="sm" onClick={onRetry}>
                    Coba Lagi
                </Button>
            </AlertDescription>
        </Alert>
    );
}

function NameTidyFormBody({ current, earliest, slot }: { current: NameTidyValue | null; earliest: string; slot: VersionSlot }) {
    const qc = useQueryClient();
    const setError = useSetAtom(errorAtom);
    const write = useFormParameterVersion(slot);
    const [formMessage, setFormMessage] = useState<string | null>(null);
    const [confirmReset, setConfirmReset] = useState(false);

    const restored = parseNameTidyValue(write.attempt?.payload.body.value);
    const initial: NameTidyFormInput = {
        ...nameTidyFormDefaults(restored ?? current, write.attempt?.payload.body.effective_from ?? earliest),
        reason: write.attempt?.payload.body.reason ?? "",
    };
    const form = useForm<NameTidyFormInput>({ resolver: zodResolver(NameTidyPageFormSchema), defaultValues: initial });
    const { errors, isDirty } = form.formState;
    const wordCount = parseFixedWordLines(form.watch("fixed_words") ?? "").words.length;

    const reportError = (error: unknown) => {
        const answer = writeAnswer(error);
        if (answer === "uncertain") return;
        if (answer === "identity") return setError({ message: SESSION_CHANGED_MESSAGE, details: [] });
        write.settle();
        const issues = splitNameTidyIssues(error, parseFixedWordLines(form.getValues("fixed_words")).lines);
        if (issues) {
            for (const field of issues.fields) form.setError(field.name, { type: "server", message: field.message });
            if (issues.form.length > 0) setFormMessage(issues.form.join(" "));
            return;
        }
        if (error instanceof ApiClientError) {
            if (apiErrorCode(error) === "ACT_AS_BLOCKED") return setError({ message: ACT_AS_BLOCKED_MESSAGE, details: [] });
            if (error.status === 403) return setError({ message: NAME_TIDY_FORBIDDEN, details: [] });
            if (error.status === 409) {
                invalidateKeys(qc, [SETTINGS_KEYS.parameter]);
                return setError({ message: NAME_TIDY_CONFLICT, details: [] });
            }
        }
        setError({ message: error instanceof Error ? error.message : NAME_TIDY_SAVE_FAILED, details: [] });
    };

    const run = async (send: () => ReturnType<typeof write.resend>, saved?: NameTidyFormInput) => {
        setFormMessage(null);
        try {
            const outcome = await send();
            if (outcome.sent && saved) form.reset({ ...saved, reason: "" });
        } catch (error) {
            reportError(error);
        }
    };

    const uncertain = write.uncertain;
    const submitForm = form.handleSubmit((values) => run(() => write.submit({ key: NAME_TIDY_KEY, body: toNameTidyBody(values) }), values));
    // An uncertain form resends the stored attempt with the same key; the fields stay read-only. A successful
    // resend resets the form from the payload that was sent, not from the fields (the attempt is gone by then).
    const onSubmit = (event: FormEvent) => {
        if (!uncertain) return submitForm(event);
        event.preventDefault();
        const body = write.attempt?.payload.body;
        const sent = parseNameTidyValue(body?.value);
        return run(write.resend, body && sent ? nameTidyFormDefaults(sent, body.effective_from) : undefined);
    };

    const pending = write.isSaving || form.formState.isSubmitting;
    // The fields and "Setel Ulang" stay locked from the click until the answer is certain: a late answer must not
    // overwrite an edit, and a reset must not change what "Kirim Ulang" sends (FS12).
    const locked = pending || uncertain;
    const submitLabel = pending ? "Menyimpan..." : uncertain ? "Kirim Ulang" : "Simpan";
    const resetToCurrent = () => {
        form.reset(nameTidyFormDefaults(current, earliest));
        setFormMessage(null);
        setConfirmReset(false);
    };

    return (
        <Form methods={form} noValidate onSubmit={onSubmit} className="flex flex-col gap-5">
            {uncertain && <UncertainOutcomeNotice onCheck={() => void write.periksaData()} />}
            {formMessage && (
                <Alert variant="destructive">
                    <AlertDescription>{formMessage}</AlertDescription>
                </Alert>
            )}
            <fieldset disabled={locked} className="flex flex-col gap-5">
                <section aria-labelledby="name-tidy-rules-heading" className="flex flex-col gap-4 rounded-md border border-border bg-card p-4">
                    <h3 id="name-tidy-rules-heading" className="text-sm font-semibold text-foreground">
                        Aturan
                    </h3>
                    <div className="flex flex-col gap-1">
                        {/* No raw `maxLength`: it counts UTF-16 units and would cut a valid list. The schema counts words and letters. */}
                        <Label htmlFor="fixed_words" className="block text-[10px] font-extrabold uppercase text-muted-foreground">
                            Kata pengecualian
                        </Label>
                        <Textarea
                            id="fixed_words"
                            rows={6}
                            spellCheck={false}
                            aria-invalid={errors.fixed_words ? true : undefined}
                            aria-describedby={["fixed-words-help", "fixed-words-count", errors.fixed_words ? "fixed_words-error" : undefined]
                                .filter(Boolean)
                                .join(" ")}
                            className="min-h-25 border-border text-sm shadow-none focus-visible:ring-1 focus-visible:ring-primary/40"
                            {...form.register("fixed_words")}
                        />
                        {errors.fixed_words?.message && (
                            <p id="fixed_words-error" className="mt-1 text-xs text-destructive">
                                {errors.fixed_words.message}
                            </p>
                        )}
                        <p id="fixed-words-count" className="text-xs text-muted-foreground">
                            {wordCount} dari {NAME_TIDY_MAX_WORDS} kata
                        </p>
                        <p id="fixed-words-help" className="text-xs text-muted-foreground">
                            {NAME_TIDY_WORDS_HELP}
                        </p>
                        <p className="text-xs text-muted-foreground">{NAME_TIDY_WORDS_NOTE}</p>
                    </div>
                    <div className="flex flex-col gap-1">
                        <InputForm
                            name="short_capitals_max_letters"
                            control={form.control}
                            label="Batas huruf kapital pendek"
                            inputMode="numeric"
                            aria-describedby="short-capitals-help"
                            error={errors.short_capitals_max_letters}
                        />
                        <p id="short-capitals-help" className="text-xs text-muted-foreground">
                            {NAME_TIDY_LIMIT_HELP}
                        </p>
                    </div>
                </section>
                <section aria-labelledby="name-tidy-period-heading" className="flex flex-col gap-3 rounded-md border border-border bg-card p-4">
                    <h3 id="name-tidy-period-heading" className="text-sm font-semibold text-foreground">
                        Periode
                    </h3>
                    <div className="grid gap-4 sm:grid-cols-2">
                        <DatePickerForm
                            name="effective_from"
                            control={form.control}
                            label="Berlaku Mulai"
                            required
                            error={errors.effective_from}
                            isDateDisabled={(date) => format(date, "yyyy-MM-dd") < earliest}
                        />
                        <TextareaForm name="reason" control={form.control} label="Alasan" required maxLength={500} rows={3} error={errors.reason} />
                    </div>
                </section>
            </fieldset>
            <div className="flex justify-end gap-2">
                <Button type="button" variant="ghost" disabled={locked} onClick={() => (isDirty ? setConfirmReset(true) : resetToCurrent())}>
                    Setel Ulang
                </Button>
                <Button type="submit" className="font-bold" disabled={pending}>
                    {submitLabel}
                </Button>
            </div>
            <ConfirmDialog
                open={confirmReset}
                onOpenChange={setConfirmReset}
                title="Buang perubahan?"
                description="Perubahan yang belum disimpan akan hilang."
                confirmLabel="Buang"
                onConfirm={resetToCurrent}
            />
        </Form>
    );
}
