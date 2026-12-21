import { useState } from "react";
import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    DialogTrigger,
} from "../dialog";
import { Button } from "../button";

interface ConfirmDialogProps {
    trigger?: React.ReactNode;
    open?: boolean;
    onOpenChange?: (open: boolean) => void;
    onCloseAutoFocus?: React.ComponentProps<typeof DialogContent>["onCloseAutoFocus"];
    title: string;
    description: string;
    confirmLabel?: string;
    cancelLabel?: string;
    variant?: "destructive" | "default";
    isPending?: boolean;
    /** The confirm cannot be sent yet (a missing input); the label stays, unlike `isPending`. */
    confirmDisabled?: boolean;
    onConfirm: () => void | Promise<void>;
    /** Optional content between the description and the buttons, for example one option checkbox. */
    children?: React.ReactNode;
}

export function ConfirmDialog({
    trigger,
    open,
    onOpenChange,
    onCloseAutoFocus,
    title,
    description,
    confirmLabel = "Konfirmasi",
    cancelLabel = "Batal",
    variant = "default",
    isPending,
    confirmDisabled = false,
    onConfirm,
    children,
}: ConfirmDialogProps) {
    const [localOpen, setLocalOpen] = useState(false);
    const setOpen = onOpenChange ?? setLocalOpen;
    const [loading, setLoading] = useState(false);

    const handleConfirm = async () => {
        setLoading(true);
        try {
            await onConfirm();
            setOpen(false);
        } catch {
            // Callers surface the failure (mutation onError); keep the dialog open so the user can retry.
        } finally {
            setLoading(false);
        }
    };

    return (
        <Dialog open={open ?? localOpen} onOpenChange={setOpen}>
            {trigger && <DialogTrigger asChild>{trigger}</DialogTrigger>}
            <DialogContent className="sm:max-w-md" onCloseAutoFocus={onCloseAutoFocus}>
                <DialogHeader>
                    <DialogTitle>{title}</DialogTitle>
                    <DialogDescription>{description}</DialogDescription>
                </DialogHeader>
                {children}
                <DialogFooter>
                    <Button
                        variant="outline"
                        size="sm"
                        onClick={() => setOpen(false)}
                        disabled={loading || isPending}
                    >
                        {cancelLabel}
                    </Button>
                    <Button
                        variant={variant === "destructive" ? "destructive" : "default"}
                        size="sm"
                        onClick={handleConfirm}
                        disabled={loading || isPending || confirmDisabled}
                        className="font-bold"
                    >
                        {loading || isPending ? "Memproses..." : confirmLabel}
                    </Button>
                </DialogFooter>
            </DialogContent>
        </Dialog>
    );
}
