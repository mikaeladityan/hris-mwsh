
import { useEffect } from "react";
import { useAtomValue } from "jotai";
import { toast } from "sonner";
import { errorAtom } from "@/shared/store";

export function ErrorToastProvider() {
    const error = useAtomValue(errorAtom);

    useEffect(() => {
        if (!error.message && (!error.details || error.details.length === 0)) {
            return;
        }

        const content =
            error.details && error.details.length > 0 ? (
                <span className="space-y-1">
                    {error.details.map((err, idx) => (
                        <span key={idx} className="text-sm text-destructive">
                            <span className="font-medium text-destructive">
                                [{err.path}]
                            </span>{" "}
                            {err.message}
                        </span>
                    ))}
                </span>
            ) : (
                <span>{error.message}</span>
            );

        toast.error(<span className="text-destructive font-medium">Terjadi kesalahan</span>, {
            duration: 6000,
            className: "bg-destructive/10 text-destructive border border-destructive/25",
            description: <p className="text-muted-foreground">{content}</p>,
        });
    }, [error]);

    return null;
}
