import { useState } from "react";
import { Check, ChevronsUpDown, Loader2 } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
    Command,
    CommandEmpty,
    CommandGroup,
    CommandInput,
    CommandItem,
    CommandList,
} from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { cn } from "@/lib/utils";
import { useMasterUserSelect } from "../use.user";
import { masterUserLabel, type ResponseMasterUserDTO } from "../user.schema";

interface UserSelectProps {
    /** Selected account id (uuid), or null when nothing is chosen. */
    value?: string | null;
    onChange: (user_id: string | null) => void;
    /** Pre-known selection so the trigger shows a label before the list loads. */
    selectedUser?: ResponseMasterUserDTO | null;
    placeholder?: string;
    disabled?: boolean;
    className?: string;
}

/**
 * Thin server-driven user picker backed by `GET /api/app/master/users`
 * (`master:user:read`). Search is debounced server-side, so cmdk's client-side
 * filter is disabled. Consumers: rbac position assignment.
 */
export function UserSelect({
    value,
    onChange,
    selectedUser,
    placeholder = "Pilih user...",
    disabled,
    className,
}: UserSelectProps) {
    const [open, setOpen] = useState(false);
    const { search, setSearch, options, isFetching, isError, isForbidden } = useMasterUserSelect();

    const selected = options.find((u) => u.id === value) ?? selectedUser ?? null;
    const showSpinner = isFetching && options.length === 0;

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <PopoverTrigger asChild>
                <Button
                    variant="outline"
                    role="combobox"
                    aria-expanded={open}
                    disabled={disabled}
                    className={cn("w-full justify-between h-9 font-normal", className)}
                >
                    <span className="flex items-center gap-2 truncate">
                        {selected ? (
                            <>
                                <span className="truncate">{masterUserLabel(selected)}</span>
                                <span className="text-muted-foreground truncate text-xs">
                                    {selected.email}
                                </span>
                            </>
                        ) : (
                            <span className="text-muted-foreground">{placeholder}</span>
                        )}
                    </span>
                    <ChevronsUpDown className="h-4 w-4 opacity-50 shrink-0" />
                </Button>
            </PopoverTrigger>
            <PopoverContent className="p-0" style={{ width: "var(--radix-popover-trigger-width)" }}>
                <Command shouldFilter={false}>
                    <CommandInput
                        placeholder="Cari nama atau email..."
                        className="h-9"
                        value={search}
                        onValueChange={setSearch}
                    />
                    <CommandList>
                        {isForbidden ? (
                            <CommandEmpty>Tidak punya akses memilih user.</CommandEmpty>
                        ) : isError ? (
                            <CommandEmpty>Gagal memuat user.</CommandEmpty>
                        ) : showSpinner ? (
                            <div className="flex items-center justify-center gap-2 py-6 text-xs text-muted-foreground">
                                <Loader2 className="h-3.5 w-3.5 animate-spin" /> Memuat...
                            </div>
                        ) : (
                            <CommandEmpty>Tidak ditemukan.</CommandEmpty>
                        )}
                        {!isError && options.length > 0 && (
                            <CommandGroup>
                                {options.map((u) => (
                                    <CommandItem
                                        key={u.id}
                                        value={u.id}
                                        onSelect={() => {
                                            onChange(u.id === value ? null : u.id);
                                            setOpen(false);
                                        }}
                                    >
                                        <Check
                                            className={cn(
                                                "h-4 w-4 mr-2 shrink-0",
                                                value === u.id ? "opacity-100" : "opacity-0",
                                            )}
                                        />
                                        <span className="truncate">{masterUserLabel(u)}</span>
                                        <span className="ml-auto pl-2 text-[11px] text-muted-foreground shrink-0 truncate">
                                            {u.email}
                                        </span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        )}
                    </CommandList>
                </Command>
            </PopoverContent>
        </Popover>
    );
}
