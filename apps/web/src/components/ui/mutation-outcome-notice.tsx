import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export type MutationOutcomeNoticeProps = {
    title?: string;
    description?: string;
    /** The action is optional: a notice without a permitted action shows its text only. */
    actionLabel?: string;
    onAction?: () => void;
    disabled?: boolean;
    className?: string;
};

/** A warning alert with one action for a write outcome or its follow-up refresh. */
export function MutationOutcomeNotice({ title, description, actionLabel, onAction, disabled = false, className }: MutationOutcomeNoticeProps) {
    const action = actionLabel !== undefined && onAction !== undefined;
    return (
        <Alert variant="warning" className={cn("rounded-md", className)}>
            {title && <AlertTitle>{title}</AlertTitle>}
            <AlertDescription className="flex flex-col items-start gap-3 sm:flex-row sm:items-center sm:justify-between">
                {description && <span>{description}</span>}
                {action && (
                    <Button type="button" variant="outline" size="sm" onClick={onAction} disabled={disabled} className="shrink-0">
                        {actionLabel}
                    </Button>
                )}
            </AlertDescription>
        </Alert>
    );
}
