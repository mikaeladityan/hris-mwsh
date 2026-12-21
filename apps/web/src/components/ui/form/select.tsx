
import * as React from "react";
import { Controller } from "react-hook-form";
import { cn } from "@/lib/utils";
import { Popover, PopoverTrigger, PopoverContent } from "@/components/ui/popover";
import { Button, type ButtonProps } from "@/components/ui/button";
import {
    Command,
    CommandGroup,
    CommandItem,
    CommandInput,
    CommandEmpty,
    CommandList,
} from "@/components/ui/command";
import { Check, ChevronDown, Loader2, X } from "lucide-react";

export type Option = {
    value: string | number;
    label: string;
    /** Shorter text for the closed trigger when the label is long (the list keeps the full label). */
    triggerLabel?: string;
    description?: string; // Tambah ini untuk info detail di bawah label
    disabled?: boolean;
    /** Heading of the group the option sits in. Options without a group share one list without a heading. */
    group?: string;
};

/** Splits options into sections by `group`, keeping the order of first appearance. No `group` anywhere gives one section. */
function groupOptions(options: Option[]): Array<{ heading?: string; options: Option[] }> {
    const sections: Array<{ heading?: string; options: Option[] }> = [];
    for (const option of options) {
        const section = sections.find((candidate) => candidate.heading === option.group);
        if (section) section.options.push(option);
        else sections.push({ heading: option.group, options: [option] });
    }
    return sections.length ? sections : [{ options: [] }];
}

type SelectFormProps = {
    name: string;
    control?: any;
    label?: React.ReactNode; // Ubah ke ReactNode agar bisa template/string
    error?: { message?: string };
    description?: string;
    options?: Option[];
    className?: string;
    placeholder?: string;
    required?: boolean;
    isLoading?: boolean;
    canSearching?: boolean;
    disabled?: boolean;
    onValueChange?: (value: string) => void;
    // Server-side search: the caller filters the options for the search text, so the local filter is off.
    onSearchChange?: (value: string) => void;
};

