import { useEffect, useState } from "react";
import { ChevronDown, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { useDebounce } from "@/shared/hooks";
import { useLookupCompanies } from "@/features/settings/lookup/use.lookup";

interface Props {
    value: string | undefined;
    onChange: (id: string | undefined) => void;
}

/**
 * Filter "Perusahaan" of the locations list: a combobox with a server search of the company lookup (no key needed, ADR 0036).
 * A company id from the URL shows its name: the unfiltered feed loads pages until it holds that id.
 */
export function CompanyFilter({ value, onChange }: Props) {
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState("");
    const term = useDebounce(search.trim(), 300);
    const known = useLookupCompanies({});
    const found = useLookupCompanies(term ? { search: term } : {});
    const knownItems = (known.data?.pages ?? []).flatMap((page) => page.items);
    const items = (found.data?.pages ?? []).flatMap((page) => page.items);
    const selectedName = value ? knownItems.find((item) => item.id === value)?.name : undefined;
    const scanMore = Boolean(value) && !selectedName && known.hasNextPage && !known.isFetchingNextPage;

    useEffect(() => {
        if (scanMore) void known.fetchNextPage();
    }, [scanMore, known]);

    const label = value ? (selectedName ?? "Memuat perusahaan...") : "Semua Perusahaan";

    return (
        <Popover open={open} onOpenChange={setOpen}>
            <div className="flex items-center gap-1">
                <PopoverTrigger asChild>
                    <Button type="button" variant="outline" size="sm" role="combobox" aria-expanded={open} aria-label="Perusahaan" className="h-9 w-56 justify-between">
                        <span className="truncate">{label}</span>
                        <ChevronDown aria-hidden className="size-4 opacity-50" />
                    </Button>
                </PopoverTrigger>
                {value && (
                    <Button type="button" variant="ghost" size="icon" aria-label="Hapus Perusahaan" onClick={() => onChange(undefined)}>
                        <X aria-hidden className="size-4" />
                    </Button>
                )}
            </div>
            <PopoverContent align="start" className="w-64 p-0">
                <Command shouldFilter={false}>
                    <CommandInput placeholder="Cari perusahaan..." value={search} onValueChange={setSearch} maxLength={100} />
                    <CommandList>
                        {found.isLoading ? (
                            <p role="status" className="p-3 text-xs text-muted-foreground">Memuat perusahaan...</p>
                        ) : (
                            <CommandEmpty>Perusahaan tidak ditemukan.</CommandEmpty>
                        )}
                        <CommandGroup>
                            {items.map((item) => (
                                <CommandItem
                                    key={item.id}
                                    value={item.id}
                                    onSelect={() => {
                                        onChange(item.id);
                                        setOpen(false);
                                    }}
                                >
                                    <span className="flex flex-col">
                                        <span>{item.name}</span>
                                        <span className="text-xs text-muted-foreground">{item.code}</span>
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
