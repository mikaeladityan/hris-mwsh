import { afterEach, describe, expect, it, vi } from "vitest";

vi.mock("@/features/organization/organization.service", () => ({
    assignments: vi.fn(),
    contracts: vi.fn(),
    expiring: vi.fn(),
    divisions: vi.fn(),
    positions: vi.fn(),
    contractTypes: vi.fn(),
    createAssignment: vi.fn(),
    cancelAssignment: vi.fn(),
    createContract: vi.fn(),
    cancelContract: vi.fn(),
    createContractType: vi.fn(),
    updateContractType: vi.fn(),
    deleteContractType: vi.fn(),
}));

import * as organizationService from "@/features/organization/organization.service";
import { ORGANIZATION_KEY, ORGANIZATION_STALE_TIME, organizationQueries } from "@/features/organization/organization.queries";

afterEach(() => vi.clearAllMocks());

const ID = "11111111-1111-4111-8111-111111111111";

describe("organizationQueries keys (FD05, FA06)", () => {
    it("keeps the root constant", () => {
        expect(ORGANIZATION_KEY).toEqual(["organization"]);
    });

    it("employee reads carry the account scope under the root (FS02)", () => {
        for (const options of [
            organizationQueries.assignments("a1", ID),
            organizationQueries.contracts("a1", ID),
            organizationQueries.expiring("a1", {}),
        ]) {
            expect(options.queryKey.slice(0, 2)).toEqual([...ORGANIZATION_KEY, "a1"]);
        }
    });

    it("as_of splits the assignment key: full history and a dated view never share a cache entry (O-AC44)", () => {
        const full = organizationQueries.assignments("a1", ID).queryKey;
        expect(organizationQueries.assignments("a1", ID, "2026-12-01").queryKey).not.toEqual(full);
        expect(organizationQueries.assignments("a1", ID, "2026-12-02").queryKey).not.toEqual(
            organizationQueries.assignments("a1", ID, "2026-12-01").queryKey,
        );
    });

    it("worklist filters and page split the key (O-AC32)", () => {
        const base = organizationQueries.expiring("a1", { page: 1 }).queryKey;
        expect(organizationQueries.expiring("a1", { page: 2 }).queryKey).not.toEqual(base);
        expect(organizationQueries.expiring("a1", { page: 1, within_days: 60 }).queryKey).not.toEqual(base);
    });

    it("the three lookups do not share a key and all nest under the root", () => {
        const keys = [
            organizationQueries.divisions({}).queryKey,
            organizationQueries.positions({}).queryKey,
            organizationQueries.contractTypes({}).queryKey,
        ];
        expect(new Set(keys.map((key) => JSON.stringify(key))).size).toBe(3);
        for (const key of keys) expect(key[0]).toBe(ORGANIZATION_KEY[0]);
    });
});

describe("organizationQueries staleTime and queryFn", () => {
    it("the employee reads and the worklist use 30 s", () => {
        expect(ORGANIZATION_STALE_TIME).toBe(30_000);
        expect(organizationQueries.assignments("a1", ID).staleTime).toBe(30_000);
        expect(organizationQueries.contracts("a1", ID).staleTime).toBe(30_000);
        expect(organizationQueries.expiring("a1", {}).staleTime).toBe(30_000);
    });

    it("the assignments queryFn calls the service with the id and as_of", async () => {
        vi.mocked(organizationService.assignments).mockResolvedValueOnce({ items: [] } as never);
        await (organizationQueries.assignments("a1", ID, "2026-12-01").queryFn as () => Promise<unknown>)();
        expect(vi.mocked(organizationService.assignments).mock.calls).toEqual([[ID, "2026-12-01"]]);
    });
});