export function SelectForm({
    name,
    control,
    label,
    error,
    description,
    options = [],
    placeholder = "Pilih opsi",
    required = false,
    className,
    isLoading = false,
    canSearching = false,
    disabled = false,
    onValueChange,
    onSearchChange,
}: SelectFormProps) {
    return (
        <Controller
            name={name}
            control={control}
            render={({ field }) => {
                const [open, setOpen] = React.useState(false);
                const [search, setSearch] = React.useState("");

                React.useEffect(() => {
                    if (!open) setSearch("");
                }, [open]);

                const handleSearchChange = (next: string) => {
                    setSearch(next);
                    onSearchChange?.(next);
                };
                const handleOpenChange = (next: boolean) => {
                    setOpen(next);
                    if (!next && onSearchChange) handleSearchChange("");
                };

                const selectedOption = options.find((opt) => String(opt.value) === String(field.value));
                const selectedLabel = selectedOption?.triggerLabel ?? selectedOption?.label ?? "";

                const filteredOptions = canSearching && !onSearchChange
                    ? options.filter((opt) =>
                          opt.label.toLowerCase().includes(search.toLowerCase()),
                      )
                    : options;

                return (
                    <div className={cn("w-full space-y-1.5", className)}>
                        {label && (
                            <label htmlFor={name} className="block uppercase text-[10px] font-extrabold text-muted-foreground">
                                {label}
                                {required && <span className="text-destructive ml-1">*</span>}
                            </label>
                        )}

                        <Popover open={open} onOpenChange={handleOpenChange} modal={true}>
                            <PopoverTrigger asChild>
                                <Button
                                    id={name}
                                    variant="outline"
                                    role="combobox"
                                    aria-expanded={open}
                                    disabled={isLoading || disabled}
                                    className={cn(
                                        "w-full justify-between border-border shadow-none h-9 text-sm focus:ring-1 focus:ring-primary/40 font-medium",
                                        error && "border-destructive",
                                    )}
                                >
                                    <span className="truncate">{selectedLabel || placeholder}</span>
                                    {isLoading ? (
                                        <Loader2 className="ml-2 h-4 w-4 animate-spin" />
                                    ) : (
                                        <ChevronDown className="ml-2 h-4 w-4 opacity-50" />
                                    )}
                                </Button>
                            </PopoverTrigger>

                            <PopoverContent
                                align="start"
                                side="bottom"
                                sideOffset={4}
                                className="w-full p-0 max-h-[min(320px,calc(100vh-120px))] overflow-hidden"
                                style={{
                                    width: "var(--radix-popover-trigger-width)",
                                }}
                            >
                                <Command shouldFilter={false} className="h-full">
                                    {canSearching && (
                                        <div className="sticky top-0 z-10 bg-popover">
                                            <CommandInput
                                                placeholder="Search..."
                                                value={search}
                                                onValueChange={handleSearchChange}
                                                autoFocus
                                            />
                                        </div>
                                    )}

                                    <CommandList className="max-h-65 overflow-y-auto overscroll-contain">
                                        <CommandEmpty>No results found</CommandEmpty>

                                        {groupOptions(filteredOptions).map((section) => (
                                            <CommandGroup key={section.heading ?? ""} heading={section.heading}>
                                                {section.options.map((option) => (
                                                    <CommandItem
                                                        key={option.value}
                                                        value={String(option.value)}
                                                        disabled={option.disabled}
                                                        onSelect={() => {
                                                            field.onChange(option.value);
                                                            onValueChange?.(String(option.value));
                                                            handleOpenChange(false);
                                                        }}
                                                        className="flex flex-col items-start"
                                                    >
                                                        <div className="flex items-center w-full">
                                                            <Check
                                                                className={cn(
                                                                    "mr-2 h-4 w-4 shrink-0",
                                                                    String(field.value) ===
                                                                        String(option.value)
                                                                        ? "opacity-100"
                                                                        : "opacity-0",
                                                                )}
                                                            />
                                                            <span className="font-medium">
                                                                {option.label}
                                                            </span>
                                                        </div>
                                                        {option.description && (
                                                            <span className="text-xs font-medium text-muted-foreground ml-6">
                                                                {option.description}
                                                            </span>
                                                        )}
                                                    </CommandItem>
                                                ))}
                                            </CommandGroup>
                                        ))}
                                    </CommandList>
                                </Command>
                            </PopoverContent>
                        </Popover>

                        {error?.message && <p role="alert" className="text-xs text-destructive">{error.message}</p>}

                        {description && !error && (
                            <p className="text-xs text-muted-foreground">{description}</p>
                        )}
                    </div>
                );
            }}
        />
    );
}

// ─── Standalone Filter Select (tanpa react-hook-form) ────────────────────────
type SelectFilterProps = {
    value?: string | number | null;
    onChange: (value: string | number) => void;
    onReset?: () => void;
    options?: Option[];
    placeholder?: string;
    className?: string;
    isLoading?: boolean;
    canSearching?: boolean;
    disabled?: boolean;
    size?: ButtonProps["size"];
    "aria-label"?: string;
    "aria-invalid"?: boolean;
    id?: string;
    variant?: ButtonProps["variant"];
    onSearchChange?: (value: string) => void;
    searchMaxLength?: number;
    footer?: React.ReactNode;
    // Server-side search (FU06): the caller gives the options that the server returned for the search text,
    // so the list shows them as they are. Without it, the options are filtered locally by label.
    serverSearch?: boolean;
    // The trigger text when no option holds the value, such as a chosen value outside the server answer.
    selectedLabel?: string;
    // The text of an empty list. null shows none, while the caller shows its own load or error state.
    emptyText?: React.ReactNode;
};

