import { expect, test } from "bun:test";
import { checkS1, compareWithBaseline, findCrossFeatureImports, isS1SourcePath, S1_SOURCE_GLOB } from "./cross-feature-imports.js";

const at = (path: string, content: string) => ({ path, content });

test("S1 finds a relative import into another top-level feature", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/purchase/po/candidates/candidates.service.ts",
            `import { findApproverSnapshot } from "../../../forecast/internal/sign-off/sign-off.shared.js";`),
    ]);

    expect(hits).toEqual([{
        file: "src/modules/application/purchase/po/candidates/candidates.service.ts",
        target: "src/modules/application/forecast/internal/sign-off/sign-off.shared.js",
    }]);
});

test("S1 checks controllers, workers, and shared files, not only services", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/inventory/rm/rm.controller.ts",
            `import { getLatestRate } from "../../master/exchange-rate/exchange-rate.service.js";`),
        at("src/modules/application/item/retention/item-retention.worker.ts",
            `import type { Marker } from "../../production/recipe/import/import-marker.service.js";`),
        at("src/modules/application/forecast/rm/internal/rm-open-po.shared.ts",
            `export { coverage } from "../../../purchase/internal/purchase.coverage.shared.js";`),
    ]);

    expect(hits.map((hit) => hit.target)).toEqual([
        "src/modules/application/master/exchange-rate/exchange-rate.service.js",
        "src/modules/application/production/recipe/import/import-marker.service.js",
        "src/modules/application/purchase/internal/purchase.coverage.shared.js",
    ]);
});

test("S1 allows imports inside one feature, into lib, and from test files", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/purchase/po/receipt/receipt.service.ts",
            `import { mapPo } from "../po.service.js";\nimport { takeLock } from "../../../../lib/locks.js";`),
        at("src/modules/application/app.routes.ts", `import purchase from "./purchase/purchase.route.js";`),
        at("src/modules/application/qc/qc.service.test.ts", `import { x } from "../purchase/po/po.service.js";`),
    ]);

    expect(hits).toEqual([]);
});

test("S1 reports a baseline row that matches no import as stale", () => {
    const hit = { file: "src/modules/application/qc/incoming/incoming.service.ts", target: "src/modules/application/purchase/internal/reject-followup.shared.js" };
    const moved = { file: "src/modules/application/inventory/rm/rm.controller.ts", target: "src/modules/application/master/exchange-rate/exchange-rate.service.js" };

    const result = compareWithBaseline([hit], [hit, moved]);

    expect(result).toEqual({ unlisted: [], stale: [moved] });
});

test("S1 reports an import that no baseline row covers", () => {
    const hit = { file: "src/modules/application/outlet/outlet.service.ts", target: "src/modules/application/warehouse/warehouse.service.js" };

    expect(compareWithBaseline([hit], [])).toEqual({ unlisted: [hit], stale: [] });
});

// AC32: relative and alias specifiers reach the same feature, and the allow list (ADR 0030) covers declared edges only.
const FEATURE_B_TARGET = "src/modules/application/billing/invoice/invoice.service.js";

test("S1 resolves alias specifiers (`@/` and `src/`) to the same target as a relative one", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/orders/order.service.ts",
            `import { a } from "@/modules/application/billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.controller.ts",
            `import { a } from "src/modules/application/billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.worker.ts",
            `const m = await import("@/modules/application/billing/invoice/invoice.service.js");`),
    ]);

    expect(hits.map((hit) => hit.target)).toEqual([FEATURE_B_TARGET, FEATURE_B_TARGET, FEATURE_B_TARGET]);
});

test("S1 ignores alias imports of lib, config, and the own feature", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/orders/order.service.ts",
            `import { x } from "@/lib/errors.js";\nimport { y } from "@/config/prisma.js";\nimport { z } from "@/modules/application/orders/order.shared.js";\nimport { p } from "@prisma/client";`),
    ]);

    expect(hits).toEqual([]);
});

