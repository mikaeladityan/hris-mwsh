import type {
    QuerySettingsCompanyDTO,
    QuerySettingsLocationDTO,
    QuerySettingsReferenceItemDTO,
} from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as masterDataService from "./master-data.service";

export const masterDataQueries = {
    companies: (filters: SettingsFeedFilters<QuerySettingsCompanyDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, "companies", filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listCompanies({ ...filters, ...paging }),
        ),
    locations: (filters: SettingsFeedFilters<QuerySettingsLocationDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, "locations", filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listLocations({ ...filters, ...paging }),
        ),
    items: (kind: string, filters: SettingsFeedFilters<QuerySettingsReferenceItemDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, "items", kind, filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listItems(kind, { ...filters, ...paging }),
        ),
};
