import type {
    QuerySettingsLookupCompanyDTO,
    QuerySettingsLookupLocationDTO,
    QuerySettingsLookupReferenceItemDTO,
} from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_PICKER_TAKE } from "../settings-keys";
import * as lookupService from "./lookup.service";

// Combobox sources: 20 rows per page with a server search (`ui.md` → List loading mode).
// Every key carries the signed-in account id (`scope`) as its second part.
export const lookupQueries = {
    companies: (scope: string, filters: SettingsFeedFilters<QuerySettingsLookupCompanyDTO>) =>
        settingsFeed([...SETTINGS_KEYS.lookup, scope, "companies", filters], SETTINGS_PICKER_TAKE, (paging) =>
            lookupService.companies({ ...filters, ...paging }),
        ),
    locations: (scope: string, filters: SettingsFeedFilters<QuerySettingsLookupLocationDTO>) =>
        settingsFeed([...SETTINGS_KEYS.lookup, scope, "locations", filters], SETTINGS_PICKER_TAKE, (paging) =>
            lookupService.locations({ ...filters, ...paging }),
        ),
    referenceItems: (scope: string, kind: string, filters: SettingsFeedFilters<QuerySettingsLookupReferenceItemDTO>) =>
        settingsFeed([...SETTINGS_KEYS.lookup, scope, "reference-items", kind, filters], SETTINGS_PICKER_TAKE, (paging) =>
            lookupService.referenceItems(kind, { ...filters, ...paging }),
        ),
};
