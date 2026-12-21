import { useState } from "react";
import { useSetAtom } from "jotai";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { errorAtom } from "@/shared/store";
import { formatActAsTime } from "../act-as-format";
import { useActAsSession } from "../use.act-as-session";

/** An act-as session lasts at most 60 minutes (BR9). */
const SESSION_MAX_MS = 60 * 60 * 1000;

type Props = {
    target: { id: string; email: string; name: string };
    onClose: () => void;
};

/** Confirm "Mulai act-as" (BR11). Mount it only for a chosen target; it is open while mounted. */
export function ActAsStartConfirm({ target, onClose }: Props) {
    const { start } = useActAsSession();
    const setError = useSetAtom(errorAtom);
    // Fixed at open, so the text does not change while the dialog shows.
    const [latestEnd] = useState(() => new Date(Date.now() + SESSION_MAX_MS));

    // ConfirmDialog keeps itself open when this throws, so the user can retry.
    const onConfirm = async () => {
        try {
            await start(target.id);
        } catch (error) {
            setError({ message: error instanceof Error ? error.message : "Act-as gagal dimulai. Coba lagi." });
            throw error;
        }
    };

    return (
        <ConfirmDialog
            open
            onOpenChange={(open) => !open && onClose()}
            title={`Mulai act-as sebagai ${target.name}?`}
            description={`Anda akan bekerja sebagai ${target.name} sampai paling lambat ${formatActAsTime(latestEnd)}. Approval, tanda tangan, dan perubahan profil ${target.name} tidak dapat dilakukan.`}
            confirmLabel="Mulai"
            onConfirm={onConfirm}
        />
    );
}
