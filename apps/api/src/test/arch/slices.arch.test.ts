import { existsSync } from "node:fs";
import { test, expect } from "bun:test";
import { checkS1, findCrossFeatureImports, applyAllowedEdges, S1_SOURCE_GLOB, type SourceFile } from "./cross-feature-imports.js";
import { S1_ALLOWED_EDGES } from "./s1-allowed-edges.js";
import { S1_BASELINE } from "./s1-baseline.js";

// S1 (A02): a file of one top-level feature must not import a file of another top-level feature.
// A top-level feature = first path segment under modules/application/. Cross-feature sharing belongs
// in src/lib/**, src/queues/**, or @hris/shared. The pairs on s1-allowed-edges.ts are the declared provider edges
// (ADR 0030); a stale edge fails. Known lane L hits live in s1-baseline.ts; a stale row fails, so it only shrinks.
const scanFiles = async (): Promise<SourceFile[]> => {
    const files: SourceFile[] = [];
    for await (const path of new Bun.Glob(S1_SOURCE_GLOB).scan(".")) {
        files.push({ path, content: await Bun.file(path).text() });
    }
    return files;
};

test("S1: modules do not import across top-level features", async () => {
    expect(checkS1(await scanFiles(), S1_BASELINE, S1_ALLOWED_EDGES).violations).toEqual([]);
});

test("S1 allow list and baseline cover every cross-feature import", async () => {
    const hits = findCrossFeatureImports(await scanFiles());
    const { remaining } = applyAllowedEdges(hits, S1_ALLOWED_EDGES);

    expect(remaining).toHaveLength(S1_BASELINE.length);
});

test("S1 allow list edges give a reason and a doc that exists", () => {
    for (const edge of S1_ALLOWED_EDGES) {
        expect(edge.reason.length).toBeGreaterThan(20);
        expect(existsSync(`../../${edge.doc}`)).toBe(true);
    }
});

test("S1 baseline rows give a reason", () => {
    for (const row of S1_BASELINE) expect(row.reason.length).toBeGreaterThan(20);
});
