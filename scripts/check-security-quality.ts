#!/usr/bin/env bun
import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { isAbsolute, join, normalize, relative } from "node:path";

import { defaultDiffBase } from "./base-branch";

export type SecurityScope = "backend" | "frontend";

export type SecurityFinding = {
    rule: string;
    file: string;
    line: number;
    message: string;
};

export type EvidenceResult = {
    errors: string[];
    scopes: Set<SecurityScope>;
};

// The Go API (ADR 0031): production code is `cmd/` and `internal/`, plus the SQL that defines the schema and the queries.
const BACKEND_ROOT = "apps/api/";
const BACKEND_GO_ROOTS = ["apps/api/cmd/", "apps/api/internal/"];
const FRONTEND_ROOT = "apps/web/src/";
const EVIDENCE_ROOT = "docs/reviews/";
const MODULES_ROOT = "apps/api/internal/modules/";
// Modules whose routes have no permission key by design: `auth` is public or checks its own session,
// and `me` is self-service (each handler scopes every query to the token account, never to a caller-supplied id).
const NO_PERMISSION_MODULES: ReadonlySet<string> = new Set(["auth", "me"]);
// Generated code: sqlc output and the oapi-codegen file. The generators own it; the drift checks guard it.
const isGeneratedGo = (file: string): boolean =>
    file.includes("/store/") || file.startsWith("apps/api/internal/contract/");

