import * as React from "react";
import { format, parseISO } from "date-fns";
import { id } from "date-fns/locale";
import type { DateRange } from "react-day-picker";
import { Calendar as CalendarIcon, ChevronDown, X } from "lucide-react";
import { Controller, type Control, type FieldPath, type FieldValues } from "react-hook-form";

import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";
import { Calendar } from "@/components/ui/calendar";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";

interface DatePickerFormProps<
    TFieldValues extends FieldValues,
    TName extends FieldPath<TFieldValues>,
> {
    name: TName;
    control: Control<TFieldValues>;
    label?: string;
    placeholder?: string;
    description?: string;
    required?: boolean;
    disabled?: boolean;
    /** Show an inline X that empties the field — opt-in because most pickers
     * back required dates where clearing would only produce a server error. */
    clearable?: boolean;
    error?: { message?: string };
    className?: string;
    /** Fired only on picking a date, never on clear — clear is observable via
     * the form field itself turning undefined. */
    onChange?: (date: string) => void;
    /** Fired when a clearable field is emptied by its inline clear button. */
    onClear?: () => void;
    /** Days for which this returns true are disabled in the calendar and cannot be picked. */
    isDateDisabled?: (date: Date) => boolean;
}

interface DatePickerFieldProps {
    /** `YYYY-MM-DD`, or empty for no date. */
    value?: string | undefined;
    /** Fired only on picking a date. */
    onChange: (date: string) => void;
    /** Fired when a clearable field is emptied by its inline clear button. */
    onClear?: () => void;
    placeholder?: string;
    disabled?: boolean;
    clearable?: boolean;
    invalid?: boolean;
    /** Accessible name of the trigger button. */
    "aria-label"?: string;
    "aria-describedby"?: string;
    isDateDisabled?: (date: Date) => boolean;
}

/** The date picker without react-hook-form: a button that opens a calendar. Never use a native `<input type="date">` (DS-N). */
export function DatePickerField({
    value,
    onChange,
    onClear,
    placeholder = "Pilih tanggal",
    disabled,
    clearable,
    invalid,
    "aria-label": ariaLabel,
    "aria-describedby": ariaDescribedBy,
    isDateDisabled,
}: DatePickerFieldProps) {
    const [open, setOpen] = React.useState(false);
    return (
        <div className="relative">
            <Popover open={open} onOpenChange={setOpen}>
                <PopoverTrigger asChild>
                    <Button
                        variant={"outline"}
                        aria-label={ariaLabel}
                        aria-describedby={ariaDescribedBy}
                        aria-invalid={invalid ? true : undefined}
                        className={cn(
                            "w-full justify-start pr-10 text-left font-medium border-border h-9 px-3 text-sm shadow-none focus:ring-1 focus:ring-primary/40",
                            !value && "text-muted-foreground",
                            invalid && "border-destructive",
                            disabled && "opacity-50 cursor-not-allowed",
                        )}
                        disabled={disabled}
                    >
                        <CalendarIcon className="mr-2 h-4 w-4 opacity-50" />
                        {value ? (
                            <>
                                {format(parseISO(value), "PPP", { locale: id })}
                            </>
                        ) : (
                            <span>{placeholder}</span>
                        )}
                    </Button>
                </PopoverTrigger>
                {value && clearable && (
                    <button
                        type="button"
                        className="absolute right-2 top-1/2 z-10 -translate-y-1/2 rounded p-1 text-muted-foreground opacity-70 transition-opacity hover:opacity-100 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-40 disabled:focus-visible:ring-0"
                        aria-label="Hapus tanggal"
                        disabled={disabled}
                        onClick={(event) => {
                            if (disabled) return;
                            event.preventDefault();
                            event.stopPropagation();
                            onClear?.();
                        }}
                        onKeyDown={(event) => {
                            if (disabled) return;
                            if (event.key !== "Enter" && event.key !== " ") return;
                            event.preventDefault();
                            event.stopPropagation();
                            onClear?.();
                        }}
                    >
                        <X className="h-4 w-4" aria-hidden="true" />
                    </button>
                )}
                <PopoverContent className="w-auto p-0" align="start">
                    <Calendar
                        mode="single"
                        selected={value ? parseISO(value) : undefined}
                        onSelect={(date) => {
                            if (date) {
                                // Simpan dalam format string YYYY-MM-DD untuk kompatibilitas form
                                onChange(format(date, "yyyy-MM-dd"));
                                setOpen(false);
                            }
                        }}
                        locale={id}
                        disabled={isDateDisabled}
                        autoFocus
                    />
                </PopoverContent>
            </Popover>
        </div>
    );
}

export function DatePickerForm<
    TFieldValues extends FieldValues,
    TName extends FieldPath<TFieldValues>,
