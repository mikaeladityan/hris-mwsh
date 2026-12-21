import * as React from "react";
import { Check } from "lucide-react";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export interface StepperStep {
    id: string;
    label: string;
}

export interface StepperProps extends Omit<React.ComponentProps<"ol">, "children"> {
    steps: readonly StepperStep[];
    /** Zero-based index of the current step. */
    current: number;
    /** Makes the done steps buttons. A next step is never selectable. */
    onStepSelect?: (index: number) => void;
    /** Zero-based indexes of steps the process skipped. Each shows "dilewati" and is never a button. */
    skipped?: readonly number[];
    /** Replaces the label of the current step when the process stopped there, for example "Dibatalkan". */
    stoppedLabel?: string;
}

type StepState = "done" | "current" | "next" | "skipped";

const stateOf = (index: number, current: number, skipped: readonly number[]): StepState => {
    if (index !== current && skipped.includes(index)) return "skipped";
    return index < current ? "done" : index === current ? "current" : "next";
};

function StepMarker({ index, state }: { index: number; state: StepState }) {
    return (
        <span
            aria-hidden="true"
            className={cn(
                "flex size-8 shrink-0 items-center justify-center rounded-full text-xs font-bold transition-colors",
                state === "current" && "border-2 border-primary bg-primary text-primary-foreground",
                state === "done" && "bg-success text-success-foreground",
                state === "next" && "bg-muted text-muted-foreground",
                state === "skipped" && "border border-dashed border-muted-foreground text-muted-foreground",
            )}
        >
            {state === "done" ? <Check className="size-4" /> : index + 1}
        </span>
    );
}

function StepLabel({ label, state, stopped }: { label: string; state: StepState; stopped: boolean }) {
    return (
        <span
            className={cn(
                "text-[10px] font-bold uppercase tracking-widest",
                state === "current" ? "text-primary" : "text-muted-foreground",
                stopped && "text-destructive",
            )}
        >
            {label}
            {state === "done" && <span className="sr-only"> (Selesai)</span>}
            {state === "skipped" && (
                <span className="block font-normal normal-case tracking-normal">dilewati</span>
            )}
        </span>
    );
}

/** Horizontal step indicator. State comes from `current`; the parent owns navigation. */
function Stepper({ steps, current, onStepSelect, skipped = [], stoppedLabel, className, ...props }: StepperProps) {
    return (
        <ol className={cn("flex w-full items-start justify-center", className)} {...props}>
            {steps.map((step, index) => {
                const state = stateOf(index, current, skipped);
                const stopped = stoppedLabel !== undefined && index === current;
                const content = (
                    <>
                        <StepMarker index={index} state={state} />
                        <StepLabel label={stopped ? stoppedLabel : step.label} state={state} stopped={stopped} />
                    </>
                );
                return (
                    <li
                        key={step.id}
                        data-state={state}
                        aria-current={state === "current" ? "step" : undefined}
                        className="flex items-start"
                    >
                        {onStepSelect && state !== "current" && state !== "skipped" ? (
                            <Button
                                type="button"
                                variant="ghost"
                                disabled={state === "next"}
                                onClick={() => onStepSelect(index)}
                                className="h-auto flex-col gap-2 px-2 py-1"
                            >
                                {content}
                            </Button>
                        ) : (
                            <span className="flex flex-col items-center gap-2 px-2 py-1">{content}</span>
                        )}
                        {index < steps.length - 1 && (
                            <span
                                aria-hidden="true"
                                className={cn("mx-1 mt-5 h-0.5 w-6 md:w-16", index < current ? "bg-success" : "bg-muted")}
                            />
                        )}
                    </li>
                );
            })}
        </ol>
    );
}

export { Stepper };
