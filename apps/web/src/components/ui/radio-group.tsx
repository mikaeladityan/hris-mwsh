import type { ComponentProps } from "react";
import * as RadixRadioGroup from "@radix-ui/react-radio-group";
import { cn } from "@/lib/utils";

function RadioGroup({ className, ...props }: ComponentProps<typeof RadixRadioGroup.Root>) {
    return <RadixRadioGroup.Root data-slot="radio-group" className={cn("grid gap-1", className)} {...props} />;
}

function RadioGroupItem({ className, ...props }: ComponentProps<typeof RadixRadioGroup.Item>) {
    return (
        <RadixRadioGroup.Item
            data-slot="radio-group-item"
            className={cn(
                "grid size-4 shrink-0 place-items-center rounded-full border border-muted-foreground text-primary outline-none",
                "data-[state=checked]:border-primary focus-visible:ring-2 focus-visible:ring-primary focus-visible:ring-offset-2",
                "aria-invalid:border-destructive disabled:cursor-not-allowed disabled:opacity-50",
                className,
            )}
            {...props}
        >
            <RadixRadioGroup.Indicator className="size-2 rounded-full bg-current" />
        </RadixRadioGroup.Item>
    );
}

export { RadioGroup, RadioGroupItem };
