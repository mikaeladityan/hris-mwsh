import type { ResponseSettingsLookupListDTO } from "@/lib/contract-types";
import { lookupQueries } from "@/features/settings/lookup/lookup.queries";

/** A select option of one company: `value` is the company id. */
export type CompanyOption = { value: string; label: string };

/**
 * The companies in the scope of the signed-in account: `GET /api/app/settings/lookups/companies`. It needs no
 * permission key, and the API leaves out every company outside the scope (BR32). The create panel of `/user` reads it.
 * `scope` is the account id: it keeps the cache of one account away from the next sign-in (FS02).
 */
export const companyScopeQueries = {
    inScope: (scope: string) => lookupQueries.companies(scope, {}),
};

/** `CODE · Name` is the same label as the company access dialog of the Jabatan section. */
export const toCompanyOptions = (items: ResponseSettingsLookupListDTO["items"]): CompanyOption[] =>
    items.map((company) => ({ value: company.id, label: `${company.code} · ${company.name}` }));
