import { UserX } from "lucide-react";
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

export function SuspendDialog({ user, open, onClose }: Props) {
    const { changeStatus } = useActionUser(user.id);

    const submit = () => {
        changeStatus.mutate({ status: "SUSPENDED" }, { onSuccess: onClose });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <UserX className="size-5 text-warning" /> Suspend User
                    </DialogTitle>
                    <DialogDescription>
                        User <strong>{user.email}</strong> akan di-suspend dan semua sesi aktifnya
                        dicabut. User tetap bisa diaktifkan kembali atau dihapus permanen.
                    </DialogDescription>
                </DialogHeader>
                <DialogFooter>
                    <Button type="button" variant="ghost" onClick={onClose}>
                        Batal
                    </Button>
                    <Button
                        type="button"
                        variant="destructive"
                        onClick={submit}
                        disabled={changeStatus.isPending}
                    >
                        Suspend
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
