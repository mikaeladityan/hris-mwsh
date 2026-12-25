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

const USER_ROUTE = "apps/api/internal/modules/user/routes.go";

test("classifies Go BE and FE production changes independently", () => {
    expect(classifyChangedFiles([
        "apps/api/internal/modules/user/routes.go",
        "apps/web/src/features/user/user.service.ts",
        "docs/README.md",
    ])).toEqual(new Set(["backend", "frontend"]));
});

test("a migration or a queries.sql file is backend production scope", () => {
    expect(classifyChangedFiles(["apps/api/migrations/00002_x.sql"])).toEqual(new Set(["backend"]));
    expect(classifyChangedFiles(["apps/api/internal/modules/user/queries.sql"])).toEqual(new Set(["backend"]));
});

test("ignores Go tests, generated code, docs, and unrelated packages for security scope", () => {
    expect(classifyChangedFiles([
        "apps/api/internal/modules/user/list_test.go",
        "apps/api/internal/modules/user/store/queries.sql.go",
        "apps/api/internal/contract/api.gen.go",
        "apps/api/internal/archtest/testdata/bad/bad.go",
        "apps/api/docs/AUTH.md",
        "apps/api/package.json",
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

test("flags a direct mux.Handle registration without a permission", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), d.Guard.Authenticate, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.UserRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

// S1-F5: the registration scan sees a HandleFunc call and a receiver that is not named mux.
test("flags a HandleFunc registration without a permission", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.HandleFunc("GET /api/app/users", h.list)\n' +
            '\n\t_ = middleware.RequirePerm(rbac.UserRead)\n\t_ = d.Validate\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("flags a registration on a receiver that is not named mux", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(router *http.ServeMux, d deps.Deps) {\n' +
            '\trouter.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), d.Validate))\n' +
            '\tr.HandleFunc("GET /api/app/users/x", h.x)\n' +
            '\n\t_ = middleware.RequirePerm(rbac.UserRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 3 }),
    ]);
});

test("allows a registration on another receiver that names the permission", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(router *http.ServeMux, d deps.Deps) {\n' +
            '\trouter.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), middleware.RequirePerm(rbac.UserRead), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([]);
});

test("a comment that names RequirePerm does not protect a registration", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list),\n' +
            '\t\t// middleware.RequirePerm(rbac.UserRead),\n' +
            '\t\td.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.UserRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("a route file whose only RequirePerm is in a comment is flagged", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\t// every route needs middleware.RequirePerm(rbac.UserRead)\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 1 }),
        expect.objectContaining({ rule: "BSEC001", line: 3 }),
    ]);
});

test("a commented-out registration is not flagged", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\t// mux.Handle("GET /api/app/old", httpx.Chain(httpx.Handler(h.old), d.Validate))\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), middleware.RequirePerm(rbac.UserRead), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([]);
});

test("allows a direct registration with RequirePerm or RequireAnyPerm, also on a second line", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list),\n' +
            '\t\td.Guard.Authenticate, middleware.RequirePerm(rbac.UserRead), d.Validate))\n' +
            '\tmux.Handle("GET /api/app/users/x", httpx.Chain(httpx.Handler(h.x), middleware.RequireAnyPerm(a, b), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([]);
});

test("allows a helper that registers a pattern variable when the file calls RequirePerm", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\troute := func(pattern, perm string, fn handlerFunc) {\n' +
            '\t\tchain := []httpx.Middleware{d.Guard.Authenticate, middleware.RequirePerm(perm), d.Validate}\n' +
            '\t\tmux.Handle(pattern, httpx.Chain(httpx.Handler(fn), chain...))\n' +
            '\t}\n' +
            '\troute("GET /api/app/users", rbac.UserRead, h.list)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([]);
});

test("flags a route file that never calls RequirePerm", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\troute := func(pattern string, fn handlerFunc) { mux.Handle(pattern, httpx.Chain(httpx.Handler(fn), d.Validate)) }\n' +
            '\troute("GET /api/app/users", h.list)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 1 }),
    ]);
});

test("flags a route file that never runs the request validator", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/users", httpx.Chain(httpx.Handler(h.list), middleware.RequirePerm(rbac.UserRead)))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC002" }),
    ]);
});

