import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

interface Props {
    /** What is unsure, for example "Hasil keputusan belum pasti". The notice adds the instruction. */
    text: string;
    isSending: boolean;
    onResend: () => void;
}

/**
 * The page-level `Kirim Ulang` of a command whose answer was lost (FS12, DS-M07). It lives outside any dialog or row, so the
 * user keeps the way to resend after the dialog closed or the row left the list. The resend uses the stored key and payload.
 */
export function ResendNotice({ text, isSending, onResend }: Props) {
    return (
        <Alert>
            <AlertDescription className="flex flex-wrap items-center justify-between gap-2">
                {text}. Kirim ulang permintaan yang sama.
                <Button type="button" variant="outline" size="sm" disabled={isSending} onClick={onResend}>
                    {isSending ? "Mengirim..." : "Kirim Ulang"}
                </Button>
            </AlertDescription>
        </Alert>
    );
}
