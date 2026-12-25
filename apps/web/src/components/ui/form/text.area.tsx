/* eslint-disable @typescript-eslint/no-explicit-any */
// src/components/ui/form/textarea.tsx
import { Textarea } from "@/components/ui/textarea";
import { Controller } from "react-hook-form";
import { cn } from "@/lib/utils";

type PropsTextareaForm = {
    name: string;
    control?: any;
    label?: string;
    error?: { message?: string };
    className?: string;
    maxLength?: number; // Add new maxLength prop
    /** No `maxLength` attribute and no character counter: the schema of the form owns the limit (for example a limit counted in words). */
    unlimited?: boolean;
};

export function TextareaForm({
    name,
    control,
    label,
    error,
    className,
    maxLength = 1000, // Set default maxLength to 1000
    unlimited = false,
    ...props
}: React.ComponentProps<"textarea"> & PropsTextareaForm) {
    return (
        <Controller
            name={name}
            control={control}
            render={({ field: { onChange, ...field } }) => (
                <div className="w-full space-y-1.5">
                    {label && (
                        <label htmlFor={name} className="block uppercase text-[10px] font-extrabold text-muted-foreground">
                            {label}
                            {props.required && <span className="text-destructive ml-1">*</span>}
                        </label>
                    )}
                    <div className="relative">
                        <Textarea
                            {...field}
                            {...props}
                            id={name}
                            aria-invalid={error?.message ? true : props["aria-invalid"]}
                            aria-describedby={[props["aria-describedby"], error?.message ? `${name}-error` : undefined].filter(Boolean).join(" ") || undefined}
                            maxLength={unlimited ? undefined : maxLength} // Pass maxLength to the Textarea component
                            value={field.value ?? ""}
                            onChange={(e) => {
                                // Keep both react-hook-form and the consumer's
                                // onChange: a consumer-supplied onChange must not
                                // clobber field.onChange (spread order would).
                                onChange(e);
                                props.onChange?.(e);
                            }}
                            className={cn(
                                "min-h-25 border-border shadow-none text-sm pr-12 focus-visible:ring-1 focus-visible:ring-primary/40",
                                className,
                                error && "border-destructive/25",
                            )}
                        />
                        {/* Display character count */}
                        {!unlimited && (
                            <div className="absolute bottom-2 right-2 text-xs text-muted-foreground">
                                {field.value?.length || 0}/{maxLength}
                            </div>
                        )}
                    </div>
                    {error?.message && <p id={`${name}-error`} className="text-destructive text-xs mt-1">{error.message}</p>}
                </div>
            )}
        />
    );
}
