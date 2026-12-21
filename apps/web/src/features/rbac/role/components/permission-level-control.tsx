import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";
import type { ScopeLevel, ScopeLevelState } from "../permission-selection";

const LEVELS: ReadonlyArray<{ value: ScopeLevel; label: string }> = [
    { value: "none", label: "Tidak ada" },
    { value: "view", label: "Lihat" },
    { value: "manage", label: "Kelola" },
    { value: "full", label: "Penuh" },
];

type Props = {
    scopeLabel: string;
    level: ScopeLevelState;
    disabled?: boolean;
    onChange: (level: ScopeLevel) => void;
};

/** #111 BR2: one access level per scope. "Kustom" shows when the selection matches no level. */
export function PermissionLevelControl({ scopeLabel, level, disabled = false, onChange }: Props) {
    return (
        <div className="flex flex-wrap items-center gap-2">
            <div role="radiogroup" aria-label={`Level akses ${scopeLabel}`} className="inline-flex rounded-md border border-border bg-card p-0.5">
                {LEVELS.map((option) => (
                    <Button
                        key={option.value}
                        type="button"
                        role="radio"
                        aria-checked={level === option.value}
                        variant="ghost"
                        size="sm"
                        disabled={disabled}
                        onClick={() => onChange(option.value)}
                        className={cn("h-7 px-2 text-xs", level === option.value && "bg-primary text-primary-foreground hover:bg-primary/90 hover:text-primary-foreground")}
                    >
                        {option.label}
                    </Button>
                ))}
            </div>
            {level === "custom" && <span className="rounded-md border border-warning/25 bg-warning/10 px-2 py-0.5 text-[10px] font-semibold text-foreground">Kustom</span>}
        </div>
    );
}
