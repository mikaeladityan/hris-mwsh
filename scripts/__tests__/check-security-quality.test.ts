import { afterEach, expect, test } from "bun:test";
import { mkdir, rm, writeFile } from "node:fs/promises";
import { join } from "node:path";
import {
    classifyChangedFiles,
    runSecurityQuality,
    scanChangedFiles,
    validateEvidence,
} from "../check-security-quality.ts";

const roots: string[] = [];

afterEach(async () => {
    await Promise.all(roots.splice(0).map((root) => rm(root, { recursive: true, force: true })));
});

async function fixture(files: Record<string, string>): Promise<string> {
    const root = join("/tmp", `security-quality-${crypto.randomUUID()}`);
    roots.push(root);
    for (const [path, content] of Object.entries(files)) {
        const target = join(root, path);
        await mkdir(target.slice(0, target.lastIndexOf("/")), { recursive: true });
        await writeFile(target, content);
    }
    return root;
}

test("classifies BE and FE production changes independently", () => {
    expect(classifyChangedFiles([
        "apps/api/src/modules/application/user/user.route.ts",
        "apps/web/src/features/user/user.service.ts",
        "docs/README.md",
    ])).toEqual(new Set(["backend", "frontend"]));
});

test("ignores tests, docs, and unrelated packages for security scope", () => {
    expect(classifyChangedFiles([
        "apps/api/src/test/user.test.ts",
        "apps/web/src/test/user.test.tsx",
        "packages/shared/src/user/user.schema.ts",
        "docs/superpowers/specs/example.md",
    ])).toEqual(new Set());
});

test("does not require security evidence when no BE or FE production file changed", async () => {
    const root = await fixture({ "docs/README.md": "documentation only\n" });
    expect(await validateEvidence(root, ["docs/README.md"], new Set())).toEqual({
        errors: [],
        scopes: new Set(),
    });
});

test("returns a failing status when Git base/head cannot be resolved", async () => {
    const root = await fixture({ "docs/README.md": "documentation only\n" });
    expect(await runSecurityQuality(root, ["--base", "missing-base", "--head", "missing-head"])).toBe(1);
});

test("requires explicit permission on a changed protected application route", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/user/user.route.ts":
            'userRoute.get("/", validate("query", QuerySchema), listHandler);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/user/user.route.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC001" }),
    ]);
});

test("allows an explicitly permitted application route", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/user/user.route.ts":
            'userRoute.get("/", requirePerm(P.USER.VIEW.key), listHandler);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/user/user.route.ts"])).toEqual([]);
});

test("reports a missing changed production source instead of throwing", async () => {
    const root = await fixture({ "docs/README.md": "documentation only\n" });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/missing/missing.service.ts"])).toEqual([
        expect.objectContaining({
            rule: "SECURITY_SOURCE",
            file: "apps/api/src/modules/application/missing/missing.service.ts",
            line: 1,
        }),
    ]);
});

test("allows an explicitly any-permitted application route", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/purchase/po/po.route.ts":
            'poRoute.post("/", requireAnyPerm(P.PURCHASE.FRAGRANCE_WRITE, P.PURCHASE.IMPORT_WRITE), createHandler);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/purchase/po/po.route.ts"])).toEqual([]);
});

test("allows an application router that only mounts explicitly protected child routes", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/purchase/purchase.route.ts":
            'purchaseRoute.route("/po", poRoute);\npurchaseRoute.route("/discrepancy", discrepancyRoute);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/purchase/purchase.route.ts"])).toEqual([]);
});

test("allows self-service /me routes without a permission middleware", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/me/me.route.ts":
            'meRoute.get("/", getProfileHandler);\nmeRoute.route("/signature", signatureRoute);\n',
        "apps/api/src/modules/application/me/signature/signature.route.ts":
            'signatureRoute.post("/", bodyLimit({ maxSize: 1 }), uploadHandler);\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/src/modules/application/me/me.route.ts",
        "apps/api/src/modules/application/me/signature/signature.route.ts",
    ])).toEqual([]);
});

test("does not extend the /me exemption to modules sharing the prefix", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/member/member.route.ts":
            'memberRoute.get("/", listHandler);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/member/member.route.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC001" }),
    ]);
});

test("allows the list route of a global lookup read without a permission middleware", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/master/unit/unit.route.ts":
            'unitRoute.get(\n    "/",\n    validate("query", QueryUnitSchema),\n    listUnitsHandler,\n);\n' +
            'unitRoute.get("/:id", requirePerm(P.master.unitRead), validate("param", Param), detailHandler);\n' +
            'unitRoute.post("/", requirePerm(P.master.unitCreate), validate("json", Body), createHandler);\n',
        "apps/api/src/modules/application/master/size/size.route.ts":
            'sizeRoute.get("/", validate("query", QuerySizeSchema), listSizesHandler);\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/src/modules/application/master/unit/unit.route.ts",
        "apps/api/src/modules/application/master/size/size.route.ts",
    ])).toEqual([]);
});