export function SelectFilter({
    value,
    onChange,
    onReset,
    options = [],
    placeholder = "Pilih opsi",
    className,
    isLoading = false,
    canSearching = false,
    disabled = false,
    size,
    "aria-label": ariaLabel,
    "aria-invalid": ariaInvalid,
    id,
    variant,
    onSearchChange,
    searchMaxLength,
    footer,
    serverSearch = false,
    selectedLabel: fallbackLabel,
    emptyText = "Tidak ada hasil",
}: SelectFilterProps) {
    const [open, setOpen] = React.useState(false);
    const [search, setSearch] = React.useState("");

    const handleSearchChange = (next: string) => {
        const text = searchMaxLength === undefined ? next : next.slice(0, searchMaxLength);
        setSearch(text);
        onSearchChange?.(text);
    };
    const handleOpenChange = (next: boolean) => {
        setOpen(next);
        if (!next) handleSearchChange("");
    };

    const selectedOption = options.find((opt) => String(opt.value) === String(value));
    const selectedLabel = selectedOption?.label ?? fallbackLabel ?? "";

    const filteredOptions = canSearching && !serverSearch
        ? options.filter((opt) => opt.label.toLowerCase().includes(search.trim().toLowerCase()))
        : options;

    const isActive = value !== undefined && value !== null && value !== "";

    return (
        <div className={cn("relative", className)}>
            <Popover open={open} onOpenChange={handleOpenChange} modal={true}>
                <PopoverTrigger asChild>
                    <Button
                        size={size}
                        variant={variant ?? (isActive ? "default" : "outline")}
                        role="combobox"
                        aria-expanded={open}
                        aria-label={ariaLabel}
                        aria-invalid={ariaInvalid}
                        id={id}
                        disabled={isLoading || disabled}
                        className={cn("w-full justify-between border-border shadow-none h-9 text-xs font-medium")}
                    >
                        <span className="truncate">{selectedLabel || placeholder}</span>
                        <div className="flex items-center shrink-0 ml-2">
                            {isLoading ? (
                                <Loader2 className="h-4 w-4 animate-spin" />
                            ) : isActive && onReset ? (
                                <X
                                    className="h-4 w-4 opacity-70 hover:opacity-100 transition-opacity cursor-pointer"
                                    onClick={(e) => {
                                        e.preventDefault();
                                        e.stopPropagation();
                                        onReset();
                                        handleOpenChange(false);
                                    }}
                                />
                            ) : (
                                <ChevronDown className="h-4 w-4 opacity-50" />
                            )}
                        </div>
                    </Button>
                </PopoverTrigger>

                <PopoverContent
                    align="start"
                    side="bottom"
                    sideOffset={4}
                    className="flex w-full flex-col p-0 max-h-[min(320px,calc(100vh-120px))] overflow-hidden"
                    style={{ width: "var(--radix-popover-trigger-width)" }}
                >
                    <Command shouldFilter={false} className="h-auto min-h-0 flex-1">
                        {canSearching && (
                            <div className="sticky top-0 z-10 bg-popover">
                                <CommandInput
                                    placeholder="Cari..."
                                    value={search}
                                    maxLength={searchMaxLength}
                                    onValueChange={handleSearchChange}
                                    autoFocus
                                />
                            </div>
                        )}

                        <CommandList className="max-h-65 overflow-y-auto overscroll-contain">
                            {emptyText !== null && <CommandEmpty>{emptyText}</CommandEmpty>}

                            <CommandGroup>
                                {isActive && onReset && (
                                    <CommandItem
                                        onSelect={() => {
                                            onReset();
                                            handleOpenChange(false);
                                        }}
                                        className="text-muted-foreground italic flex border-b rounded-none mb-1"
                                    >
                                        Hapus Filter...
                                    </CommandItem>
                                )}
                                {filteredOptions.length === 0 && !isActive && (
                                    <div className="py-6 text-center text-sm">Tidak ada opsi</div>
                                )}
                                {filteredOptions.map((option) => (
                                    <CommandItem
                                        key={option.value}
                                        value={String(option.value)}
                                        disabled={option.disabled}
                                        onSelect={() => {
                                            onChange(option.value);
                                            handleOpenChange(false);
                                        }}
                                        className="flex flex-col items-start"
                                    >
                                        <div className="flex items-center w-full">
                                            <Check
                                                className={cn(
                                                    "mr-2 h-4 w-4 shrink-0",
                                                    String(value) === String(option.value)
                                                        ? "opacity-100"
                                                        : "opacity-0",
                                                )}
                                            />
                                            <span className="font-medium">{option.label}</span>
                                        </div>
                                        {option.description && (
                                            <span className="text-xs font-medium text-muted-foreground ml-6">
                                                {option.description}
                                            </span>
                                        )}
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        </CommandList>
                    </Command>
                    {footer && <div className="shrink-0">{footer}</div>}
                </PopoverContent>
            </Popover>
        </div>
    );
}