// Named BSEC001 exceptions (S01): a lookup route needs an active session and no permission key. Each pair names
// a module route file and the GET prefix that it may register without a key: settings (ADR 0036 decision 8) and
// organization (BR24). The chain must still authenticate and require an active account. Any other
// registration, method, file, or module keeps the full check.
// The second kind (plan attendance D1, assumption A13) is a self-service prefix outside `modules/me`: the attendance
// routes under `/api/app/attendance/me/`. Their handlers read the employee from the token and never from the request
// (BR35). A route of the module outside the prefix keeps the full check, and the route file must still call RequirePerm.
// The attendance exception is an exact list, not a prefix (review cq9-F1): a new `/me/` route needs a change of this
// list, which a reviewer of another model family approves. Every listed handler reads the employee from the token
// and has an own-row test (T02).
const ATTENDANCE_SELF_SERVICE: readonly string[] = [
    "GET /api/app/attendance/me/today",
    "POST /api/app/attendance/me/challenges",
    "POST /api/app/attendance/me/clock-in",
    "POST /api/app/attendance/me/clock-out",
    "POST /api/app/attendance/me/breaks/start",
    "POST /api/app/attendance/me/breaks/end",
    "GET /api/app/attendance/me/history",
    "GET /api/app/attendance/me/punches/{id}/evidence",
];
// Time off self-service routes (plan time-off N12): 14 exact method and path pairs, no prefix and no wildcard. Each
// handler reads the employee from the token and has an own-row test (T02). A new `/me/` route needs a change of this
// list, which a reviewer of another model family approves. The list is the same as the S01 catalog in
// `.agents/skills/backend-dev-flow/references/rules/security.md`.
const PERMOHONAN_SELF_SERVICE: readonly string[] = [
    "GET /api/app/permohonan/me/form-options",
    "POST /api/app/permohonan/me/requests/preview",
    "POST /api/app/permohonan/me/requests",
    "GET /api/app/permohonan/me/requests",
    "GET /api/app/permohonan/me/requests/{id}",
    "POST /api/app/permohonan/me/requests/{id}/cancel",
    "POST /api/app/permohonan/me/requests/{id}/cancellations",
    "GET /api/app/permohonan/me/requests/{id}/attachments/{aid}",
];
const LEAVE_SELF_SERVICE: readonly string[] = [
    "GET /api/app/leave/me/balances",
    "GET /api/app/leave/me/ledger",
];
const OVERTIME_SELF_SERVICE: readonly string[] = [
    "GET /api/app/overtime/me/orders",
    "GET /api/app/overtime/me/orders/{id}",
    "POST /api/app/overtime/me/orders/{id}/accept",
    "POST /api/app/overtime/me/orders/{id}/decline",
];
const NAMED_LOOKUPS: readonly { file: RegExp; prefix?: string; methods?: readonly string[]; routes?: readonly string[] }[] = [
    { file: /^apps\/api\/internal\/modules\/settings\/routes\.go$/, prefix: "/api/app/settings/lookups/", methods: ["GET"] },
    { file: /^apps\/api\/internal\/modules\/organization\/[^/]*routes\.go$/, prefix: "/api/app/organization/lookups/", methods: ["GET"] },
    { file: /^apps\/api\/internal\/modules\/attendance\/[^/]*routes\.go$/, routes: ATTENDANCE_SELF_SERVICE },
    { file: /^apps\/api\/internal\/modules\/permohonan\/[^/]*routes\.go$/, routes: PERMOHONAN_SELF_SERVICE },
    { file: /^apps\/api\/internal\/modules\/leave\/[^/]*routes\.go$/, routes: LEAVE_SELF_SERVICE },
    { file: /^apps\/api\/internal\/modules\/overtime\/[^/]*routes\.go$/, routes: OVERTIME_SELF_SERVICE },
];
const isNamedLookupException = (file: string, registration: string): boolean =>
    NAMED_LOOKUPS.some(({ file: pattern, prefix, methods, routes }) => {
        if (!pattern.test(file)) return false;
        const found = /^\w+\.Handle(?:Func)?\s*\(\s*"([A-Z]+) (\S+?)"/.exec(registration);
        if (found === null) return false;
        if (routes !== undefined) return routes.includes(`${found[1]!} ${found[2]!}`);
        return methods!.includes(found[1]!) && found[2]!.startsWith(prefix!);
    }) &&
    /\bAuthenticate\b/.test(registration) &&
    /\bRequireActive\b/.test(registration);

const isBackendProduction = (file: string): boolean => {
    if (!file.startsWith(BACKEND_ROOT)) return false;
    if (file.endsWith(".go")) {
        return BACKEND_GO_ROOTS.some((root) => file.startsWith(root)) &&
            !file.endsWith("_test.go") &&
            !file.includes("/testdata/") &&
            !isGeneratedGo(file);
    }
    return file.startsWith("apps/api/migrations/") && file.endsWith(".sql") ||
        file.startsWith(MODULES_ROOT) && file.endsWith("/queries.sql");
};

const isProductionSource = (file: string): boolean =>
    isBackendProduction(file) ||
    (file.startsWith(FRONTEND_ROOT) &&
        !file.includes("/test/") &&
        !/\.(test|spec)\.[cm]?[jt]sx?$/.test(file));

const isSafeRelativePath = (file: string): boolean =>
    !isAbsolute(file) && !file.split("/").includes("..") && !file.includes("\\");

const lineNumber = (source: string, index: number): number =>
    source.slice(0, index).split("\n").length;

const finding = (
    rule: string,
    file: string,
    source: string,
    index: number,
    message: string,
): SecurityFinding => ({ rule, file, line: lineNumber(source, index), message });

export function classifyChangedFiles(files: readonly string[]): Set<SecurityScope> {
    const scopes = new Set<SecurityScope>();
    for (const file of files) {
        if (!isProductionSource(file)) continue;
        if (isBackendProduction(file)) scopes.add("backend");
        if (file.startsWith(FRONTEND_ROOT)) scopes.add("frontend");
    }
    return scopes;
}

// Replaces each Go comment (`//` and `/* */`) with spaces and keeps newlines, so offsets and line numbers
// hold. Comment markers inside a string or rune literal stay.
function blankGoComments(source: string): string {
    let out = "";
    let i = 0;
    const blank = (text: string): string => text.replace(/[^\n]/g, " ");
    while (i < source.length) {
        const ch = source[i]!;
        const next = source[i + 1];
        if (ch === "/" && next === "/") {
            const end = source.indexOf("\n", i);
            const stop = end === -1 ? source.length : end;
            out += blank(source.slice(i, stop));
            i = stop;
        } else if (ch === "/" && next === "*") {
            const end = source.indexOf("*/", i + 2);
            const stop = end === -1 ? source.length : end + 2;
            out += blank(source.slice(i, stop));
            i = stop;
        } else if (ch === '"' || ch === "'") {
            let j = i + 1;
            while (j < source.length && source[j] !== ch && source[j] !== "\n") j += source[j] === "\\" ? 2 : 1;
            const stop = Math.min(j + 1, source.length);
            out += source.slice(i, stop);
            i = stop;
        } else if (ch === "`") {
            const end = source.indexOf("`", i + 1);
            const stop = end === -1 ? source.length : end + 1;
            out += source.slice(i, stop);
            i = stop;
        } else {
            out += ch;
            i += 1;
        }
    }
    return out;
}

function scanBackend(file: string, source: string): SecurityFinding[] {
    const findings: SecurityFinding[] = [];
    const add = (rule: string, pattern: RegExp, message: string): void => {
        const match = pattern.exec(source);
        if (match?.index !== undefined) findings.push(finding(rule, file, source, match.index, message));
    };

    if (!file.endsWith(".go")) return findings; // SQL files are in scope for the evidence rule only.

    // A module route file is `internal/modules/<module>/route.go` or any `*routes.go` directly under the module.
    const moduleRoute = /^apps\/api\/internal\/modules\/([^/]+)\/(?:[^/]*routes|route)\.go$/.exec(file);
    if (moduleRoute && !NO_PERMISSION_MODULES.has(moduleRoute[1]!)) {
        const hasPermission = /Require(?:Any)?Perm\s*\(/;
        // A direct `mux.Handle("METHOD /path", …)` registration holds its whole chain, so it must name the
        // permission itself. A registration through a local helper (`route(…)`, `protected(…)`, or a helper
        // that calls `mux.Handle(pattern, …)`) is covered by the file check below: the helper is defined in
        // the same file and must call RequirePerm or RequireAnyPerm.
        // The receiver may have any name and the method may be Handle or HandleFunc. Every comment is
        // blanked first (same length, so line numbers hold): a comment must not satisfy or trigger a check.
        const code = blankGoComments(source);
        const registrations = /\b\w+\.Handle(?:Func)?\s*\(\s*"/g;
        let match: RegExpExecArray | null;
        while ((match = registrations.exec(code)) !== null) {
            const bodyStart = match.index + match[0].length;
            const stop = code.slice(bodyStart).search(/\n\s*\n|\n\}|\b\w+\.Handle(?:Func)?\s*\(/);
            const registration = code.slice(match.index, stop >= 0 ? bodyStart + stop : code.length);
            if (isNamedLookupException(file, registration)) continue;
            if (!hasPermission.test(registration) && !/\b(?:protected|route)\s*\(/.test(registration)) {
                findings.push(finding(
                    "BSEC001",
                    file,
                    source,
                    match.index,
                    "A protected module route must name RequirePerm or RequireAnyPerm in its chain.",
                ));
            }
        }
        if (!hasPermission.test(code)) {
            findings.push(finding(
                "BSEC001",
                file,
                source,
                0,
                "A protected module route file must call RequirePerm or RequireAnyPerm.",
            ));
        }
        if (!/\bValidate\b/.test(source)) {
            findings.push(finding(
                "BSEC002",
                file,
                source,
                0,
                "Module routes must run the request validator (Validate) before the handler.",
            ));
        }
    }

    add(
        "BSEC003",
        /\bfmt\.Sprintf\s*\(\s*[`"][^`"\n]*\b(?:SELECT\b[^`"\n]*\bFROM|INSERT\s+INTO|UPDATE\s+\S+\s+SET|DELETE\s+FROM)\b/i,
        "SQL must be a constant in a queries.sql file or a bound parameter; never build SQL with fmt.Sprintf.",
    );

    if (file.startsWith(MODULES_ROOT)) {
        add(
            "BSEC004",
            /`json:"(?:password_hash|passwordHash|refresh_token|refreshToken|access_token|accessToken)\b/,
            "A module type must not expose a credential or token field; the contract types own the token responses.",
        );
    }

    return findings;
}

function scanFrontend(file: string, source: string): SecurityFinding[] {
    const findings: SecurityFinding[] = [];
    const add = (rule: string, pattern: RegExp, message: string): void => {
        const match = pattern.exec(source);
        if (match?.index !== undefined) findings.push(finding(rule, file, source, match.index, message));
    };

    add(
        "FSEC001",
        /(?:localStorage|sessionStorage)\.setItem\s*\(\s*["'`][^"'`]*(?:token|secret|credential|auth)/i,
        "Access and refresh tokens must remain in memory plus the httpOnly cookie flow, never Web Storage.",
    );
    add(
        "FSEC002",
        /dangerouslySetInnerHTML\s*[:=]/,
        "Do not render untrusted HTML without an explicit sanitizer allowlist.",
    );
    add(
        "FSEC003",
        /VITE_[A-Z0-9_]*(?:KEY|SECRET|TOKEN|PASSWORD|PRIVATE)/,
        "VITE_* values are public client configuration; move credentials to the server environment.",
    );

    const redirectMatch = /(?:navigate|window\.location\.assign)\s*\(([^\n]+)\)/.exec(source);
    const queryVariables = [...source.matchAll(/\b(?:const|let)\s+(\w+)\s*=\s*(?:searchParams\.get|new\s+URLSearchParams)/g)]
        .map((match) => match[1])
        .filter((name): name is string => name !== undefined);
    const redirectArgument = redirectMatch?.[1]?.trim() ?? "";
    const hasSafeGuardForQuery = queryVariables.some((queryVariable) => {
        const escaped = queryVariable.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
        const guard = new RegExp(
            `\\b(?:const|let)\\s+(\\w+)\\s*=\\s*[^;\\n]*\\b${escaped}\\b[^;\\n]*startsWith\\(["']\\/["']\\)[^;\\n]*!\\s*[^;\\n]*startsWith\\(["']\\/\\/["']\\)[^;\\n]*!\\s*[^;\\n]*startsWith\\(["']\\/login["']\\)`,
        ).exec(source);
        return guard?.[1] !== undefined && new RegExp(`\\b${guard[1]}\\b`).test(redirectArgument);
    });
    const usesQueryValue = queryVariables.some((queryVariable) => new RegExp(`\\b${queryVariable}\\b`).test(redirectArgument)) ||
        /(?:searchParams\.get|URLSearchParams)/.test(redirectArgument);
    if (redirectMatch?.index !== undefined && usesQueryValue && !hasSafeGuardForQuery) {
        findings.push(finding(
            "FSEC004",
            file,
            source,
            redirectMatch.index,
            "User-controlled redirects must allow only same-origin-relative paths and reject protocol-relative // values.",
        ));
    }

    return findings;
}

export function scanChangedFiles(root: string, files: readonly string[]): SecurityFinding[] {
    const findings: SecurityFinding[] = [];
    for (const file of files) {
        if (!isProductionSource(file) || !isSafeRelativePath(file)) continue;
        const absolute = join(root, normalize(file));
        let source: string;
        try {
            source = requireSource(root, absolute, file);
        } catch (error) {
            findings.push({
                rule: "SECURITY_SOURCE",
                file,
                line: 1,
                message: error instanceof Error ? error.message : "Changed source file could not be read.",
            });
            continue;
        }
        findings.push(...(file.startsWith(BACKEND_ROOT) ? scanBackend(file, source) : scanFrontend(file, source)));
    }
    return findings.sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line || a.rule.localeCompare(b.rule));
}

function requireSource(root: string, absolute: string, file: string): string {
    const relativePath = relative(root, absolute);
    if (relativePath.startsWith("..") || isAbsolute(relativePath)) {
        throw new Error(`Refusing to read path outside repository: ${file}`);
    }
    try {
        return readFileSync(absolute, "utf8");
    } catch {
        throw new Error(`Changed source file is missing: ${file}`);
    }
}

export async function validateEvidence(
    root: string,
    evidenceFiles: readonly string[],
    requiredScopes: ReadonlySet<SecurityScope>,
): Promise<EvidenceResult> {
    const errors: string[] = [];
    const scopes = new Set<SecurityScope>();
    if (requiredScopes.size === 0) return { errors, scopes };
    const candidates = evidenceFiles.filter(
        (file) => file.startsWith(EVIDENCE_ROOT) && file.endsWith("-security.md") && isSafeRelativePath(file),
    );
    if (candidates.length === 0 && requiredScopes.size > 0) {
        return { errors: ["Security evidence file is required for changed backend/frontend scope"], scopes };
    }

    const validScopes = new Set<SecurityScope>();
    const seenSkillScopes = new Set<SecurityScope>();
    const documentErrors = new Set<string>();
    for (const file of candidates) {
        const absolute = join(root, file);
        const content = await readFile(absolute, "utf8");
        const scopeLine = /^Scope\s*:\s*(.+)$/m.exec(content)?.[1] ?? "";
        const documentScopes = new Set<SecurityScope>();
        if (/apps\/api(?:\/|\b)/.test(scopeLine)) documentScopes.add("backend");
        if (/apps\/web(?:\/|\b)/.test(scopeLine)) documentScopes.add("frontend");
        if (documentScopes.size === 0) documentErrors.add("Evidence Scope must name apps/api or apps/web");
        const commonErrors = [
            !/^Scope\s*:/m.test(content) ? "Evidence is missing Scope:" : undefined,
            !/^Findings\s*:/m.test(content) ? "Evidence is missing Findings:" : undefined,
            !/^Remediation\s*:/m.test(content) ? "Evidence is missing Remediation:" : undefined,
            !/^Re-review\s*:/m.test(content) ? "Evidence is missing Re-review:" : undefined,
            // L323: the LAST line that starts with `Status:` decides; an earlier PASS cannot hide a later FAIL.
            content.split(/\r?\n/).filter((line) => line.startsWith("Status:")).at(-1) !== "Status: PASS"
                ? "Evidence must contain exact Status: PASS"
                : undefined,
        ].filter((error): error is string => error !== undefined);
        for (const error of commonErrors) documentErrors.add(error);
        if (documentScopes.has("backend") && !content.includes("backend-security-review")) {
            documentErrors.add("Evidence is missing backend-security-review");
        } else if (documentScopes.has("backend")) {
            seenSkillScopes.add("backend");
        }
        if (documentScopes.has("frontend") && !content.includes("frontend-security-review")) {
            documentErrors.add("Evidence is missing frontend-security-review");
        } else if (documentScopes.has("frontend")) {
            seenSkillScopes.add("frontend");
        }
        if (commonErrors.length === 0) {
            if (documentScopes.has("backend") && content.includes("backend-security-review")) validScopes.add("backend");
            if (documentScopes.has("frontend") && content.includes("frontend-security-review")) validScopes.add("frontend");
        }
    }

    for (const scope of validScopes) scopes.add(scope);
    if (requiredScopes.has("backend") && !seenSkillScopes.has("backend")) errors.push("Evidence is missing backend-security-review");
    if (requiredScopes.has("frontend") && !seenSkillScopes.has("frontend")) errors.push("Evidence is missing frontend-security-review");
    for (const error of documentErrors) errors.push(error);
    return { errors, scopes };
}

function changedFiles(root: string, base: string, head: string): string[] {
    try {
        const output = execFileSync("git", ["diff", "--name-only", "--diff-filter=ACMRT", base, head], {
            cwd: root,
            encoding: "utf8",
            stdio: ["ignore", "pipe", "ignore"],
        });
        return output.split(/\r?\n/).map((file) => file.trim()).filter(Boolean);
    } catch {
        throw new Error(`Unable to resolve Git diff for base '${base}' and head '${head}'`);
    }
}

function argument(args: readonly string[], name: string): string | undefined {
    const index = args.indexOf(name);
    return index >= 0 ? args[index + 1] : undefined;
}

export async function runSecurityQuality(root: string, args: readonly string[] = process.argv.slice(2)): Promise<number> {
    const head = argument(args, "--head") ?? process.env.GITHUB_SHA ?? "HEAD";
    // Local default: the merge base with the PR base of this branch (flow §2.0.1).
    const configuredBase = argument(args, "--base") ?? process.env.GITHUB_BASE_SHA ?? defaultDiffBase(head, root) ?? "main";
    const base = /^0+$/.test(configuredBase) ? "HEAD^" : configuredBase;
    let files: string[];
    try {
        files = changedFiles(root, base, head);
    } catch (error) {
        console.error(error instanceof Error ? error.message : "Unable to resolve Git diff");
        return 1;
    }
    const scopes = classifyChangedFiles(files);
    const findings = scanChangedFiles(root, files);
    const evidence = await validateEvidence(root, files, scopes);

    for (const item of findings) console.error(`${item.rule} ${item.file}:${item.line} ${item.message}`);
    for (const error of evidence.errors) console.error(`EVIDENCE ${error}`);
    if (findings.length === 0 && evidence.errors.length === 0) {
        console.log(`security-quality: PASS (${files.length} changed files, ${scopes.size} security scope(s))`);
        return 0;
    }
    console.error(`security-quality: FAIL (${findings.length} finding(s), ${evidence.errors.length} evidence error(s))`);
    return 1;
}

if (import.meta.main) process.exitCode = await runSecurityQuality(process.cwd());
