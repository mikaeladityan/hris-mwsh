import { Button } from "@/components/ui/button";
import type { ActionBarState } from "@/features/attendance/today.logic";

type TodayActionBarProps = { state: ActionBarState; onAction: () => void };

/**
 * The sticky bar above the bottom navigation (ui.md → Primary action, Button off states). One primary button: the state of
 * the day decides it. A disabled button always shows one reason line under it. The day with no action shows no button.
 */
export function TodayActionBar({ state, onAction }: TodayActionBarProps) {
  if (state.label === null && state.reason === null) return null;
  return (
    <div data-testid="action-bar" className="sticky bottom-0 -mx-4 -mb-4 flex flex-col gap-1.5 border-t border-border bg-background p-4">
      {state.label !== null && (
        <Button type="button" size="lg" className="w-full" disabled={state.disabled} onClick={onAction}>
          {state.label}
        </Button>
      )}
      {state.reason !== null && (
        <p className="text-center text-xs text-muted-foreground" data-testid="action-reason">
          {state.reason}
        </p>
      )}
    </div>
  );
}