const EDGE = {
    from: "src/modules/application/orders/",
    to: "src/modules/application/billing/invoice/",
    reason: "Orders create the invoice inside the order transaction.",
    doc: "docs/modules/orders/README.md",
};

test("S1 allow list: a relative and an alias import outside the list fail and name the file and the target", () => {
    const result = checkS1([
        at("src/modules/application/orders/order.service.ts", `import { a } from "../billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.controller.ts", `import { a } from "@/modules/application/billing/invoice/invoice.service.js";`),
    ], [], []);

    expect(result.violations).toEqual([
        `[S1] new cross-feature import: src/modules/application/orders/order.service.ts -> ${FEATURE_B_TARGET}`,
        `[S1] new cross-feature import: src/modules/application/orders/order.controller.ts -> ${FEATURE_B_TARGET}`,
    ]);
});

test("S1 allow list: an edge passes the imports under its `from` and `to` prefixes only", () => {
    const result = checkS1([
        at("src/modules/application/orders/order.service.ts", `import { a } from "../billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.controller.ts", `import { a } from "@/modules/application/billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.shared.ts", `import { b } from "../billing/credit/credit.service.js";`),
        at("src/modules/application/returns/return.service.ts", `import { a } from "../billing/invoice/invoice.service.js";`),
    ], [], [EDGE]);

    expect(result.violations).toEqual([
        "[S1] new cross-feature import: src/modules/application/orders/order.shared.ts -> src/modules/application/billing/credit/credit.service.js",
        `[S1] new cross-feature import: src/modules/application/returns/return.service.ts -> ${FEATURE_B_TARGET}`,
    ]);
});

test("S1 allow list: an edge that matches no import is stale and fails", () => {
    const result = checkS1([
        at("src/modules/application/orders/order.service.ts", `import { a } from "../orders/order.shared.js";`),
    ], [], [EDGE]);

    expect(result.violations).toEqual([
        `[S1] stale s1-allowed-edges.ts edge (no import matches; delete the edge): ${EDGE.from} -> ${EDGE.to}`,
    ]);
});

test("S1 baseline rows still work next to the allow list, and a stale row fails", () => {
    const row = { file: "src/modules/application/orders/order.shared.ts", target: "src/modules/application/billing/credit/credit.service.js", reason: "Known debt until the lift." };
    const gone = { file: "src/modules/application/orders/gone.service.ts", target: FEATURE_B_TARGET, reason: "Known debt until the lift." };
    const files = [
        at("src/modules/application/orders/order.service.ts", `import { a } from "../billing/invoice/invoice.service.js";`),
        at("src/modules/application/orders/order.shared.ts", `import { b } from "../billing/credit/credit.service.js";`),
    ];

    expect(checkS1(files, [row], [EDGE]).violations).toEqual([]);
    expect(checkS1(files, [row, gone], [EDGE]).violations).toEqual([
        `[S1] stale s1-baseline.ts row (import moved; delete the row): ${gone.file} -> ${gone.target}`,
    ]);
});

test("S1 scans ts, tsx, mts, cts, and js sources and skips test files (CA-F2)", () => {
    const base = "src/modules/application/purchase/po/x";
    for (const ext of ["ts", "tsx", "mts", "cts", "js"]) expect(isS1SourcePath(`${base}.${ext}`)).toBe(true);
    for (const ext of ["ts", "tsx", "js"]) expect(isS1SourcePath(`${base}.test.${ext}`)).toBe(false);
    expect(isS1SourcePath(`${base}.json`)).toBe(false);
    expect(S1_SOURCE_GLOB).toBe("src/modules/application/**/*.{ts,tsx,mts,cts,js}");
});

test("S1 finds an import in a .tsx file", () => {
    const hits = findCrossFeatureImports([
        at("src/modules/application/purchase/po/view.tsx", `import { x } from "../../forecast/internal/y.js";`),
    ]);

    expect(hits).toHaveLength(1);
});
