import { ArchiveRestore } from "lucide-react";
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

export function UnsuspendDialog({ user, open, onClose }: Props) {
    const { changeStatus } = useActionUser(user.id);

    const submit = () => {
        changeStatus.mutate({ status: "ACTIVE" }, { onSuccess: onClose });
    };

    return (
        <Dialog open={open} onOpenChange={(v) => !v && onClose()}>
            <DialogContent className="max-w-md">
                <DialogHeader>
                    <DialogTitle className="flex items-center gap-2">
                        <ArchiveRestore className="size-5 text-primary" /> Aktifkan Kembali
                    </DialogTitle>
                    <DialogDescription>
                        User <strong>{user.email}</strong> akan diaktifkan kembali dan bisa login
                        seperti biasa.
                    </DialogDescription>
                </DialogHeader>
                <DialogFooter>
                    <Button type="button" variant="ghost" onClick={onClose}>
                        Batal
                    </Button>
                    <Button type="button" onClick={submit} disabled={changeStatus.isPending}>
                        Aktifkan
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
