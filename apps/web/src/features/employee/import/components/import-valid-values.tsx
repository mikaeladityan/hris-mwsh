import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { useDivisionLookup, usePositionLookup } from "@/features/organization/use.organization";
import { useLookupCompanies, useLookupLocations, useLookupReferenceItems } from "@/features/settings/lookup/use.lookup";
import { feedRows } from "@/features/settings/settings-feed";
import { IMPORT_FIXED_LISTS, IMPORT_NEW_POSITION_NOTE } from "../import.labels";

type ValueRow = { key: string; code?: string; name: string };

type ValueGroupProps = {
    title: string;
    rows: readonly ValueRow[];
    isLoading: boolean;
    /** Set for a paged lookup that has more pages. */
    onMore?: () => void;
    loadingMore?: boolean;
};

function ValueGroup({ title, rows, isLoading, onMore, loadingMore }: ValueGroupProps) {
    return (
        <section aria-label={title} className="flex flex-col gap-2">
            <h3 className="text-sm font-semibold">{title}</h3>
            {isLoading ? (
                <Skeleton className="h-16 w-full" />
            ) : rows.length === 0 ? (
                <p className="text-sm text-muted-foreground">Belum ada data.</p>
            ) : (
                <Table>
                    <TableHeader>
                        <TableRow>
                            <TableHead>Kode</TableHead>
                            <TableHead>Nama</TableHead>
                        </TableRow>
                    </TableHeader>
                    <TableBody>
                        {rows.map((row) => (
                            <TableRow key={row.key}>
                                <TableCell className="font-medium">{row.code ?? "-"}</TableCell>
                                <TableCell>{row.name}</TableCell>
                            </TableRow>
                        ))}
                    </TableBody>
                </Table>
            )}
            {onMore && (
                <Button type="button" variant="outline" size="sm" className="w-fit" onClick={onMore} disabled={loadingMore}>
                    Muat lebih banyak
                </Button>
            )}
        </section>
    );
}

function FixedLists() {
    return (
        <>
            {IMPORT_FIXED_LISTS.map((list) => (
                <section key={list.id} aria-label={list.title} className="flex flex-col gap-2">
                    <h3 className="text-sm font-semibold">{list.title}</h3>
                    <Table>
                        <TableHeader>
                            <TableRow>
                                <TableHead>Nilai</TableHead>
                                <TableHead>Teks yang diterima</TableHead>
                            </TableRow>
                        </TableHeader>
                        <TableBody>
                            {list.entries.map((entry) => (
                                <TableRow key={entry.stored}>
                                    <TableCell className="font-medium">{entry.stored}</TableCell>
                                    <TableCell>{entry.texts.join(", ")}</TableCell>
                                </TableRow>
                            ))}
                        </TableBody>
                    </Table>
                </section>
            ))}
        </>
    );
}

/**
 * The table "Nilai yang sah" of step 1: the values that the columns accept (`employee/ui.md` → Import wizard).
 * The master data comes from the existing lookups, which need no permission key. The fixed lists are in code.
 */
export function ImportValidValues() {
    const companies = useLookupCompanies({});
    const locations = useLookupLocations({});
    const types = useLookupReferenceItems("employee_type", {});
    const arrangements = useLookupReferenceItems("work_arrangement", {});
    const divisions = useDivisionLookup();
    const positions = usePositionLookup();

    const coded = (feed: typeof companies): ValueRow[] => feedRows(feed.data).rows.map((item) => ({ key: item.id, code: item.code, name: item.name }));
    const named = (items: { id: string; name: string }[] | undefined): ValueRow[] => (items ?? []).map((item) => ({ key: item.id, name: item.name }));
    const more = (feed: typeof companies) => (feed.hasNextPage ? () => void feed.fetchNextPage() : undefined);

    return (
        <div data-testid="import-valid-values" className="flex flex-col gap-4">
            <h2 className="text-base font-semibold">Nilai yang sah</h2>
            <p className="text-sm text-muted-foreground">{IMPORT_NEW_POSITION_NOTE}</p>
            <ValueGroup title="Perusahaan" rows={coded(companies)} isLoading={companies.isLoading} onMore={more(companies)} loadingMore={companies.isFetchingNextPage} />
            <ValueGroup title="Divisi" rows={named(divisions.data?.items)} isLoading={divisions.isLoading} />
            <ValueGroup title="Posisi" rows={named(positions.data?.items)} isLoading={positions.isLoading} />
            <ValueGroup title="Lokasi" rows={coded(locations)} isLoading={locations.isLoading} onMore={more(locations)} loadingMore={locations.isFetchingNextPage} />
            <ValueGroup title="Tipe Karyawan" rows={coded(types)} isLoading={types.isLoading} onMore={more(types)} loadingMore={types.isFetchingNextPage} />
            <ValueGroup title="Mode Kerja" rows={coded(arrangements)} isLoading={arrangements.isLoading} onMore={more(arrangements)} loadingMore={arrangements.isFetchingNextPage} />
            <FixedLists />
        </div>
    );
}
