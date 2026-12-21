import { useState } from "react";
import { ChevronsUpDown, Loader2, Plus } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Command, CommandEmpty, CommandGroup, CommandInput, CommandItem, CommandList } from "@/components/ui/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { RequestPositionSchema } from "@hris/shared/rbac/position/position.schema";
import { useFormPosition, usePositions } from "../use.position";

const normalize = (value: string) => value.trim().toLocaleLowerCase("id");

/**
 * Creatable Position select for "Tambah jabatan". Picks an existing non-system Position,
 * or creates one (POST /rbac/positions, last rank) and picks it. Render inside `<Can perm={roleManage}>`.
 */
export function PositionPicker({ excludeIds, disabled = false, onPick }: {
    /** Positions that already have a Role in this Division. */
    excludeIds: ReadonlySet<string>;
    disabled?: boolean;
    onPick: (positionId: string) => Promise<void>;
}) {
    const [open, setOpen] = useState(false);
    const [search, setSearch] = useState("");
    const { positions, isLoading } = usePositions();
    const { create } = useFormPosition();

    const term = search.trim();
    const options = positions.filter((position) => !excludeIds.has(position.id));
    const visible = term ? options.filter((position) => normalize(position.name).includes(normalize(term))) : options;
    const exists = positions.some((position) => normalize(position.name) === normalize(term));
    const canCreate = term !== "" && !exists && RequestPositionSchema.safeParse({ name: term }).success;

    const close = () => {
        setOpen(false);
        setSearch("");
    };
    const pick = async (positionId: string) => {
        close();
        await onPick(positionId);
    };
    const createAndPick = async () => {
        try {
            const created = await create.mutateAsync({ name: term });
            await pick(created.id);
        } catch {
            // useFormPosition shows the API error (for example a duplicate name) as a toast.
        }
    };

    return (
        <Popover open={open} onOpenChange={(next) => (next ? setOpen(true) : close())}>
            <PopoverTrigger asChild>
                <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    role="combobox"
                    aria-expanded={open}
                    aria-label="Tambah jabatan dari posisi"
                    disabled={disabled || isLoading}
                    className="h-9 w-full justify-between text-xs"
                >
                    <span className="flex items-center gap-2">
                        <Plus className="size-4" aria-hidden />
                        Tambah jabatan
                    </span>
                    {isLoading || create.isPending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : <ChevronsUpDown className="size-4 opacity-50" aria-hidden />}
                </Button>
            </PopoverTrigger>
            <PopoverContent align="start" className="p-0" style={{ width: "var(--radix-popover-trigger-width)" }}>
                <Command shouldFilter={false}>
                    <CommandInput placeholder="Cari atau ketik posisi baru..." value={search} onValueChange={setSearch} maxLength={100} />
                    <CommandList>
                        <CommandEmpty>{term ? "Posisi tidak ditemukan." : "Semua posisi sudah dipakai di divisi ini."}</CommandEmpty>
                        {visible.length > 0 && (
                            <CommandGroup heading="Posisi">
                                {visible.map((position) => (
                                    <CommandItem key={position.id} value={position.id} onSelect={() => void pick(position.id)}>
                                        <span className="min-w-0 flex-1 truncate">{position.name}</span>
                                        <span className="shrink-0 text-[10px] tabular-nums text-muted-foreground">Rank {position.rank ?? "—"}</span>
                                    </CommandItem>
                                ))}
                            </CommandGroup>
                        )}
                        {canCreate && (
                            <CommandGroup heading="Posisi baru">
                                <CommandItem value={`create:${term}`} disabled={create.isPending} onSelect={() => void createAndPick()}>
                                    <Plus className="size-4" aria-hidden />
                                    Buat posisi “{term}”
                                </CommandItem>
                            </CommandGroup>
                        )}
                    </CommandList>
                </Command>
            </PopoverContent>
        </Popover>
    );
}
