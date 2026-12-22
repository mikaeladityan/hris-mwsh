import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { ApiClientError, apiErrorCode } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { USERNAME_HELPER_TEXT } from "@hris/shared/lib/username";
import { RequestMeUsernameSchema, toRequestMeUsername, type RequestMeUsernameFormValues } from "@hris/shared/me/me.schema";
import { useFormMeUsername } from "../use.me-username";

type Props = {
    /** `me.account.username`: null or absent when the account has none yet (BR58). */
    username?: string | null;
    /** `me.account.username_next_change_at`: the time from which the own change is allowed again (BR59). */
    nextChangeAt?: string | null;
};

const TAKEN_MESSAGE = "Username sudah dipakai.";
const INVALID_MESSAGE = "Username tidak valid.";

const longDate = (iso: string): string =>
    new Date(iso).toLocaleDateString("id-ID", { timeZone: "Asia/Jakarta", day: "numeric", month: "long", year: "numeric" });

/** The wait message of the helper text and of the 409 answer (employee/ui.md, AC129). */
export const tooSoonMessage = (iso: string): string => `Username dapat diubah lagi pada ${longDate(iso)}.`;

/** `details.next_allowed_at` of a `USERNAME_CHANGE_TOO_SOON` answer, or undefined when the body has none. */
function nextAllowedAt(error: ApiClientError): string | undefined {
    const body = error.body;
    if (typeof body !== "object" || body === null || !("details" in body)) return undefined;
    const details = body.details;
    if (typeof details !== "object" || details === null || !("next_allowed_at" in details)) return undefined;
    return typeof details.next_allowed_at === "string" ? details.next_allowed_at : undefined;
}

/**
 * The own username on the profile page (employee/ui.md; BR58, BR59, AC129). While `username_next_change_at` is in the
 * future the field and the button are disabled and the helper says when the change is allowed again. The API stays
 * the authority: a 409 answer shows the same text.
 */
export function UsernameForm({ username, nextChangeAt }: Props) {
    const { setUsername } = useFormMeUsername();
    const form = useForm<RequestMeUsernameFormValues>({
        resolver: zodResolver(RequestMeUsernameSchema),
        defaultValues: { username: username ?? "" },
    });
    const { control, formState } = form;
    const waiting = nextChangeAt != null && new Date(nextChangeAt).getTime() > Date.now();

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await setUsername.mutateAsync(toRequestMeUsername(RequestMeUsernameSchema.parse(values)));
        } catch (error) {
            if (error instanceof ApiClientError && error.status === 409) {
                const next = nextAllowedAt(error);
                const message = apiErrorCode(error) === "USERNAME_CHANGE_TOO_SOON" ? (next ? tooSoonMessage(next) : error.message) : TAKEN_MESSAGE;
                form.setError("username", { type: "server", message });
            } else if (error instanceof ApiClientError && error.status === 422) {
                form.setError("username", { type: "server", message: INVALID_MESSAGE });
            } else {
                handleApiFormError(error, form.setError);
            }
        }
    });

    return (
        <Form methods={form} onSubmit={onSubmit} noValidate className="space-y-3">
            <InputForm
                control={control}
                name="username"
                label="Username"
                maxLength={30}
                autoComplete="off"
                disabled={waiting}
                error={formState.errors.username}
            />
            <p className="text-xs text-muted-foreground">{waiting && nextChangeAt ? tooSoonMessage(nextChangeAt) : USERNAME_HELPER_TEXT}</p>
            <div className="flex justify-end">
                <Button type="submit" variant="outline" disabled={waiting || setUsername.isPending}>
                    {setUsername.isPending ? "Menyimpan..." : "Ubah Username"}
                </Button>
            </div>
        </Form>
    );
}
