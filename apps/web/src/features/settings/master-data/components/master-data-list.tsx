import { useCallback, useState } from "react";
import type { QuerySettingsMasterDataSearchDTO } from "@hris/shared/settings/search.schema";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import { MASTER_DATA_LISTS, type MasterDataList as MasterDataListKey } from "@/features/settings/settings-access";
import { MASTER_DATA_CONFIG } from "../master-data.labels";
import { CompanyFilter } from "./company-filter";
import { MasterDataPanel, type PanelTarget } from "./master-data-panel";
import { CompaniesView, LocationsView, ReferenceItemsView } from "./master-data-views";

interface Props {
    list: MasterDataListKey;
    search: QuerySettingsMasterDataSearchDTO;
    onSearchChange: (patch: Partial<QuerySettingsMasterDataSearchDTO>) => void;
    onListChange: (list: MasterDataListKey) => void;
}

/**
 * Master data list (`ui.md` → List `/system-settings/master-data/$list`): list report, infinite, one list per `$list`.
 * "Daftar" switches the route. The side panel creates and edits (DS-F04).
 */
export function MasterDataList({ list, search, onSearchChange, onListChange }: Props) {
    const { has } = usePermissions();
    const [panel, setPanel] = useState<PanelTarget | null>(null);
    // A company is added or deleted only with the all-companies key (BR27, AC33); the route already needs `master-data:manage`.
    const canCreate = list !== "companies" || has(PERMISSIONS.company.accessAll);

    const commitSearch = useCallback((value: string) => onSearchChange({ search: value || undefined }), [onSearchChange]);
    const searchInput = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const openCreate = useCallback(() => setPanel(createTarget(list)), [list]);
    const closePanel = useCallback(() => setPanel(null), []);
    const reset = useCallback(() => onSearchChange({ search: undefined, active: true, company_id: undefined }), [onSearchChange]);

    const view = { search, canCreate, onCreate: openCreate, onEdit: setPanel, onReset: reset };

    return (
        <div className="flex w-full flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                    <span className="text-sm font-bold text-foreground" aria-hidden>
                        Daftar
                    </span>
                    <Select value={list} onValueChange={(next) => onListChange(toList(next))}>
                        <SelectTrigger aria-label="Daftar" className="h-9 w-48">
                            <SelectValue />
                        </SelectTrigger>
                        <SelectContent>
                            {MASTER_DATA_LISTS.map((key) => (
                                <SelectItem key={key} value={key}>
                                    {MASTER_DATA_CONFIG[key].label}
                                </SelectItem>
                            ))}
                        </SelectContent>
                    </Select>
                </div>
                {canCreate && (
                    <Button type="button" className="font-bold" onClick={openCreate}>
                        + Tambah
                    </Button>
                )}
            </div>

            <div className="flex flex-wrap items-center gap-2">
                <Input
                    aria-label="Cari kode atau nama"
                    placeholder="Cari kode atau nama"
                    maxLength={100}
                    value={searchInput.value}
                    onChange={(event) => searchInput.setValue(event.target.value)}
                    className="h-9 w-full sm:w-64"
                />
                <Select value={String(search.active)} onValueChange={(next) => onSearchChange({ active: next === "true" })}>
                    <SelectTrigger aria-label="Status" className="h-9 w-full sm:w-40">
                        <SelectValue />
                    </SelectTrigger>
                    <SelectContent>
                        <SelectItem value="true">Aktif</SelectItem>
                        <SelectItem value="false">Nonaktif</SelectItem>
                    </SelectContent>
                </Select>
                {list === "locations" && <CompanyFilter value={search.company_id} onChange={(id) => onSearchChange({ company_id: id })} />}
            </div>

            {list === "companies" && <CompaniesView {...view} />}
            {list === "locations" && <LocationsView {...view} />}
            {(list === "location-types" || list === "employee-types") && <ReferenceItemsView key={list} list={list} {...view} />}

            <MasterDataPanel target={panel} onClose={closePanel} />
        </div>
    );
}

/** The panel target of "+ Tambah": no row. */
const createTarget = (list: MasterDataListKey): PanelTarget => ({ list });

/** The select only offers valid lists; an unknown value keeps the first list. */
function toList(value: string): MasterDataListKey {
    return MASTER_DATA_LISTS.find((key) => key === value) ?? MASTER_DATA_LISTS[0];
}
