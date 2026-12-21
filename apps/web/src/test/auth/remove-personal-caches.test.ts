// F4: removePersonalCaches clears every cache that belongs to one person.
import { QueryClient } from "@tanstack/react-query";
import { describe, expect, it } from "vitest";
import { removePersonalCaches } from "@/features/auth/auth.cross-tab";

const PERSONAL_KEYS: readonly (readonly unknown[])[] = [
  ["me"],
  ["me.address"],
  ["me.notification", "count"],
  ["me.notification", "list"],
  ["me.act-as"],
  ["user.act-as-grant"],
];

const SHARED_KEYS: readonly (readonly unknown[])[] = [["user", "list", { take: 25 }], ["auth.me"]];

function seed(): QueryClient {
  const qc = new QueryClient();
  for (const key of [...PERSONAL_KEYS, ...SHARED_KEYS]) qc.setQueryData(key, { cached: true });
  return qc;
}

describe("removePersonalCaches (FS02, F4)", () => {
  it("removes the account caches", () => {
    const qc = seed();

    removePersonalCaches(qc);

    for (const key of PERSONAL_KEYS) expect(qc.getQueryData(key), JSON.stringify(key)).toBeUndefined();
  });

  it("keeps the shared lookup caches and the auth session query", () => {
    const qc = seed();

    removePersonalCaches(qc);

    for (const key of SHARED_KEYS) expect(qc.getQueryData(key), JSON.stringify(key)).toEqual({ cached: true });
  });
});
