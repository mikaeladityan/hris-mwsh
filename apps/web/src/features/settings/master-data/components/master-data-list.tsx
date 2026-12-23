import { Link } from "@tanstack/react-router";
import { useCallback, useState } from "react";
import type { QuerySettingsMasterDataSearchDTO } from "@hris/shared/settings/search.schema";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
import { usePermissions } from "@/features/auth/use.permissions";
import { PERMISSIONS } from "@/shared/permissions";
import { useDebouncedUrlInput } from "@/shared/hooks";
import type { MasterDataList as MasterDataListKey } from "@/features/settings/settings-access";
import { isImportList } from "../import/import.rules";
import { MASTER_DATA_CONFIG } from "../master-data.labels";
import { CompanyFilter } from "./company-filter";
import { MasterDataHeader } from "./master-data-header";
import { MasterDataPanel, type PanelTarget } from "./master-data-panel";
import { CompaniesView, LocationsView, ReferenceItemsView, type ViewProps } from "./master-data-views";

interface Props {
    list: MasterDataListKey;
    search: QuerySettingsMasterDataSearchDTO;
    onSearchChange: (patch: Partial<QuerySettingsMasterDataSearchDTO>) => void;
}

/**
 * Master data list (`ui.md` → List `/master-data/$list`): list report, infinite, one list per `$list`. The tabs of the
 * group switch the route. The side panel creates and edits (DS-F04).
 */
export function MasterDataList({ list, search, onSearchChange }: Props) {
    const { has } = usePermissions();
    const [panel, setPanel] = useState<PanelTarget | null>(null);
    // A company is added or deleted only with the all-companies key (BR27, AC33); the route already needs `master-data:manage`.
    const canCreate = list !== "companies" || has(PERMISSIONS.company.accessAll);
    // The import button needs the same keys as the import routes (BR53, BR57, AC62); the API decides. Two lists have no import.
    const canImport = isImportList(list) && has(PERMISSIONS.masterData.manage) && canCreate;
    const openCreate = useCallback(() => setPanel(createTarget(list)), [list]);
    const closePanel = useCallback(() => setPanel(null), []);

    return (
        <div className="flex w-full flex-col gap-4">
            <MasterDataHeader
                active={list}
                action={
                    <div className="flex flex-wrap items-center gap-2">
                        {canImport && (
                            <Button asChild variant="outline">
                                {/* `canImport` is true only for an importable list. */}
                                <Link to="/master-data/import/$list" params={{ list }}>
                                    Impor CSV
                                </Link>
                            </Button>
                        )}
                        {canCreate && (
                            <Button type="button" className="font-bold" onClick={openCreate}>
                                + Tambah {MASTER_DATA_CONFIG[list].object}
                            </Button>
                        )}
                    </div>
                }
            />
            {/* The key ends the debounce timer of the previous list, so its search text never reaches this one (AC61). */}
            <ListRegion key={list} list={list} search={search} onSearchChange={onSearchChange} canCreate={canCreate} onCreate={openCreate} onEdit={setPanel} />
            <MasterDataPanel target={panel} onClose={closePanel} />
        </div>
    );
}

/** The filter row and the table of one list. */
function ListRegion({ list, search, onSearchChange, ...actions }: Props & Pick<ViewProps, "canCreate" | "onCreate" | "onEdit">) {
    const commitSearch = useCallback((value: string) => onSearchChange({ search: value || undefined }), [onSearchChange]);
    const searchInput = useDebouncedUrlInput(search.search ?? "", commitSearch);
    const reset = useCallback(() => onSearchChange({ search: undefined, active: true, company_id: undefined }), [onSearchChange]);
    const view = { search, onReset: reset, ...actions };

    return (
        <div className="flex flex-col gap-3">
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
            {list !== "companies" && list !== "locations" && <ReferenceItemsView list={list} {...view} />}
        </div>
    );
}

/** The panel target of "+ Tambah": no row. */
const createTarget = (list: MasterDataListKey): PanelTarget => ({ list });