test("keeps BSEC001 on every other route of a global lookup read file", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/master/unit/unit.route.ts":
            'unitRoute.get("/", validate("query", QueryUnitSchema), listUnitsHandler);\n' +
            'unitRoute.get("/:id", validate("param", Param), detailHandler);\n' +
            'unitRoute.post("/", validate("json", Body), createHandler);\n',
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/master/unit/unit.route.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 3 }),
    ]);
});

test("allows the unit conversion list but keeps BSEC001 on its detail, convert, and write routes", async () => {
    const file = "apps/api/src/modules/application/master/unit-conversion/unit-conversion.route.ts";
    const root = await fixture({
        [file]:
            'unitConversionRoute.get(\n    "/",\n    validate("query", QueryUnitConversionSchema),\n    listHandler,\n);\n' +
            'unitConversionRoute.get("/:id", requireAnyPerm(P.master.unitRead, P.item.rmWrite), validate("param", Param), detailHandler);\n' +
            'unitConversionRoute.get("/:id/convert", validate("param", Param), convertHandler);\n' +
            'unitConversionRoute.post("/", validate("json", Body), createHandler);\n',
    });
    expect(scanChangedFiles(root, [file])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 7 }),
        expect.objectContaining({ rule: "BSEC001", line: 8 }),
    ]);
});

test("allows the exchange rate list but keeps BSEC001 on its refresh route", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/master/exchange-rate/exchange-rate.route.ts":
            'exchangeRateRoute.get("/", getLatestHandler);\n' +
            'exchangeRateRoute.post("/refresh", refreshHandler);\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/src/modules/application/master/exchange-rate/exchange-rate.route.ts",
    ])).toEqual([expect.objectContaining({ rule: "BSEC001", line: 2 })]);
});

test("does not extend the global lookup read exemption to a route file off the list", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/master/charge-category/charge-category.route.ts":
            'chargeCategoryRoute.get("/", validate("query", Query), listHandler);\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/src/modules/application/master/charge-category/charge-category.route.ts",
    ])).toEqual([expect.objectContaining({ rule: "BSEC001" })]);
});

test("keeps other backend rules active for /me controllers", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/me/me.controller.ts":
            "export const handler = async (c) => c.json(await c.req.json());\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/me/me.controller.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC002" }),
    ]);
});

test("flags direct request parsing in a changed controller", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/user/user.controller.ts":
            "export async function createHandler(c: Context) { return c.req.json(); }\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/user/user.controller.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC002", line: 1 }),
    ]);
});

test("flags raw unsafe SQL and sensitive response fields", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/user/user.service.ts":
            'return prisma.$queryRawUnsafe(`SELECT * FROM users WHERE id = ${id}`);\n',
        "apps/api/src/modules/application/user/user.schema.ts":
            "export const ResponseUserSchema = z.object({ password_hash: z.string() });\n",
    });
    const findings = scanChangedFiles(root, [
        "apps/api/src/modules/application/user/user.service.ts",
        "apps/api/src/modules/application/user/user.schema.ts",
    ]);
    expect(findings.map((finding) => finding.rule).sort()).toEqual(["BSEC003", "BSEC004"]);
});

test("flags a worker that consumes job.data without schema validation", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/inventory/import/queue/import.worker.ts":
            "export async function process(job: Job) { return job.data.import_id; }\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/inventory/import/queue/import.worker.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC005", line: 1 }),
    ]);
});

test("flags a worker that ignores a safeParse result", async () => {
    const root = await fixture({
        "apps/api/src/modules/application/inventory/import/queue/import.worker.ts":
            "const parsed = ImportJobSchema.safeParse(job.data);\nexport async function process(job: Job) { return job.data.import_id; }\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/modules/application/inventory/import/queue/import.worker.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC005", line: 1 }),
    ]);
});

test("flags a queue processor that reads job.data without a schema parse", async () => {
    const root = await fixture({
        "apps/api/src/queues/example.processor.ts":
            "export const exampleProcessor = async (job: Job) => { logger.info(\"x\", { data: job.data }); };\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/queues/example.processor.ts"])).toEqual([
        expect.objectContaining({ rule: "BSEC005", line: 1 }),
    ]);
});

test("passes a queue processor that parses job.data", async () => {
    const root = await fixture({
        "apps/api/src/queues/activity-log.processor.ts":
            "export const p = async (job: Job) => { const data = CleanJobPayloadSchema.parse(job.data); return data.days; };\n",
    });
    expect(scanChangedFiles(root, ["apps/api/src/queues/activity-log.processor.ts"])).toEqual([]);
});

test("flags frontend token storage, raw HTML, and secret-like VITE variables", async () => {
    const root = await fixture({
        "apps/web/src/features/user/user.tsx": [
            'localStorage.setItem("erp_access_token", token);',
            "return <div dangerouslySetInnerHTML={{ __html: note }} />;",
            "const VITE_PRIVATE_KEY = import.meta.env.VITE_PRIVATE_KEY;",
        ].join("\n"),
    });
    const findings = scanChangedFiles(root, ["apps/web/src/features/user/user.tsx"]);
    expect(findings.map((finding) => finding.rule)).toEqual(["FSEC001", "FSEC002", "FSEC003"]);
});

