import { Share, SquarePlus } from "lucide-react";
import { Sheet, SheetContent, SheetDescription, SheetHeader, SheetTitle } from "@/components/ui/sheet";

/** The three steps of iOS Safari, with the two icons that the employee looks for (BR63, AC153). */
export function InstallSteps() {
    return (
        <ol className="list-decimal space-y-2 pl-5 text-sm text-foreground">
            <li>
                Ketuk <strong>Bagikan</strong> <Share aria-label="ikon Bagikan: kotak dengan panah ke atas" className="inline size-4 align-text-bottom" />.
            </li>
            <li>
                Pilih <strong>Tambah ke Layar Utama</strong> <SquarePlus aria-label="ikon Tambah ke Layar Utama: tanda plus dalam kotak" className="inline size-4 align-text-bottom" />.
            </li>
            <li>
                Ketuk <strong>Tambah</strong>.
            </li>
        </ol>
    );
}

export const MANUAL_HINT = "Buka menu peramban, lalu pilih Pasang aplikasi atau Tambahkan ke layar utama.";

interface Props {
    open: boolean;
    onOpenChange: (open: boolean) => void;
    /** `ios` shows the steps; `manual` shows the hint of a Chromium browser without the event. */
    variant: "ios" | "manual";
}

/** The steps in a bottom `Sheet`, for the item "Pasang Aplikasi" on `/me`. */
export function InstallStepsSheet({ open, onOpenChange, variant }: Props) {
    return (
        <Sheet open={open} onOpenChange={onOpenChange}>
            <SheetContent side="bottom">
                <SheetHeader>
                    <SheetTitle>Pasang Aplikasi</SheetTitle>
                    <SheetDescription>Pasang aplikasi di layar utama.</SheetDescription>
                </SheetHeader>
                <div className="p-4">{variant === "ios" ? <InstallSteps /> : <p className="text-sm text-foreground">{MANUAL_HINT}</p>}</div>
            </SheetContent>
        </Sheet>
    );
}
