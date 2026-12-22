import type { QuerySettingsScopeTargetDTO } from "@/lib/contract-types";
import { type SettingsFeedFilters, settingsFeed } from "../settings-feed";
import { SETTINGS_KEYS, SETTINGS_PICKER_TAKE } from "../settings-keys";
import * as scopeTargetService from "./scope-target.service";

// `level` is required by the endpoint, so it stays in the filters.
export const scopeTargetQueries = {
    list: (filters: SettingsFeedFilters<QuerySettingsScopeTargetDTO>) =>
        settingsFeed([...SETTINGS_KEYS.scopeTarget, "list", filters], SETTINGS_PICKER_TAKE, (paging) =>
            scopeTargetService.list({ ...filters, ...paging }),
        ),
};