>({
    name,
    control,
    label,
    placeholder = "Pilih tanggal",
    description,
    required,
    disabled,
    clearable,
    error,
    className,
    onChange,
    onClear,
    isDateDisabled,
}: DatePickerFormProps<TFieldValues, TName>) {
    return (
        <Controller
            name={name}
            control={control}
            render={({ field }) => (
                <div className={cn("flex flex-col gap-1.5 w-full", className)}>
                    {label && (
                        <label className="block uppercase text-[10px] font-extrabold text-muted-foreground">
                            {label}
                            {required && <span className="text-destructive ml-1">*</span>}
                        </label>
                    )}
                    <DatePickerField
                        value={field.value}
                        placeholder={placeholder}
                        disabled={disabled}
                        clearable={clearable}
                        invalid={Boolean(error)}
                        aria-label={label}
                        isDateDisabled={isDateDisabled}
                        onChange={(next) => {
                            field.onChange(next);
                            onChange?.(next);
                        }}
                        onClear={() => {
                            field.onChange(undefined);
                            onClear?.();
                        }}
                    />
                    {description && (
                        <p className="text-[0.8rem] text-muted-foreground">{description}</p>
                    )}
                    {error?.message && (
                        <p className="text-[0.8rem] font-medium text-destructive">
                            {error.message}
                        </p>
                    )}
                </div>
            )}
        />
    );
}

// ─── Standalone Filter Date Range (tanpa react-hook-form) ────────────────────
export type DateRangeFilterValue = { from?: string; to?: string };

type DateRangePickerFilterProps = {
    from?: string | null;
    to?: string | null;
    onChange: (value: DateRangeFilterValue) => void;
    placeholder?: string;
    className?: string;
    disabled?: boolean;
    autoClose?: boolean;
};

export function DateRangePickerFilter({
    from,
    to,
    onChange,
    placeholder = "Pilih rentang tanggal",
    className,
    disabled,
    autoClose = true,
}: DateRangePickerFilterProps) {
    const [open, setOpen] = React.useState(false);
    const fromDate = from ? parseISO(from) : undefined;
    const toDate = to ? parseISO(to) : undefined;
    const isActive = Boolean(from || to);

    const displayText = React.useMemo(() => {
        if (fromDate && toDate) {
            return `${format(fromDate, "dd MMM yyyy", { locale: id })} - ${format(toDate, "dd MMM yyyy", { locale: id })}`;
        }
        if (fromDate) return `${format(fromDate, "dd MMM yyyy", { locale: id })} - ...`;
        if (toDate) return `... - ${format(toDate, "dd MMM yyyy", { locale: id })}`;
        return placeholder;
    }, [fromDate, toDate, placeholder]);

    const handleSelect = (range: DateRange | undefined) => {
        onChange({
            from: range?.from ? format(range.from, "yyyy-MM-dd") : undefined,
            to: range?.to ? format(range.to, "yyyy-MM-dd") : undefined,
        });
        if (autoClose && range?.from && range?.to) setOpen(false);
    };

    const handleReset = () => {
        if (disabled) return;
        onChange({ from: undefined, to: undefined });
        setOpen(false);
    };

    return (
        <div className={cn("relative", className)}>
            <Popover open={open} onOpenChange={setOpen} modal={true}>
                <PopoverTrigger asChild>
                    <Button
                        variant={isActive ? "default" : "outline"}
                        role="combobox"
                        aria-expanded={open}
                        disabled={disabled}
                        className={cn(
                            "w-full justify-between border-border shadow-none h-9 text-xs font-medium",
                        )}
                    >
                        <span className="flex min-w-0 items-center truncate">
                            <CalendarIcon className="mr-2 h-4 w-4 shrink-0 opacity-50" />
                            <span className={cn(!isActive && "text-muted-foreground")}>
                                {displayText}
                            </span>
                        </span>
                        <span className="flex shrink-0 items-center">
                            {!isActive && (
                                <ChevronDown className="ml-2 h-4 w-4 opacity-50" />
                            )}
                        </span>
                    </Button>
                </PopoverTrigger>
                {isActive && (
                    <button
                        type="button"
                        className="absolute right-2 top-1/2 z-10 -translate-y-1/2 rounded p-1 text-primary-foreground opacity-70 transition-opacity hover:opacity-100 focus-visible:outline-none focus-visible:ring-1 focus-visible:ring-primary disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-40 disabled:focus-visible:ring-0"
                        aria-label="Hapus rentang tanggal"
                        disabled={disabled}
                        onClick={(event) => {
                            if (disabled) return;
                            event.preventDefault();
                            event.stopPropagation();
                            handleReset();
                        }}
                        onKeyDown={(event) => {
                            if (disabled) return;
                            if (event.key !== "Enter" && event.key !== " ") return;
                            event.preventDefault();
                            event.stopPropagation();
                            handleReset();
                        }}
                    >
                        <X className="h-4 w-4" aria-hidden="true" />
                    </button>
                )}
                <PopoverContent className="w-auto p-0" align="start">
                    <Calendar
                        mode="range"
                        selected={{ from: fromDate, to: toDate }}
                        onSelect={handleSelect}
                        numberOfMonths={2}
                        locale={id}
                        autoFocus
                    />
                    <div className="flex items-center justify-between gap-2 border-t border-border p-2">
                        <span className="text-[9px] text-muted-foreground">
                            Klik tanggal pertama &amp; kedua untuk rentang
                        </span>
                        {isActive && (
                            <Button
                                variant="ghost"
                                size="sm"
                                onClick={handleReset}
                                className="h-7 text-[10px] font-bold text-muted-foreground"
                            >
                                Reset
                            </Button>
                        )}
                        {!autoClose && fromDate && toDate && (
                            <Button
                                type="button"
                                size="sm"
                                onClick={() => setOpen(false)}
                                className="h-7 text-[10px] font-bold"
                            >
                                Terapkan
                            </Button>
                        )}
                    </div>
                </PopoverContent>
            </Popover>
        </div>
    );
}
