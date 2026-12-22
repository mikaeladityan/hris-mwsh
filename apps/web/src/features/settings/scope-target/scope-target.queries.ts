import type { QuerySettingsScopeTargetDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_PICKER_TAKE } from "../settings-keys";
import * as scopeTargetService from "./scope-target.service";

// `level` is required by the endpoint, so it stays in the filters.
// Every key carries the signed-in account id (`scope`) as its second part.
export const scopeTargetQueries = {
    list: (scope: string, filters: SettingsFeedFilters<QuerySettingsScopeTargetDTO>) =>
        settingsFeed([...SETTINGS_KEYS.scopeTarget, scope, "list", filters], SETTINGS_PICKER_TAKE, (paging) =>
            scopeTargetService.list({ ...filters, ...paging }),
        ),
};
