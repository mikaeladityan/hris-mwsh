import { queryOptions } from "@tanstack/react-query";
import type { QueryExpiringContractDTO } from "@hris/shared/organization/expiring-query.schema";
import * as organizationService from "./organization.service";

// The lookups take `search`, `page`, `take`; the type stays inline (F005).
type LookupParams = Parameters<typeof organizationService.divisions>[0];

export const ORGANIZATION_KEY = ["organization"] as const;

/** `staleTime` of the employee tabs and the worklist (`organization/ui.md`). */
export const ORGANIZATION_STALE_TIME = 30_000;
/** The lookups change rarely; a write of a contract type invalidates the root. */
export const ORGANIZATION_LOOKUP_STALE_TIME = 5 * 60_000;

// Assignment and contract rows are company-scoped personal data: the key carries the signed-in account id (FS02).
// Lookups hold only names and ids that every active account may read, so their keys have no scope.
export const organizationQueries = {
    assignments: (accountScope: string, employeeId: string, asOf?: string) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, accountScope, "assignments", employeeId, asOf ?? null] as const,
            queryFn: () => organizationService.assignments(employeeId, asOf),
            staleTime: ORGANIZATION_STALE_TIME,
        }),
    contracts: (accountScope: string, employeeId: string) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, accountScope, "contracts", employeeId] as const,
            queryFn: () => organizationService.contracts(employeeId),
            staleTime: ORGANIZATION_STALE_TIME,
        }),
    expiring: (accountScope: string, params: QueryExpiringContractDTO) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, accountScope, "expiring", params] as const,
            queryFn: () => organizationService.expiring(params),
            staleTime: ORGANIZATION_STALE_TIME,
        }),
    divisions: (params: LookupParams = {}) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, "lookup", "divisions", params] as const,
            queryFn: () => organizationService.divisions(params),
            staleTime: ORGANIZATION_LOOKUP_STALE_TIME,
        }),
    positions: (params: LookupParams = {}) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, "lookup", "positions", params] as const,
            queryFn: () => organizationService.positions(params),
            staleTime: ORGANIZATION_LOOKUP_STALE_TIME,
        }),
    contractTypes: (params: LookupParams = {}) =>
        queryOptions({
            queryKey: [...ORGANIZATION_KEY, "lookup", "contract-types", params] as const,
            queryFn: () => organizationService.contractTypes(params),
            staleTime: ORGANIZATION_LOOKUP_STALE_TIME,
        }),
};
