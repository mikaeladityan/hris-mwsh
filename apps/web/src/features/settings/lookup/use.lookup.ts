import { useInfiniteQuery } from "@tanstack/react-query";
import type {
    QuerySettingsLookupCompanyDTO,
    QuerySettingsLookupLocationDTO,
    QuerySettingsLookupReferenceItemDTO,
} from "@/lib/contract-types";
import type { SettingsFeedFilters } from "../settings-feed";
import { useSettingsScope } from "../settings-keys";
import { lookupQueries } from "./lookup.queries";

// Lookups have no permission key, so the hooks have no `enabled` gate.
export function useLookupCompanies(filters: SettingsFeedFilters<QuerySettingsLookupCompanyDTO>) {
    return useInfiniteQuery(lookupQueries.companies(useSettingsScope(), filters));
}

export function useLookupLocations(filters: SettingsFeedFilters<QuerySettingsLookupLocationDTO>) {
    return useInfiniteQuery(lookupQueries.locations(useSettingsScope(), filters));
}

export function useLookupReferenceItems(kind: string, filters: SettingsFeedFilters<QuerySettingsLookupReferenceItemDTO>) {
    return useInfiniteQuery(lookupQueries.referenceItems(useSettingsScope(), kind, filters));
}
