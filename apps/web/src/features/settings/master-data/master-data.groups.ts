import type { MasterDataList } from "../settings-access";
import { MASTER_DATA_CONFIG } from "./master-data.labels";

/** A tab of Data Master. `contract-types` is a static route of the organization module, so it is not a `$list` value. */
export type MasterDataTabKey = MasterDataList | "contract-types";

export interface MasterDataTab {
    key: MasterDataTabKey;
    label: string;
    /** The route the tab opens. */
    to: string;
}

export interface MasterDataGroup {
    /** Page title and submenu text. */
    title: string;
    /** Tab order. The submenu opens the first tab. */
    tabs: readonly [MasterDataTab, ...MasterDataTab[]];
}

const listTab = (key: MasterDataList): MasterDataTab => ({ key, label: MASTER_DATA_CONFIG[key].label, to: `/master-data/${key}` });

/** The groups of Data Master (BR39). The page header and the sidebar both read this list. */
export const MASTER_DATA_GROUPS: readonly MasterDataGroup[] = [
    { title: "Perusahaan & Lokasi", tabs: [listTab("companies"), listTab("location-types"), listTab("locations")] },
    { title: "Penempatan", tabs: [listTab("assignment-types"), listTab("employee-types"), listTab("work-arrangements"), listTab("wfa-areas")] },
    {
        title: "Kontrak & Status",
        tabs: [{ key: "contract-types", label: "Jenis Kontrak", to: "/master-data/contract-types" }, listTab("status-change-reasons")],
    },
    // The schedule reference lists join this group later (user decision 2026-12-23).
    { title: "Kalender & Jadwal", tabs: [listTab("day-types")] },
    { title: "Privasi", tabs: [listTab("privacy-change-categories")] },
];

/** The group that holds the tab. Every tab key is in one group (`master-data-header.test.tsx`). */
export function masterDataGroupOf(key: MasterDataTabKey): MasterDataGroup {
    const group = MASTER_DATA_GROUPS.find(({ tabs }) => tabs.some((tab) => tab.key === key));
    if (!group) throw new Error(`No Data Master group holds "${key}"`);
    return group;
}
