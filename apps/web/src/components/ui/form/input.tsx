/* eslint-disable @typescript-eslint/no-explicit-any */
// components/ui/form/input.tsx
import { Input } from "../input";
import { cn } from "@/lib/utils";
import { Eye, EyeOff } from "lucide-react";
import { Controller } from "react-hook-form";

type PropsInputForm = {
    name: string;
    control?: any;
    label?: string;
    error?: { message?: string };
    showVisibilityToggle?: boolean;
    onToggleVisibility?: () => void;
    isVisible?: boolean;
    suffix?: React.ReactNode;
    blankNumberValue?: null;
    numberAsString?: boolean;
};

export function InputForm({
    name,
    control,
    label,
    error,
    className,
    showVisibilityToggle = false,
    onToggleVisibility,
    isVisible,
    suffix,
    blankNumberValue,
    numberAsString = false,
    ...props
}: React.ComponentProps<"input"> & PropsInputForm) {
    return (
        <Controller
            name={name}
            control={control}
            render={({ field: { onChange, ...field }, fieldState: { error: fieldError } }) => {
                const displayError = error || fieldError;
                return (
                    <div className="w-full space-y-1.5">
                    {label && (
                        <label htmlFor={name} className="block uppercase text-[10px] font-extrabold text-muted-foreground">
                            {label}
                            {props.required && <span className="text-destructive ml-1">*</span>}
                        </label>
                    )}

                    <div className="relative">
                        <Input
                            {...field}
                            {...props}
                            id={name}
                            aria-invalid={displayError ? true : props["aria-invalid"]}
                            aria-describedby={
                                [props["aria-describedby"], displayError?.message ? `${name}-error` : undefined].filter(Boolean).join(" ") || undefined
                            }
                            value={field.value ?? ""}
                            onChange={(e) => {
                                let val = e.target.value;
                                if (props.type === "number") {
                                    const normalized = val.replace(/^(-?)0+(?=\d)/, "$1");
                                    if (normalized !== val) {
                                        e.target.value = normalized;
                                        val = normalized;
                                    }
                                }
                                const parsedValue = props.type === "number" && !numberAsString
                                    ? (val === "" ? (blankNumberValue === null ? null : 0) : Number(val))
                                    : val;
                                onChange(parsedValue);
                                if (props.onChange) {
                                    props.onChange(e);
                                }
                            }}
                            onWheel={(e) => props.type === "number" && e.currentTarget.blur()}
                            className={cn(
                                "border-border shadow-none h-9 text-sm focus-visible:ring-1 focus-visible:ring-primary/40",
                                suffix && !showVisibilityToggle && "pr-10",
                                className,
                                displayError && "border-destructive/25"
                            )}
                        />

                        {showVisibilityToggle && (
                            <button
                                type="button"
                                className="absolute right-3 top-1/2 transform -translate-y-1/2 text-muted-foreground hover:text-foreground"
                                onClick={onToggleVisibility}
                            >
                                {isVisible ? (
                                    <EyeOff size={18} aria-label="Sembunyikan password" />
                                ) : (
                                    <Eye size={18} aria-label="Tampilkan password" />
                                )}
                            </button>
                        )}

                        {suffix && !showVisibilityToggle && (
                            <div className="absolute right-3 top-1/2 -translate-y-1/2 pointer-events-none">
                                {suffix}
                            </div>
                        )}
                    </div>

                    {displayError?.message && <p id={`${name}-error`} role="alert" className="text-destructive text-xs mt-1">{displayError.message}</p>}
                    </div>
                );
            }}
        />
    );
}
