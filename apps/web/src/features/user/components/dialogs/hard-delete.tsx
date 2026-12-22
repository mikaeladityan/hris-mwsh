import { useState } from "react";
import { AlertTriangle } from "lucide-react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { useActionUser } from "@/features/user/use.user";
import type { ResponseUserDTO } from "@/features/user/user.schema";

type Props = { user: ResponseUserDTO; open: boolean; onClose: () => void };

export function HardDeleteDialog({ user, open, onClose }: Props) {
    const { hardDelete } = useActionUser(user.id);
    const [confirm, setConfirm] = useState("");

    const close = () => {
        setConfirm("");
        onClose();
    };

    // The user types the email to confirm. An account with no email (BR43) is confirmed by its username.
    const confirmTarget = user.email ?? user.username ?? user.id;
    const matches = confirm.trim().toLowerCase() === confirmTarget.toLowerCase();

    const submit = () => {
        if (!matches) return;
        hardDelete.mutate(undefined, { onSuccess: close });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && close()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <AlertTriangle className="size-5 text-destructive" /> Hapus Permanen
                    </DialogTitle>
                    <DialogDescription>
                        <strong className="text-destructive">PERINGATAN:</strong> Aksi ini permanen
                        dan tidak bisa di-undo. Akun <strong>{user.email}</strong> akan dihapus
                        permanen dari database.
                    </DialogDescription>
                </DialogHeader>
                <div className="flex flex-col gap-2">
                    <div className="rounded-md border border-destructive/20 bg-destructive/5 p-3 text-xs">
                        Ketik email <strong className="font-mono">{user.email}</strong> persis untuk
                        konfirmasi.
                    </div>
                    <Label htmlFor="hard-delete-confirm">Email Konfirmasi</Label>
                    <Input
                        id="hard-delete-confirm"
                        value={confirm}
                        onChange={(e) => setConfirm(e.target.value)}
                        placeholder={confirmTarget}
                        autoComplete="off"
                    />
                </div>
                <DialogFooter>
                    <Button type="button" variant="ghost" onClick={close}>
                        Batal
                    </Button>
                    <Button
                        type="button"
                        variant="destructive"
                        onClick={submit}
                        disabled={!matches || hardDelete.isPending}
                    >
                        Hapus Permanen
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
