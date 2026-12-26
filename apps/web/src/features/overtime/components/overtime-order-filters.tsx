import { useCallback, useState } from "react";
import { SlidersHorizontal } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { DateRangePickerFilter } from "@/components/ui/form/date-picker";
import { SelectFilter, type Option } from "@/components/ui/form/select";
import { Input } from "@/components/ui/input";
import type { OvertimeDayTypeDTO, OvertimeOrderStatusDTO } from "@/lib/contract-types";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { countOrderFilters, normalizeSearchText, type OrderListSearch } from "../overtime-orders.search";
import { DAY_TYPE_LABELS, ORDER_STATUS_LABELS } from "../overtime.labels";

const STATUS_OPTIONS: Option[] = Object.entries(ORDER_STATUS_LABELS).map(([value, label]) => ({ value, label }));
const DAY_TYPE_OPTIONS: Option[] = Object.entries(DAY_TYPE_LABELS).map(([value, label]) => ({ value, label }));

interface Props {
    search: OrderListSearch;
    onSearch: (next: OrderListSearch) => void;
    /** The committed text of the search field. It lives in the page state, not in the URL (FS11). */
    searchText: string;
    onSearchText: (next: string) => void;
}

/**
 * The toolbar of `/lembur/perintah` (overtime ui.md → Screen design decisions; DS-G01): a search field for the employee name
 * or number, and a filter dialog with Status, Jenis Hari, and Periode. The search runs on the server before the paging. The
 * URL holds ids and dates, never a name (FS11): the text stays in the page state. A filter or search change resets the page (FD04).
 */
export function OvertimeOrderFilters({ search, onSearch, searchText, onSearchText }: Props) {
    const [open, setOpen] = useState(false);
    const active = countOrderFilters(search);
    const apply = (patch: Partial<OrderListSearch>) => onSearch({ ...search, ...patch, page: 1 });
    // A text of one character is not a search (the API needs 2 to 100): the state then holds no search.
    const commitSearch = useCallback(
        (value: string) => {
            const next = normalizeSearchText(value) ?? "";
            // No change of the value: no update (a one-character text would otherwise commit again and again).
            if (next === searchText) return;
            onSearchText(next);
            if (search.page !== 1) onSearch({ ...search, page: 1 });
        },
        [onSearch, onSearchText, search, searchText],
    );
    const searchInput = useDebouncedUrlInput(searchText, commitSearch);

    return (
        <div className="flex flex-wrap items-center gap-2">
            <Input
                aria-label="Cari karyawan"
                placeholder="Cari nama atau nomor karyawan"
                maxLength={100}
                value={searchInput.value}
                onChange={(event) => searchInput.setValue(event.target.value)}
                className="h-9 w-full sm:w-72"
            />
            <Button type="button" variant="outline" className="h-9" onClick={() => setOpen(true)}>
                <SlidersHorizontal aria-hidden className="size-4" /> Filter{active > 0 ? ` (${active})` : ""}
            </Button>
            <Dialog open={open} onOpenChange={setOpen}>
                <DialogContent className="sm:max-w-md">
                    <DialogHeader>
                        <DialogTitle>Filter Perintah Lembur</DialogTitle>
                        <DialogDescription>Pilih status, jenis hari, atau periode.</DialogDescription>
                    </DialogHeader>
                    <div className="flex flex-col gap-3">
                        <SelectFilter
                            aria-label="Status"
                            value={search.status ?? null}
                            onChange={(value) => apply({ status: value as OvertimeOrderStatusDTO })}
                            onReset={() => apply({ status: undefined })}
                            options={STATUS_OPTIONS}
                            placeholder="Semua Status"
                        />
                        <SelectFilter
                            aria-label="Jenis Hari"
                            value={search.day_type ?? null}
                            onChange={(value) => apply({ day_type: value as OvertimeDayTypeDTO })}
                            onReset={() => apply({ day_type: undefined })}
                            options={DAY_TYPE_OPTIONS}
                            placeholder="Semua Jenis Hari"
                        />
                        <DateRangePickerFilter from={search.from} to={search.to} onChange={(range) => apply({ from: range.from, to: range.to })} placeholder="Periode" />
                    </div>
                    <DialogFooter>
                        <Button type="button" variant="outline" disabled={active === 0} onClick={() => onSearch({ page: 1 })}>
                            Reset Filter
                        </Button>
                        <Button type="button" onClick={() => setOpen(false)}>
                            Selesai
                        </Button>
                    </DialogFooter>
                </DialogContent>
            </Dialog>
        </div>
    );
}
