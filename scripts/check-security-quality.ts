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

const BACKEND_ROOT = "apps/api/src/";
const FRONTEND_ROOT = "apps/web/src/";
const EVIDENCE_ROOT = "docs/reviews/";
// Self-service routes: handlers scope every query to the authenticated account, never to a caller-supplied id.
const SELF_SERVICE_ROOT = "apps/api/src/modules/application/me/";
// Global lookup read (S01 exception): only the `GET /` list of these route files has no permission.
// The lists hold reference data (names, or the latest exchange rates) that many screens read. Add a file only with an owner decision in a plan.
const GLOBAL_LOOKUP_READ_ROUTES: ReadonlySet<string> = new Set([
    "apps/api/src/modules/application/master/unit/unit.route.ts",
    "apps/api/src/modules/application/master/unit-conversion/unit-conversion.route.ts",
    "apps/api/src/modules/application/master/size/size.route.ts",
    "apps/api/src/modules/application/master/exchange-rate/exchange-rate.route.ts",
    "apps/api/src/modules/application/item/category/category.route.ts",
]);
const LIST_ROUTE_REGISTRATION = /^\.get\s*\(\s*["'`]\/["'`]\s*,/;

const isProductionSource = (file: string): boolean =>
    (file.startsWith(BACKEND_ROOT) || file.startsWith(FRONTEND_ROOT)) &&
    !file.includes("/test/") &&
    !/\.(test|spec)\.[cm]?[jt]sx?$/.test(file);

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
        if (file.startsWith(BACKEND_ROOT)) scopes.add("backend");
        if (file.startsWith(FRONTEND_ROOT)) scopes.add("frontend");
    }
    return scopes;
}

function scanBackend(file: string, source: string): SecurityFinding[] {
    const findings: SecurityFinding[] = [];
    const add = (rule: string, pattern: RegExp, message: string): void => {
        const match = pattern.exec(source);
        if (match?.index !== undefined) findings.push(finding(rule, file, source, match.index, message));
    };

    if (file.endsWith(".route.ts") && file.startsWith("apps/api/src/modules/application/") &&
        !file.startsWith("apps/api/src/modules/auth/") && !file.startsWith(SELF_SERVICE_ROOT)) {
        const routeCalls = /\.(?:get|post|put|patch|delete)\s*\(/g;
        let routeMatch: RegExpExecArray | null;
        let checkedRoutes = 0;
        const isGlobalLookupRead = GLOBAL_LOOKUP_READ_ROUTES.has(file);
        while ((routeMatch = routeCalls.exec(source)) !== null) {
            checkedRoutes += 1;
            const end = source.indexOf(");", routeMatch.index);
            const registration = source.slice(routeMatch.index, end >= 0 ? end + 2 : routeMatch.index + 600);
            if (isGlobalLookupRead && LIST_ROUTE_REGISTRATION.test(registration)) continue;
            if (!/require(?:Any)?Perm\s*\(/.test(registration)) {
                findings.push(finding(
                    "BSEC001",
                    file,
                    source,
                    routeMatch.index,
                    "Protected application routes must declare explicit requirePerm or requireAnyPerm middleware on each route.",
                ));
            }
        }
        const mountsChildRoute = /\.route\s*\(/.test(source);
        if (checkedRoutes === 0 && !mountsChildRoute && !/require(?:Any)?Perm\s*\(/.test(source)) {
            findings.push(finding(
                "BSEC001",
                file,
                source,
                0,
                "Protected application routes must declare explicit requirePerm or requireAnyPerm middleware on each route.",
            ));
        }
    }

    if (file.endsWith(".controller.ts")) {
        add(
            "BSEC002",
            /c\.req\.json\s*\(/,
            "Controller must read validated payloads through the validation boundary, not c.req.json().",
        );
    }

    add(
        "BSEC003",
        /\.(?:\$queryRawUnsafe|\$executeRawUnsafe)\s*\(|\.(?:\$queryRaw|\$executeRaw)\s*\(\s*`/,
        "Raw SQL must use Prisma.sql/Prisma.join parameterization; never interpolate user input into a raw template.",
    );

    if (file.endsWith(".schema.ts") || file.endsWith(".dto.ts")) {
        add(
            "BSEC004",
            /\b(?:password_hash|refresh_token|access_token)\s*:/,
            "Response/schema contracts must not expose credential or token fields.",
        );
    }

    if ((file.endsWith(".worker.ts") || file.endsWith(".processor.ts")) && /\bjob\.data\b/.test(source)) {
        const parseCall = /\.(parse|safeParse)\s*\(\s*job\.data\s*\)/.exec(source);
        const safeParseAssignment = /\b(?:const|let)\s+(\w+)\s*=\s*[^;\n]*\.safeParse\s*\(\s*job\.data\s*\)/.exec(source);
        const safeParseResultUsed = safeParseAssignment?.[1] !== undefined &&
            new RegExp(`\\b${safeParseAssignment[1]}\\.(?:success|data)\\b`).test(source);
        if (!parseCall || (parseCall[1] === "safeParse" && !safeParseResultUsed)) {
            findings.push(finding(
                "BSEC005",
                file,
                source,
                parseCall?.index ?? source.indexOf("job.data"),
                "Queue workers and processors must validate job.data with the worker payload schema and use the validated result.",
            ));
        }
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