test("flags a query-string redirect without a same-origin allowlist", async () => {
    const root = await fixture({
        "apps/web/src/features/auth/redirect.ts":
            'const next = searchParams.get("next");\nnavigate(next);\n',
    });
    expect(scanChangedFiles(root, ["apps/web/src/features/auth/redirect.ts"])).toEqual([
        expect.objectContaining({ rule: "FSEC004", line: 2 }),
    ]);
});

test("allows a query-string redirect with the documented same-origin allowlist", async () => {
    const root = await fixture({
        "apps/web/src/features/auth/redirect.ts": [
            'const next = searchParams.get("next");',
            'const safe = !!next && next.startsWith("/") && !next.startsWith("//") && !next.startsWith("/login");',
            'navigate(safe ? next : "/");',
        ].join("\n"),
    });
    expect(scanChangedFiles(root, ["apps/web/src/features/auth/redirect.ts"])).toEqual([]);
});

test("does not accept a bare leading-slash redirect allowlist", async () => {
    const root = await fixture({
        "apps/web/src/features/auth/redirect.ts": [
            'const next = searchParams.get("next");',
            'const safe = !!next && next.startsWith("/");',
            'navigate(safe ? next : "/");',
        ].join("\n"),
    });
    expect(scanChangedFiles(root, ["apps/web/src/features/auth/redirect.ts"])).toEqual([
        expect.objectContaining({ rule: "FSEC004" }),
    ]);
});

test("requires matching security evidence for each changed scope", async () => {
    const root = await fixture({
        "docs/reviews/2026-09-21-topic-be-security.md": [
            "# Security evidence",
            "backend-security-review",
            "frontend-security-review",
            "Scope: apps/api and apps/web",
            "Findings: none",
            "Remediation: none",
            "Re-review: completed",
            "Status: PASS",
        ].join("\n"),
    });
    const result = await validateEvidence(
        root,
        ["docs/reviews/2026-09-21-topic-be-security.md"],
        new Set(["backend", "frontend"]),
    );
    expect(result.errors).toEqual([]);
    expect(result.scopes).toEqual(new Set(["backend", "frontend"]));
});

test("rejects missing evidence, missing re-review, and failed status", async () => {
    const root = await fixture({
        "docs/reviews/2026-09-21-topic-be-security.md": [
            "backend-security-review",
            "Scope: apps/api",
            "Findings: none",
            "Status: FAIL",
        ].join("\n"),
    });
    const result = await validateEvidence(
        root,
        ["docs/reviews/2026-09-21-topic-be-security.md"],
        new Set(["backend", "frontend"]),
    );
    expect(result.errors).toEqual([
        "Evidence is missing frontend-security-review",
        "Evidence is missing Remediation:",
        "Evidence is missing Re-review:",
        "Evidence must contain exact Status: PASS",
    ]);
});

test("does not accept evidence skill names without a matching production scope", async () => {
    const root = await fixture({
        "docs/reviews/2026-09-21-topic-be-security.md": [
            "backend-security-review",
            "frontend-security-review",
            "Scope: docs only",
            "Findings: none",
            "Remediation: none",
            "Re-review: completed",
            "Status: PASS",
        ].join("\n"),
    });
    const result = await validateEvidence(
        root,
        ["docs/reviews/2026-09-21-topic-be-security.md"],
        new Set(["backend", "frontend"]),
    );
    expect(result.errors).toEqual([
        "Evidence is missing backend-security-review",
        "Evidence is missing frontend-security-review",
        "Evidence Scope must name apps/api or apps/web",
    ]);
});

async function statusErrors(statusLines: string[]): Promise<string[]> {
    const root = await fixture({
        "docs/reviews/2026-09-21-topic-be-security.md": [
            "backend-security-review",
            "Scope: apps/api",
            "Findings: none",
            "Remediation: none",
            "Re-review: completed",
            ...statusLines,
        ].join("\n"),
    });
    const result = await validateEvidence(root, ["docs/reviews/2026-09-21-topic-be-security.md"], new Set(["backend"]));
    return result.errors;
}

test("rejects evidence whose last Status line is FAIL after an earlier PASS (L323)", async () => {
    expect(await statusErrors(["Status: PASS", "Re-review 2", "Status: FAIL"])).toEqual([
        "Evidence must contain exact Status: PASS",
    ]);
});

test("accepts evidence whose last Status line is PASS after an earlier FAIL (L323)", async () => {
    expect(await statusErrors(["Status: FAIL", "Re-review 2", "Status: PASS"])).toEqual([]);
});

test("accepts evidence with one Status: PASS line (L323)", async () => {
    expect(await statusErrors(["Status: PASS"])).toEqual([]);
});
