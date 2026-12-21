import { Checkbox } from "../checkbox";
import { cn } from "@/lib/utils";
import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";

type PropsCheckboxForm<TFieldValues extends FieldValues> = {
    name: FieldPath<TFieldValues>;
    control: Control<TFieldValues>;
    label?: string;
    error?: { message?: string };
    disabled?: boolean;
    className?: string;
};

export function CheckboxForm<TFieldValues extends FieldValues>({
    name,
    control,
    label,
    error,
    disabled,
    className,
}: PropsCheckboxForm<TFieldValues>) {
    const errorId = `checkbox-error-${String(name).replace(/[^a-zA-Z0-9_-]/g, "-")}`;
    const errorMessage = error?.message;
    const hasError = Boolean(errorMessage);
    return (
        <Controller
            control={control}
            name={name}
            render={({ field }) => (
                <div className="flex flex-col space-y-1">
                    <div className="flex items-center space-x-2">
                        <Checkbox
                            id={name}
                            checked={field.value === true}
                            onCheckedChange={field.onChange}
                            disabled={disabled}
                            aria-invalid={hasError}
                            aria-describedby={hasError ? errorId : undefined}
                            className={cn(hasError && "border-destructive/25")}
                        />
                        {label && (
                            <label
                                htmlFor={name}
                                className={cn(
                                    "uppercase text-[10px] font-extrabold text-muted-foreground cursor-pointer peer-disabled:cursor-not-allowed peer-disabled:opacity-70",
                                    className
                                )}
                            >
                                {label}
                            </label>
                        )}
                    </div>
                    {errorMessage && (
                        <p id={errorId} role="alert" className="text-destructive text-xs mt-1">{errorMessage}</p>
                    )}
                </div>
            )}
        />
    );
}