test("allows the auth and me route files without a permission key", async () => {
    const root = await fixture({
        "apps/api/internal/modules/auth/routes.go":
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("POST /api/auth/login", httpx.Chain(httpx.Handler(h.login), d.Validate))\n' +
            '}\n',
        "apps/api/internal/modules/me/routes.go":
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\troute("GET /api/app/me", h.getProfile)\n' + "\t_ = d.Validate\n" +
            '}\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/internal/modules/auth/routes.go",
        "apps/api/internal/modules/me/routes.go",
    ])).toEqual([]);
});

test("does not extend the no-permission exemption to a module that shares the me prefix", async () => {
    const root = await fixture({
        "apps/api/internal/modules/member/routes.go":
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/members", httpx.Chain(httpx.Handler(h.list), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, ["apps/api/internal/modules/member/routes.go"])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 1 }),
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("reports a missing changed production source instead of throwing", async () => {
    const root = await fixture({ "docs/README.md": "documentation only\n" });
    expect(scanChangedFiles(root, ["apps/api/internal/modules/missing/service.go"])).toEqual([
        expect.objectContaining({
            rule: "SECURITY_SOURCE",
            file: "apps/api/internal/modules/missing/service.go",
            line: 1,
        }),
    ]);
});

test("flags SQL built with fmt.Sprintf and allows a constant query", async () => {
    const root = await fixture({
        "apps/api/internal/modules/user/service.go":
            'func f() { q := fmt.Sprintf("SELECT * FROM users WHERE id = %s", id); _ = q }\n',
        "apps/api/internal/modules/user/ok.go":
            'func g() { msg := fmt.Sprintf("loaded %d users", n); _ = msg }\n',
    });
    expect(scanChangedFiles(root, [
        "apps/api/internal/modules/user/service.go",
        "apps/api/internal/modules/user/ok.go",
    ])).toEqual([expect.objectContaining({ rule: "BSEC003", file: "apps/api/internal/modules/user/service.go", line: 1 })]);
});

test("flags a credential or token field in a module type", async () => {
    const root = await fixture({
        "apps/api/internal/modules/user/handler.go":
            'type userResponse struct {\n\tPasswordHash string `json:"password_hash"`\n}\n',
    });
    expect(scanChangedFiles(root, ["apps/api/internal/modules/user/handler.go"])).toEqual([
        expect.objectContaining({ rule: "BSEC004", line: 2 }),
    ]);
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

// ADR 0036 decision 8: one named BSEC001 exception for the Settings lookup prefix.
const SETTINGS_ROUTE = "apps/api/internal/modules/settings/routes.go";

test("a settings lookup registration without RequirePerm passes (ADR 0036 decision 8)", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("GET /api/app/settings/companies", httpx.Chain(httpx.Handler(h.listCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([]);
});

test("a settings registration outside the lookup prefix still needs RequirePerm", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("GET /api/app/settings/companies", httpx.Chain(httpx.Handler(h.listCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 4 }),
    ]);
});

test("the lookup prefix exception does not extend to a method other than GET", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("POST /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("a lookup registration must still authenticate and require an active account", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies), d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("a comment that names Authenticate and RequireActive does not satisfy the lookup exception", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),\n' +
            '\t\t// Authenticate, RequireActive\n' +
            '\t\td.Validate))\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/units", httpx.Chain(httpx.Handler(h.lookupUnits),\n' +
            '\t\td.Validate)) // Authenticate, RequireActive\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/zones", httpx.Chain(httpx.Handler(h.lookupZones),\n' +
            '\t\td.Validate /* Authenticate, RequireActive */))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 5 }),
        expect.objectContaining({ rule: "BSEC001", line: 7 }),
    ]);
});

test("a lookup chain that really authenticates still passes when a comment trails it", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate)) // no RequirePerm by design\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([]);
});

// Plan attendance T5 (D1, A13): the self-service prefix `/api/app/attendance/me/` is a named exception.
const ATTENDANCE_ROUTE = "apps/api/internal/modules/attendance/routes.go";

test("an attendance /me/ registration without RequirePerm passes (positive control)", async () => {
    const root = await fixture({
        [ATTENDANCE_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/attendance/me/today", httpx.Chain(httpx.Handler(h.today),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("POST /api/app/attendance/me/clock-in", httpx.Chain(httpx.Handler(h.clockIn),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("GET /api/app/attendance/records", httpx.Chain(httpx.Handler(h.records),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.AttendanceRead), d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ATTENDANCE_ROUTE])).toEqual([]);
});

test("an attendance route outside /me/ still needs RequirePerm (negative control)", async () => {
    const root = await fixture({
        [ATTENDANCE_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/attendance/records", httpx.Chain(httpx.Handler(h.records),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.AttendanceRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ATTENDANCE_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("a new attendance /me/ route that is not on the named list still needs RequirePerm (cq9-F1)", async () => {
  const root = await fixture({
    [ATTENDANCE_ROUTE]:
        'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
        '\tmux.Handle("GET /api/app/attendance/me/today", httpx.Chain(httpx.Handler(h.today),\n' +
        '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
        '\tmux.Handle("GET /api/app/attendance/me/employees/{employee_id}/today", httpx.Chain(httpx.Handler(h.other),\n' +
        '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
        '\tmux.Handle("GET /api/app/attendance/me/punches/{id}/evidence", httpx.Chain(httpx.Handler(h.evidence),\n' +
        '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
        '\n\t_ = middleware.RequirePerm(rbac.AttendanceRead)\n' +
        '}\n',
  });
  expect(scanChangedFiles(root, [ATTENDANCE_ROUTE])).toEqual([
    expect.objectContaining({ rule: "BSEC001", line: 4 }),
  ]);
});

test("the attendance /me/ exception does not cover PUT or DELETE, a missing guard, or another module", async () => {
    const root = await fixture({
        [ATTENDANCE_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("DELETE /api/app/attendance/me/punches", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("POST /api/app/attendance/me/clock-in", httpx.Chain(httpx.Handler(h.clockIn), d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.AttendanceRead)\n' +
            '}\n',
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/attendance/me/today", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ATTENDANCE_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 4 }),
    ]);
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("the settings route file still needs RequirePerm somewhere when it has lookups only", async () => {
    const root = await fixture({
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.lookupCompanies),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 1 }),
    ]);
});

// The route file scan covers every `*routes.go` and `route.go` of a module, and the lookup exception is a short
// list of (route file, GET prefix) pairs: settings (ADR 0036 decision 8) and organization (BR24).
const ORG_ROUTES = "apps/api/internal/modules/organization/routes.go";
const ORG_TYPE_ROUTES = "apps/api/internal/modules/organization/contract_type_routes.go";

test("a route file named foo_routes.go without RequirePerm is scanned and flagged", async () => {
    const file = "apps/api/internal/modules/organization/foo_routes.go";
    const root = await fixture({
        [file]:
            'func registerFoo(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/organization/foo", httpx.Chain(httpx.Handler(h.foo), d.Guard.Authenticate, d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [file])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 1 }),
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("an organization lookup GET with Authenticate and RequireActive passes", async () => {
    const root = await fixture({
        [ORG_TYPE_ROUTES]:
            'func registerContractTypeRoutes(mux *http.ServeMux, d deps.Deps, h handler) {\n' +
            '\tmux.Handle("POST /api/app/organization/contract-types", httpx.Chain(httpx.Handler(h.create),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.MasterDataManage), d.Validate))\n' +
            '\tmux.Handle("GET /api/app/organization/lookups/contract-types", httpx.Chain(httpx.Handler(h.lookup),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ORG_TYPE_ROUTES])).toEqual([]);
});

test("an organization lookup with POST, or without RequireActive, is flagged", async () => {
    const root = await fixture({
        [ORG_ROUTES]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("POST /api/app/organization/lookups/divisions", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\tmux.Handle("GET /api/app/organization/lookups/positions", httpx.Chain(httpx.Handler(h.y),\n' +
            '\t\td.Guard.Authenticate, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.EmployeeRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ORG_ROUTES])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 4 }),
    ]);
});

test("a non-lookup organization GET without RequirePerm is flagged", async () => {
    const root = await fixture({
        [ORG_ROUTES]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/organization/employees/{id}/assignments", httpx.Chain(httpx.Handler(h.list),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.EmployeeRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ORG_ROUTES])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("the settings prefix is not an exception for the organization module, and the reverse", async () => {
    const root = await fixture({
        [ORG_ROUTES]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.EmployeeRead)\n' +
            '}\n',
        [SETTINGS_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/organization/lookups/divisions", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.MasterDataManage)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [ORG_ROUTES, SETTINGS_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

// Plan time-off T80 (N12): the 14 exact method and path pairs of the time off self-service routes. No prefix.
const TIME_OFF_PAIRS: readonly (readonly [module: string, method: string, path: string])[] = [
    ["permohonan", "GET", "/api/app/permohonan/me/form-options"],
    ["permohonan", "POST", "/api/app/permohonan/me/requests/preview"],
    ["permohonan", "POST", "/api/app/permohonan/me/requests"],
    ["permohonan", "GET", "/api/app/permohonan/me/requests"],
    ["permohonan", "GET", "/api/app/permohonan/me/requests/{id}"],
    ["permohonan", "POST", "/api/app/permohonan/me/requests/{id}/cancel"],
    ["permohonan", "POST", "/api/app/permohonan/me/requests/{id}/cancellations"],
    ["permohonan", "GET", "/api/app/permohonan/me/requests/{id}/attachments/{aid}"],
    ["leave", "GET", "/api/app/leave/me/balances"],
    ["leave", "GET", "/api/app/leave/me/ledger"],
    ["overtime", "GET", "/api/app/overtime/me/orders"],
    ["overtime", "GET", "/api/app/overtime/me/orders/{id}"],
    ["overtime", "POST", "/api/app/overtime/me/orders/{id}/accept"],
    ["overtime", "POST", "/api/app/overtime/me/orders/{id}/decline"],
];
const timeOffRoute = (module: string): string => `apps/api/internal/modules/${module}/routes.go`;
const selfRegistration = (method: string, path: string): string =>
    `\tmux.Handle("${method} ${path}", httpx.Chain(httpx.Handler(h.x),\n` +
    "\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n";
const timeOffFile = (registrations: string): string =>
    "func Register(mux *http.ServeMux, d deps.Deps) {\n" + registrations +
    "\n\t_ = middleware.RequirePerm(rbac.EmployeeRead)\n}\n";

test("the 14 time off self-service pairs pass without RequirePerm", async () => {
    expect(TIME_OFF_PAIRS).toHaveLength(14);
    for (const [module, method, path] of TIME_OFF_PAIRS) {
        const root = await fixture({ [timeOffRoute(module)]: timeOffFile(selfRegistration(method, path)) });
        expect(scanChangedFiles(root, [timeOffRoute(module)])).toEqual([]);
    }
});

test("a time off self-service pair in the wrong module still needs RequirePerm", async () => {
    const root = await fixture({
        [timeOffRoute("leave")]: timeOffFile(selfRegistration("GET", "/api/app/overtime/me/orders")),
    });
    expect(scanChangedFiles(root, [timeOffRoute("leave")])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("each of the eight attendance self-service pairs still passes (positive control)", async () => {
    const pairs: readonly [string, string][] = [
        ["GET", "/api/app/attendance/me/today"],
        ["POST", "/api/app/attendance/me/challenges"],
        ["POST", "/api/app/attendance/me/clock-in"],
        ["POST", "/api/app/attendance/me/clock-out"],
        ["POST", "/api/app/attendance/me/breaks/start"],
        ["POST", "/api/app/attendance/me/breaks/end"],
        ["GET", "/api/app/attendance/me/history"],
        ["GET", "/api/app/attendance/me/punches/{id}/evidence"],
    ];
    for (const [method, path] of pairs) {
        const root = await fixture({ [ATTENDANCE_ROUTE]: timeOffFile(selfRegistration(method, path)) });
        expect(scanChangedFiles(root, [ATTENDANCE_ROUTE])).toEqual([]);
    }
});

test("a time off route outside the 14 pairs fails without RequirePerm", async () => {
    const cases: readonly (readonly [string, string, string])[] = [
        ["leave", "POST", "/api/app/leave/me/balances"], // another method on a listed path
        ["leave", "DELETE", "/api/app/leave/me/ledger"], // another method on a listed path
        ["leave", "GET", "/api/app/leave/me/adjustments"], // a new path inside a listed prefix
        ["permohonan", "GET", "/api/app/permohonan/me/requests/{id}/steps"], // a new path inside a listed prefix
        ["overtime", "PATCH", "/api/app/overtime/me/orders/{id}"], // another method on a listed path
        ["permohonan", "GET", "/api/app/permohonan/inbox"],
        ["leave", "GET", "/api/app/leave/balances"],
        ["overtime", "GET", "/api/app/overtime/orders"],
    ];
    for (const [module, method, path] of cases) {
        const root = await fixture({ [timeOffRoute(module)]: timeOffFile(selfRegistration(method, path)) });
        expect(scanChangedFiles(root, [timeOffRoute(module)])).toEqual([
            expect.objectContaining({ rule: "BSEC001", line: 2 }),
        ]);
    }
});

test("a time off self-service pair must still authenticate and require an active account", async () => {
    const root = await fixture({
        [timeOffRoute("leave")]: timeOffFile(
            '\tmux.Handle("GET /api/app/leave/me/balances", httpx.Chain(httpx.Handler(h.x), d.Validate))\n',
        ),
    });
    expect(scanChangedFiles(root, [timeOffRoute("leave")])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});

test("the same time off route with RequirePerm passes (positive control)", async () => {
    const root = await fixture({
        [timeOffRoute("leave")]: timeOffFile(
            '\tmux.Handle("POST /api/app/leave/me/balances", httpx.Chain(httpx.Handler(h.x),\n' +
            "\t\td.Guard.Authenticate, d.Guard.RequireActive, middleware.RequirePerm(rbac.EmployeeRead), d.Validate))\n",
        ),
    });
    expect(scanChangedFiles(root, [timeOffRoute("leave")])).toEqual([]);
});

// Plan time-off top3-s0-F2: evidence that names only the backend does not satisfy a diff that changes apps/web/src.
test("rejects evidence whose scope lists only the backend for a diff that changes the frontend", async () => {
    const files = ["apps/api/internal/modules/leave/routes.go", "apps/web/src/features/leave/leave.service.ts"];
    const evidence = (scope: string, skills: string[]): string =>
        [...skills, `Scope: ${scope}`, "Findings: none", "Remediation: none", "Re-review: completed", "Status: PASS"].join("\n");
    const path = "docs/reviews/2026-12-24-time-off-contract-security.md";
    const required = classifyChangedFiles(files);
    expect(required).toEqual(new Set(["backend", "frontend"]));

    const backendOnly = await fixture({ [path]: evidence("apps/api", ["backend-security-review"]) });
    const rejected = await validateEvidence(backendOnly, [path], required);
    expect(rejected.errors).toEqual(["Evidence is missing frontend-security-review"]);
    expect(rejected.scopes).toEqual(new Set(["backend"]));

    const complete = await fixture({
        [path]: evidence("apps/api and apps/web", ["backend-security-review", "frontend-security-review"]),
    });
    const accepted = await validateEvidence(complete, [path], required);
    expect(accepted.errors).toEqual([]);
    expect(accepted.scopes).toEqual(new Set(["backend", "frontend"]));
});

test("a lookup prefix in another module still needs RequirePerm", async () => {
    const root = await fixture({
        [USER_ROUTE]:
            'func Register(mux *http.ServeMux, d deps.Deps) {\n' +
            '\tmux.Handle("GET /api/app/settings/lookups/companies", httpx.Chain(httpx.Handler(h.x),\n' +
            '\t\td.Guard.Authenticate, d.Guard.RequireActive, d.Validate))\n' +
            '\n\t_ = middleware.RequirePerm(rbac.UserRead)\n' +
            '}\n',
    });
    expect(scanChangedFiles(root, [USER_ROUTE])).toEqual([
        expect.objectContaining({ rule: "BSEC001", line: 2 }),
    ]);
});
