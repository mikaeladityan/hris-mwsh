import { Fingerprint, LogOut } from "lucide-react";
import { Button } from "@/components/ui/button";
import type { ActionBarState } from "@/features/attendance/today.logic";

/** `opener` is the button that was pressed: the page gives the focus back to it when the punch flow closes. */
type TodayActionBarProps = { state: ActionBarState; onAction: (opener: HTMLElement) => void };

/**
 * The sticky bar above the bottom navigation (ui.md → Primary action, Button off states). One primary button: the state of
 * the day decides it. A disabled button always shows one reason line under it. The day with no action shows no button.
 */
export function TodayActionBar({ state, onAction }: TodayActionBarProps) {
  if (state.label === null && state.reason === null) return null;
  const Icon = state.kind === "CLOCK_OUT" ? LogOut : Fingerprint;
  return (
    <div data-testid="action-bar" className="sticky -bottom-4 -mx-4 mt-auto -mb-4 flex flex-col gap-2 border-t border-border bg-background p-4">
      {state.label !== null && (
        <Button type="button" className="h-12 w-full rounded-md text-base" disabled={state.disabled} onClick={(event) => onAction(event.currentTarget)}>
          <Icon className="size-5" aria-hidden="true" />
          {state.label}
        </Button>
      )}
      {state.reason !== null && (
        <p className="text-center text-sm text-muted-foreground" data-testid="action-reason">
          {state.reason}
        </p>
      )}
    </div>
  );
}
