import type {
    QuerySettingsCompanyDTO,
    QuerySettingsLocationDTO,
    QuerySettingsReferenceItemDTO,
} from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_LIST_TAKE } from "../settings-keys";
import * as masterDataService from "./master-data.service";

// Every key carries the signed-in account id (`scope`) as its second part.
export const masterDataQueries = {
    companies: (scope: string, filters: SettingsFeedFilters<QuerySettingsCompanyDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, scope, "companies", filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listCompanies({ ...filters, ...paging }),
        ),
    locations: (scope: string, filters: SettingsFeedFilters<QuerySettingsLocationDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, scope, "locations", filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listLocations({ ...filters, ...paging }),
        ),
    items: (scope: string, kind: string, filters: SettingsFeedFilters<QuerySettingsReferenceItemDTO>) =>
        settingsFeed([...SETTINGS_KEYS.masterData, scope, "items", kind, filters], SETTINGS_LIST_TAKE, (paging) =>
            masterDataService.listItems(kind, { ...filters, ...paging }),
        ),
};
