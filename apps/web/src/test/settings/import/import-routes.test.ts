// T24: each import route file calls its guard and keeps the run id in the search (`import`). A route file holds no logic,
// so the test reads its source; the guards themselves are tested in `import-access.test.ts` (FS01, FQ04).
import { describe, expect, it } from "vitest";

const sources = import.meta.glob<string>(
  ["/src/app/\\(application\\)/master-data/import/*.tsx", "/src/app/\\(application\\)/settings/import/*.tsx"],
  { query: "?raw", import: "default", eager: true },
);

const ROUTES: Array<[file: string, id: string, guard: string]> = [
  ["/src/app/(application)/master-data/import/$list.tsx", "/(application)/master-data/import/$list", "requireSettingsImportAccess(context.store, params.list)"],
  ["/src/app/(application)/master-data/import/contract-types.tsx", "/(application)/master-data/import/contract-types", "requireContractTypeImportAccess(context.store)"],
  ["/src/app/(application)/settings/import/$target.tsx", "/(application)/settings/import/$target", "requireRbacImportAccess(context.store, params.target)"],
];

describe("import route files (ui.md → Import)", () => {
  it.each(ROUTES)("%s has the route id, its guard, and the import search", (file, id, guard) => {
    expect(sources[file], `${file} exists`).toBeDefined();
    expect(sources[file]).toContain(`createFileRoute("${id}")`);
    expect(sources[file]).toContain(guard);
    expect(sources[file]).toContain("validateSearch: parseImportSearch");
  });

  it("has no import route outside the list", () => {
    expect(Object.keys(sources).sort()).toEqual(ROUTES.map(([file]) => file).sort());
  });
});

describe("the generated route tree knows the import routes", () => {
  it("registers the three pages and the three BFF file routes", async () => {
    const tree = (await import("@/routeTree.gen?raw")).default as string;
    for (const path of [
      "/master-data/import/$list",
      "/master-data/import/contract-types",
      "/settings/import/$target",
      "/api/files/settings-master-data-import",
      "/api/files/organization-contract-type-import",
      "/api/files/rbac-import",
    ]) {
      expect(tree, path).toContain(`'${path}'`);
    }
  });
});
