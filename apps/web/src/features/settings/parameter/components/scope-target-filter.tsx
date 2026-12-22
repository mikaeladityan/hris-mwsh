import { useState } from "react";
import { ChevronDown, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useDebounce } from "@/shared/hooks";
import { useScopeTargets } from "@/features/settings/scope-target/use.scope-target";
import type { ScopeLevel } from "../parameter-value";

interface Props {
    level: ScopeLevel;
    value: string | undefined;
    onChange: (id: string | undefined) => void;
}

/** Filter "Target" of the version table: a server search over the targets of one level (AC32). */
export function ScopeTargetFilter({ level, value, onChange }: Props) {
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState("");
    const [pickedName, setPickedName] = useState<string | null>(null);
    const term = useDebounce(search.trim(), 300);
    const targets = useScopeTargets({ level, ...(term ? { search: term } : {}) }, open);
    const items = (targets.data?.pages ?? []).flatMap((page) => page.items);
    const label = value ? (pickedName ?? items.find((item) => item.id === value)?.name ?? "Target terpilih") : "Semua Target";

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <div className="flex items-center gap-1">
                <PopoverTrigger asChild>
                    <Button type="button" variant="outline" size="sm" role="combobox" aria-expanded={open} aria-label="Target" className="h-9 w-48 justify-between">
                        <span className="truncate">{label}</span>
                        <ChevronDown aria-hidden className="size-4 opacity-50" />
                    </Button>
                </PopoverTrigger>
                {value && (
                    <Button type="button" variant="ghost" size="icon" aria-label="Hapus Target" onClick={() => onChange(undefined)}>
                        <X aria-hidden className="size-4" />
                    </Button>
                )}
            </div>
            <PopoverContent align="start" className="w-64 p-0">
                <Command shouldFilter={false}>
                    <CommandInput placeholder="Cari target..." value={search} onValueChange={setSearch} maxLength={100} />
                    <CommandList>
                        {targets.isLoading ? (
                            <p role="status" className="p-3 text-xs text-muted-foreground">Memuat target...</p>
                        ) : targets.isError ? (
                            // A failed request is not an empty result (FU04, DS-G06).
                            <div role="alert" className="flex flex-col items-start gap-2 p-3">
                                <p className="text-xs text-destructive">Target gagal dimuat.</p>
                                <Button type="button" variant="outline" size="sm" onClick={() => void targets.refetch()}>
                                    Coba Lagi
                                </Button>
                            </div>
                        ) : (
                            <CommandEmpty>Target tidak ditemukan.</CommandEmpty>
                        )}
                        <CommandGroup>
                            {items.map((item) => (
                                <CommandItem
                                    key={item.id}
                                    value={item.id}
                                    onSelect={() => {
                                        setPickedName(item.name);
                                        onChange(item.id);
                                        setOpen(false);
                                    }}
                                >
                                    <span className="flex flex-col">
                                        <span>{item.name}</span>
                                        {item.company_name && <span className="text-xs text-muted-foreground">{item.company_name}</span>}
                                    </span>
                                </CommandItem>
                            ))}
                        </CommandGroup>
                    </CommandList>
                </Command>
            </PopoverContent>
        </Popover>
    );
}
