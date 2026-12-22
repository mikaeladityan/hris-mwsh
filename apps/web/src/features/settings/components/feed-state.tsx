import type { ReactNode } from "react";
import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";

/** The error state of a data region: one sentence and "Coba Lagi" (DS-G06). */
export function FeedError({ message, onRetry }: { message: string; onRetry: () => void }) {
    return (
        <Alert variant="destructive" className="flex items-center justify-between gap-3">
            <AlertDescription>{message}</AlertDescription>
            <Button type="button" variant="outline" size="sm" onClick={onRetry}>
                Coba Lagi
            </Button>
        </Alert>
    );
}

/** The empty state of a data region: a title, one hint, and an optional action (DS-G06). */
export function FeedEmpty({ title, hint, action }: { title: string; hint?: string; action?: ReactNode }) {
    return (
        <div className="flex flex-col items-center gap-2 py-12 text-center">
            <p className="text-sm font-bold text-foreground">{title}</p>
            {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
            {action}
        </div>
    );
}
