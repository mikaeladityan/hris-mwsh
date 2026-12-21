import { useState } from "react";
import { Check, Copy, KeyRound } from "lucide-react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { useActionUser } from "@/features/user/use.user";
import type { ResponseUserDTO } from "@/features/user/user.schema";

type Props = { user: ResponseUserDTO; open: boolean; onClose: () => void };

// No ambiguous chars (0/O, 1/l/I) — the admin reads this aloud or copies it.
const ALPHABET = "ABCDEFGHJKMNPQRSTUVWXYZabcdefghjkmnpqrstuvwxyz23456789";

/** Prefix guarantees the BE password policy (upper+lower+digit+special, ≥8). */
function generateTempPassword(): string {
    const bytes = crypto.getRandomValues(new Uint8Array(10));
    const random = Array.from(bytes, (b) => ALPHABET[b % ALPHABET.length]).join("");
    return `Tmp1!${random}`;
}

export function ResetPasswordDialog({ user, open, onClose }: Props) {
    const { resetPassword } = useActionUser(user.id);
    // Held only in local state and wiped on close — never persisted anywhere.
    const [tempPassword, setTempPassword] = useState<string | null>(null);
    const [copied, setCopied] = useState(false);

    const close = () => {
        // Wipe the mutation result first so the temp password never lingers.
        resetPassword.reset();
        setTempPassword(null);
        setCopied(false);
        onClose();
    };

    const submit = () => {
        const password = generateTempPassword();
        resetPassword.mutate(password, {
            onSuccess: () => setTempPassword(password),
        });
    };

    const copy = async () => {
        if (!tempPassword) return;
        await navigator.clipboard.writeText(tempPassword);
        setCopied(true);
        setTimeout(() => setCopied(false), 1500);
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && close()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <KeyRound className="size-5 text-warning" /> Reset Password
                    </DialogTitle>
                    <DialogDescription>
                        {tempPassword ? (
                            <>
                                Password sementara untuk <strong>{user.email}</strong> dibuat.
                                Salin dan komunikasikan ke user{" "}
                                <strong>sekarang juga</strong> — password ini tidak akan
                                ditampilkan lagi.
                            </>
                        ) : (
                            <>
                                Buat password sementara baru untuk <strong>{user.email}</strong>.
                                Sesi aktif user akan dicabut dan password lama tidak berlaku lagi.
                            </>
                        )}
                    </DialogDescription>
                </DialogHeader>

                {tempPassword ? (
                    <div className="flex items-center gap-2 rounded-md border border-warning/25 bg-warning/10 p-3">
                        <code className="flex-1 break-all font-mono text-sm font-bold text-warning">
                            {tempPassword}
                        </code>
                        <Button
                            type="button"
                            size="icon"
                            variant="ghost"
                            onClick={copy}
                            aria-label="Salin password"
                        >
                            {copied ? (
                                <Check className="size-4 text-success" />
                            ) : (
                                <Copy className="size-4" />
                            )}
                        </Button>
                    </div>
                ) : null}

                <DialogFooter>
                    {tempPassword ? (
                        <Button type="button" onClick={close}>
                            Selesai
                        </Button>
                    ) : (
                        <>
                            <Button type="button" variant="ghost" onClick={close}>
                                Batal
                            </Button>
                            <Button
                                type="button"
                                variant="destructive"
                                onClick={submit}
                                disabled={resetPassword.isPending}
                            >
                                Reset Password
                            </Button>
                        </>
                    )}
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
