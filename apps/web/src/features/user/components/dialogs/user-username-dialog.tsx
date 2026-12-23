import { useForm } from "react-hook-form";
import { zodResolver } from "@hookform/resolvers/zod";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { InputForm } from "@/components/ui/form/input";
import { Form } from "@/components/ui/form/main";
import { ApiClientError } from "@/lib/api-error";
import { handleApiFormError } from "@/lib/utils/error";
import { USERNAME_HELPER_TEXT } from "@hris/shared/lib/username";
import { RequestUserUsernameSchema, toRequestUserUsername, type RequestUserUsernameFormValues } from "@hris/shared/user/user.schema";
import { useFormUserUsername } from "@/features/user/use.user-username";

/** The part of a user row that the dialog reads. A list row and a detail reply both fit. */
type UsernameTarget = { id: string; email?: string | null; username?: string | null };
type Props = { user: UsernameTarget; open: boolean; onClose: () => void };

const TAKEN_MESSAGE = "Username sudah dipakai.";
const INVALID_MESSAGE = "Username tidak valid.";

/** True when the User menu offers "Ubah Username": the key is held and the row is not the own account (UX only; the API answers 403). */
export const canSetUserUsername = (user: { id: string }, currentUserId: string | undefined, canUpdate: boolean): boolean =>
    canUpdate && user.id !== currentUserId;

/** Dialog "Ubah Username" for HR (employee/ui.md; BR59, AC130). No change interval applies to HR. */
export function UserUsernameDialog({ user, open, onClose }: Props) {
    return (
        <Dialog open={open} onOpenChange={(next) => !next && onClose()}>
            <DialogContent className="max-w-md">{open && <UserUsernameBody user={user} onClose={onClose} />}</DialogContent>
        </Dialog>
    );
}

function UserUsernameBody({ user, onClose }: Omit<Props, "open">) {
    const { setUsername } = useFormUserUsername(user.id);
    const form = useForm<RequestUserUsernameFormValues>({
        resolver: zodResolver(RequestUserUsernameSchema),
        defaultValues: { username: user.username ?? "" },
    });
    const { control, formState } = form;

    const onSubmit = form.handleSubmit(async (values) => {
        try {
            await setUsername.mutateAsync(toRequestUserUsername(RequestUserUsernameSchema.parse(values)));
            onClose();
        } catch (error) {
            if (error instanceof ApiClientError && error.status === 409) {
                form.setError("username", { type: "server", message: TAKEN_MESSAGE });
            } else if (error instanceof ApiClientError && error.status === 422) {
                form.setError("username", { type: "server", message: INVALID_MESSAGE });
            } else {
                handleApiFormError(error, form.setError);
            }
        }
    });

    return (
        <Form methods={form} onSubmit={onSubmit} noValidate>
            <DialogHeader>
                <DialogTitle>Ubah Username</DialogTitle>
                <DialogDescription>{user.email ?? "Akun ini"}. Karyawan masuk dengan username baru mulai sekarang.</DialogDescription>
            </DialogHeader>
            <div className="space-y-2 py-4">
                <InputForm control={control} name="username" label="Username" required maxLength={30} autoComplete="off" error={formState.errors.username} />
                <p className="text-xs text-muted-foreground">{USERNAME_HELPER_TEXT}</p>
            </div>
            <DialogFooter>
                <Button type="button" variant="outline" onClick={onClose} disabled={setUsername.isPending}>
                    Batal
                </Button>
                <Button type="submit" disabled={setUsername.isPending}>
                    {setUsername.isPending ? "Menyimpan..." : "Simpan"}
                </Button>
            </DialogFooter>
        </Form>
    );
}
