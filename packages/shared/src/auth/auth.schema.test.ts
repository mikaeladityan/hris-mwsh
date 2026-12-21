import { describe, test, expect } from "bun:test";
import { ResponseAuthMeSchema } from "./auth.schema.ts";

describe("ResponseAuthMeSchema (issuance-mode BR5, H06)", () => {
  const account = {
    id: "0b9d1a52-6c1e-4d7e-9a43-0e6f6f1d2a11",
    email: "staff@example.com",
    status: "ACTIVE",
    role: "warehouse-staff",
    position: { name: "Staff", slug: "staff" },
    division: { name: "Warehouse", slug: "warehouse" },
    permissions: ["item:rm-issuance:read"],
    is_system: false,
    profile: { first_name: "Sari", last_name: null, photo: null },
    created_at: "2026-11-30T07:00:00.000Z",
  };

  test("a response without features still parses, so an older API response is valid", () => {
    const parsed = ResponseAuthMeSchema.parse({ account });
    expect(parsed.account.features).toBeUndefined();
    expect(parsed.account.email).toBe("staff@example.com");
  });

  test("account.features.rm_issuance_enabled parses as a boolean", () => {
    for (const enabled of [true, false]) {
      const parsed = ResponseAuthMeSchema.parse({ account: { ...account, features: { rm_issuance_enabled: enabled } } });
      expect(parsed.account.features?.rm_issuance_enabled).toBe(enabled);
    }
  });

  test("features accepts a missing rm_issuance_enabled, and refuses a non-boolean", () => {
    expect(ResponseAuthMeSchema.safeParse({ account: { ...account, features: {} } }).success).toBe(true);
    for (const bad of ["true", 1, null]) {
      expect(ResponseAuthMeSchema.safeParse({ account: { ...account, features: { rm_issuance_enabled: bad } } }).success).toBe(false);
    }
  });

  test("position, division, and is_system stay optional for sessions cached before they shipped", () => {
    const { position: _p, division: _d, is_system: _s, ...old } = account;
    expect(ResponseAuthMeSchema.safeParse({ account: old }).success).toBe(true);
  });

  test("the session fields stay required and the status is a known value", () => {
    const { permissions: _perm, ...noPermissions } = account;
    expect(ResponseAuthMeSchema.safeParse({ account: noPermissions }).success).toBe(false);
    expect(ResponseAuthMeSchema.safeParse({ account: { ...account, status: "DELETED" } }).success).toBe(false);
    expect(ResponseAuthMeSchema.safeParse({}).success).toBe(false);
  });
});
