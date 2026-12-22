import { useCallback, useMemo, useState } from "react";
import { useSetAtom } from "jotai";
import type { QuerySettingsMasterDataSearchDTO } from "@hris/shared/settings/search.schema";
import { ConfirmDialog } from "@/components/ui/dialog/dialog.confirm";
import { errorAtom } from "@/shared/store";
import type { ResponseSettingsCompanyDTO, ResponseSettingsLocationDTO, ResponseSettingsReferenceItemDTO } from "@/lib/contract-types";
import { MASTER_DATA_CONFIG } from "../master-data.labels";
import { useActionMasterData, useCompanyList, useFormMasterData, useLocationList, useReferenceItemList } from "../use.master-data";
import { companyColumns, locationColumns, referenceItemColumns, type RowActions } from "./master-data-columns";
import type { PanelTarget } from "./master-data-panel";
import { MasterDataTable } from "./master-data-table";

export interface ViewProps {
    search: QuerySettingsMasterDataSearchDTO;
    /** Company deletes and creates need `company:access:all` (BR27); other lists need `master-data:manage` only. */
    canCreate: boolean;
    onCreate: () => void;
    onEdit: (target: PanelTarget) => void;
    onReset: () => void;
}

const textFilter = (search: QuerySettingsMasterDataSearchDTO) => ({
    ...(search.search ? { search: search.search } : {}),
    active: search.active,
});
const isFiltered = (search: QuerySettingsMasterDataSearchDTO) => Boolean(search.search || search.active === false || search.company_id);

/** A failed deactivate or activate has no form to show it: it shows as a toast. */
function useReportToggleFailure() {
    const setToast = useSetAtom(errorAtom);
    return useCallback(
        (error: unknown) => setToast({ message: error instanceof Error ? error.message : "Status gagal diubah. Coba lagi." }),
        [setToast],
    );
}

/** "Hapus <objek> <kode>?" (DS-O06). The dialog stays open when the delete fails; the hook shows the toast. */
function RemoveDialog({ object, code, onConfirm, onClose }: { object: string; code: string | null; onConfirm: () => Promise<void>; onClose: () => void }) {
    return (
        <ConfirmDialog
            open={code !== null}
            onOpenChange={(open) => !open && onClose()}
            title={`Hapus ${object} ${code ?? ""}?`}
            description="Data yang dihapus tidak dapat dikembalikan. Untuk menyimpan riwayat, pilih Nonaktifkan."
            confirmLabel="Hapus"
            variant="destructive"
            onConfirm={onConfirm}
        />
    );
}

/** Runs the confirmed delete; the dialog closes by `ConfirmDialog` on success. */
function useRemoval<TRow extends { id: string; code: string }>(run: (row: TRow) => Promise<unknown>) {
    const [row, setRow] = useState<TRow | null>(null);
    const confirm = async () => {
        if (row) await run(row);
    };
    return { row, ask: setRow, close: () => setRow(null), confirm };
}

export function CompaniesView({ search, canCreate, onCreate, onEdit, onReset }: ViewProps) {
    const feed = useCompanyList(textFilter(search));
    const { updateCompany } = useFormMasterData();
    const { removeCompany } = useActionMasterData();
    const reportFailure = useReportToggleFailure();
    const removal = useRemoval((row: ResponseSettingsCompanyDTO) => removeCompany.mutateAsync(row.id));
    const toggle = updateCompany.mutateAsync;
    const columns = useMemo(
        () =>
            companyColumns({
                // Deleting a company needs both keys (BR27); the list shows the row menu to `master-data:manage` only.
                canRemove: canCreate,
                onEdit: (row) => onEdit({ list: "companies", row }),
                onToggle: (row) => void toggle({ id: row.id, body: { active: !row.active } }).catch(reportFailure),
                onRemove: removal.ask,
            } satisfies RowActions<ResponseSettingsCompanyDTO>),
        [canCreate, onEdit, toggle, reportFailure, removal.ask],
    );
    return (
        <>
            <MasterDataTable
                feed={feed}
                columns={columns}
                object="Perusahaan"
                title="Perusahaan"
                tableId="settings-master-data-companies"
                filtered={isFiltered(search)}
                onReset={onReset}
                onCreate={canCreate ? onCreate : undefined}
            />
            <RemoveDialog object="Perusahaan" code={removal.row?.code ?? null} onConfirm={removal.confirm} onClose={removal.close} />
        </>
    );
}

export function LocationsView({ search, canCreate, onCreate, onEdit, onReset }: ViewProps) {
    const feed = useLocationList({ ...textFilter(search), ...(search.company_id ? { company_id: search.company_id } : {}) });
    const { updateLocation } = useFormMasterData();
    const { removeLocation } = useActionMasterData();
    const reportFailure = useReportToggleFailure();
    const removal = useRemoval((row: ResponseSettingsLocationDTO) => removeLocation.mutateAsync(row.id));
    const toggle = updateLocation.mutateAsync;
    const columns = useMemo(
        () =>
            locationColumns({
                canRemove: true,
                onEdit: (row) => onEdit({ list: "locations", row }),
                onToggle: (row) => void toggle({ id: row.id, body: { active: !row.active } }).catch(reportFailure),
                onRemove: removal.ask,
            } satisfies RowActions<ResponseSettingsLocationDTO>),
        [onEdit, toggle, reportFailure, removal.ask],
    );
    return (
        <>
            <MasterDataTable
                feed={feed}
                columns={columns}
                object="Lokasi"
                title="Lokasi"
                tableId="settings-master-data-locations"
                filtered={isFiltered(search)}
                onReset={onReset}
                onCreate={canCreate ? onCreate : undefined}
            />
            <RemoveDialog object="Lokasi" code={removal.row?.code ?? null} onConfirm={removal.confirm} onClose={removal.close} />
        </>
    );
}

export function ReferenceItemsView({ list, search, canCreate, onCreate, onEdit, onReset }: ViewProps & { list: "location-types" | "employee-types" }) {
    const { kind = "", object } = MASTER_DATA_CONFIG[list];
    const feed = useReferenceItemList(kind, textFilter(search));
    const { updateItem } = useFormMasterData();
    const { removeItem } = useActionMasterData();
    const reportFailure = useReportToggleFailure();
    const removal = useRemoval((row: ResponseSettingsReferenceItemDTO) => removeItem.mutateAsync({ kind, id: row.id }));
    const toggle = updateItem.mutateAsync;
    const columns = useMemo(
        () =>
            referenceItemColumns({
                canRemove: true,
                onEdit: (row) => onEdit({ list, row }),
                onToggle: (row) => void toggle({ kind, id: row.id, body: { active: !row.active } }).catch(reportFailure),
                onRemove: removal.ask,
            } satisfies RowActions<ResponseSettingsReferenceItemDTO>),
        [list, kind, onEdit, toggle, reportFailure, removal.ask],
    );
    return (
        <>
            <MasterDataTable
                feed={feed}
                columns={columns}
                object={object}
                title={object}
                tableId={`settings-master-data-${list}`}
                filtered={isFiltered(search)}
                onReset={onReset}
                onCreate={canCreate ? onCreate : undefined}
            />
            <RemoveDialog object={object} code={removal.row?.code ?? null} onConfirm={removal.confirm} onClose={removal.close} />
        </>
    );
}
