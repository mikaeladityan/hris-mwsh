import { Button } from "@/components/ui/button";

interface AcknowledgeButtonProps {
    busy: boolean;
    onAcknowledge: () => void;
}

/**
 * The primary action of `/me/announcements/$id`. It sits at the bottom of the scroll area, above the bottom navigation
 * (ui.md → My announcement). The caller decides when it shows: required, PUBLISHED, pending, and not act-as.
 */
export function AcknowledgeButton({ busy, onAcknowledge }: AcknowledgeButtonProps) {
    return (
        <div className="sticky -bottom-4 -mx-4 -mb-4 mt-auto border-t border-border bg-background p-4">
            <Button type="button" className="h-auto min-h-12 w-full rounded-md py-2 text-base whitespace-normal" disabled={busy} onClick={onAcknowledge}>
                {busy ? "Menyimpan..." : "Saya Sudah Membaca"}
            </Button>
        </div>
    );
}
