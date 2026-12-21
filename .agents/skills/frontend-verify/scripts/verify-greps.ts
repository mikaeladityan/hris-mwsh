#!/usr/bin/env bun
// Canonical frontend greps (frontend-verify step 6). One source for frontend-verify and
// frontend-code-review. Exits 1 on any hit, 2 on a usage or git error.
//
//   bun .agents/skills/frontend-verify/scripts/verify-greps.ts [--base <ref>] [--all] [--include-ui]
//
// Default scope: lines added since the merge base of <ref> and HEAD, plus uncommitted and untracked files.
// The default <ref> is the full ref of the PR base: refs/remotes/origin/staging, or
// refs/remotes/origin/main for hotfix/* and the staging release PR (docs/ai-development-flow.md §2.0.1).
// git show-ref --verify resolves the default ref by its exact name. A missing ref stops the run with exit 2;
// there is no fallback. apps/web has legacy deviations
// (docs/DESIGN.md -> Known Deviations, ensureQueryData in existing routes). The gate blocks new
// ones only. Fix an old one when you touch its line.
//
// --all scans every line of apps/web/src (audit; legacy hits are expected).
// --root <dir> treats <dir> as the repo root (it scans <dir>/apps/web): use it for probes in a
// scratch folder, never under the real apps/ (flow §8.1).
// --include-ui also checks src/components/ui/** for 6g (after you add or retune a shadcn file).

import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve, sep } from "node:path";
import { fileURLToPath } from "node:url";

import { exactRefSha, prBase, remoteRef } from "../../../../scripts/base-branch";

const here = dirname(fileURLToPath(import.meta.url));

const flagValue = (name: string): string | null => {
    const i = process.argv.indexOf(name);
    if (i === -1) return null;
    const v = process.argv[i + 1];
    if (!v || v.startsWith("--")) {
        console.error(`${name} needs a value`);
        process.exit(2);
    }
    return v;
};

// --root is a CLI flag, not an environment variable, so the caller's environment cannot
// redirect a verify run.
const rootArg = flagValue("--root");
const root = rootArg ? resolve(rootArg) : resolve(here, "..", "..", "..", "..");
const web = join(root, "apps", "web");
const includeUi = process.argv.includes("--include-ui");
const scanAll = process.argv.includes("--all");
const baseArg = flagValue("--base");

// Paths are compared with "/" separators on every platform, relative to apps/web.
const posix = (f: string) => f.split(sep).join("/");
const under = (f: string, dir: string) => f.startsWith(dir);
const isTest = (f: string) => under(f, "src/test/") || /\.(test|spec)\.tsx?$/.test(f) || f.includes("/__tests__/");
const isUi = (f: string) => under(f, "src/components/ui/");
// Print output is the DS-P01 exception: print-report plus the feature HTML print builders
// (`*-print.ts`), which emit grayscale print markup as strings.
const isPrint = (f: string) =>
    f === "src/components/ui/print-report.tsx" || f === "src/lib/utils/print-report.ts" || /-print\.ts$/.test(f);
const isCode = (f: string) => /\.(ts|tsx)$/.test(f) && !f.endsWith(".gen.ts");

const PALETTES =
    "slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose";
const PREFIXES =
    "bg|text|border-[xytrblse]|border|ring-offset|ring|fill|stroke|outline|divide|from|via|to|decoration|shadow|accent|caret|placeholder";

type Check = {
    id: string;
    rule: string;
    pattern: RegExp;
    roots: string[];
    exclude?: (file: string) => boolean;
};

const CHECKS: Check[] = [
    {
        id: "6a",
        rule: "FU02 / DS-C01 named Tailwind palettes",
        pattern: new RegExp(`(${PREFIXES})-(${PALETTES})-[0-9]{2,3}`),
        roots: ["src/features/", "src/app/", "src/components/", "src/lib/", "src/hooks/", "src/shared/"],
        exclude: (f) => isPrint(f) || isTest(f),
    },
    {
        id: "6b",
        rule: "FU02 / DS-C02 hex, rgb(), hsl(), oklch() literals in components",
        // 6- and 8-digit hex anywhere; 3- and 4-digit hex only in a Tailwind arbitrary value or a
        // quoted string, so "Cuti #123" in text is not a hit.
        pattern:
            /#(?:[0-9a-fA-F]{8}|[0-9a-fA-F]{6})\b|\[#[0-9a-fA-F]{3,4}\]|['"`]#[0-9a-fA-F]{3,4}['"`]|\b(rgba?|hsla?|oklch|oklab|lch|lab)\(/,
        roots: ["src/features/", "src/app/", "src/components/"],
        exclude: (f) => isPrint(f) || isTest(f),
    },
    {
        id: "6c",
        rule: "FU01 / FF08 / DS-N01-N02 native controls in features and routes",
        pattern:
            /<(select|option|datalist|dialog|details|summary|progress|meter|textarea|button)\b|<table(?![.\w-])|type=["'{]*(date|time|month|week|datetime-local|checkbox|radio|range|color)\b|(^|[^.\w$])(window\.)?(alert|confirm|prompt)\(|<(div|span|a|td|th|p|img|svg|li|label|Button)\b[^>]*\stitle=/,
        roots: ["src/features/", "src/app/"],
        exclude: (f) => isPrint(f) || isTest(f),
    },
    {
        id: "6d",
        rule: "FD05 deprecated TanStack Query methods (use queryClient.query / infiniteQuery)",
        pattern:
            /\b(ensureQueryData|prefetchQuery|fetchQuery|prefetchInfiniteQuery|fetchInfiniteQuery|ensureInfiniteQueryData)\b/,
        roots: ["src/"],
    },
    {
        id: "6e",
        rule: "FA02 server function calls (`<name>Fn(`), fetch, and axios only in *.service.ts",
        // A server function is named `<name>Fn` (ADR 0033 §1). `create*Fn` factories are not calls.
        pattern: /(?<![.\w$])(?!create)[a-z][A-Za-z0-9]*Fn\(|(^|[^\w.$])fetch\(|\baxios\b/,
        roots: ["src/features/", "src/app/", "src/components/", "src/hooks/", "src/shared/"],
        // Text samples shown to integration clients are documentation, not calls. `file-upload.ts` posts a file to the
        // file routes of this app (ADR 0033 §10).
        exclude: (f) =>
            f.endsWith(".service.ts") || f.endsWith(".functions.ts") || f.endsWith(".samples.ts") || f.endsWith("/file-upload.ts") || isTest(f),
    },
    {
        id: "6f",
        rule: "FS02 no token or session in Web Storage; no document.cookie",
        pattern: /\b(localStorage|sessionStorage)\b.*\b(token|session|auth|jwt|bearer)|document\.cookie/i,
        roots: ["src/"],
        exclude: isTest,
    },
    {
        id: "6g",
        rule: "DS-S01 radius from --radius only, DS-C06 no white/black utilities",
        // rounded-xl..4xl (with a side or corner prefix) and arbitrary rounded-[...]; a value built
        // from the --radius token (calc(var(--radius)...)) or inherit passes.
        pattern:
            /\brounded(-[a-z]{1,2})?-(xl|2xl|3xl|4xl)\b|\brounded(-[a-z]{1,2})?-\[(?!calc\(var\(--radius|inherit\])|\b(bg|text|border)-(white|black)\b/,
        roots: ["src/features/", "src/app/", "src/components/"],
        exclude: (f) => (!includeUi && isUi(f)) || isPrint(f) || isTest(f),
    },
    {
        id: "6h",
        rule: "L017 number formatting without a locale (use formatNumber / formatQuantity from lib/utils)",
        // toLocaleString() and Intl.NumberFormat() with no first argument pick the browser locale,
        // so the separators differ per machine. A locale string or a variable as the first argument passes.
        pattern: /\btoLocaleString\(\s*\)|\bNumberFormat\(\s*\)/,
        roots: ["src/features/", "src/app/", "src/components/"],
        exclude: (f) => isPrint(f) || isTest(f),
    },
    {
        id: "6i",
        rule: "L047 bare CSS variable in a Tailwind arbitrary value (w-[--x] compiles to width: --x)",
        // Tailwind 4 needs w-(--x) or w-[var(--x)]; the shared form components use style={{ width: "var(--x)" }}.
        pattern: /\b[a-z][a-z0-9-]*-\[--[\w-]+\]/,
        roots: ["src/features/", "src/app/", "src/components/"],
        exclude: isTest,
    },
];

type Line = { file: string; line: number; text: string };

const walk = (dir: string, out: string[] = []): string[] => {
    if (!existsSync(dir)) return out;
    for (const name of readdirSync(dir)) {
        const path = join(dir, name);
        if (statSync(path).isDirectory()) walk(path, out);
        else out.push(path);
    }
    return out;
};

const allLines = (file: string): Line[] =>
    readFileSync(join(web, file), "utf8")
        .split("\n")
        .map((text, i) => ({ file, line: i + 1, text }));

const git = (args: string[]): string | null => {
    const r = spawnSync("git", args, { cwd: root, encoding: "utf8", maxBuffer: 64 * 1024 * 1024 });
    return r.status === 0 ? r.stdout : null;
};

// The full remote-tracking ref of the PR base of the checked-out branch (flow §2.0.1). No fallback:
// a staging-based branch never diffs against origin/main. A short name could resolve to a local branch.
const prBaseRef = (): string => {
    const head = git(["symbolic-ref", "--short", "-q", "HEAD"]);
    return remoteRef(prBase(head ? head.trim() : ""));
};

const mergeBase = (): string => {
    const ref = baseArg ?? prBaseRef();
    // The default ref resolves exactly to a SHA; a local branch with the same name never stands in.
    const target = baseArg ?? exactRefSha(ref, root);
    const mb = target ? git(["merge-base", target, "HEAD"]) : null;
    if (mb) return mb.trim();
    console.error(
        `verify-greps: cannot find a merge base with ${ref}. Run bun scripts/base-branch.ts --fetch --require, or pass --base <ref> or --all`,
    );
    process.exit(2);
};

// Added lines between the merge base and the working tree, plus every line of untracked files.
const changedLines = (): Line[] => {
    const base = mergeBase();
    const diff = git(["diff", "-U0", "--no-color", "--no-ext-diff", base, "--", "apps/web/src"]);
    if (diff === null) {
        console.error("verify-greps: git diff failed");
        process.exit(2);
    }
    const out: Line[] = [];
    let file: string | null = null;
    let next = 0;
    for (const raw of diff.split("\n")) {
        if (raw.startsWith("+++ ")) {
            const path = raw.slice(4);
            file = path === "/dev/null" ? null : path.replace(/^b\//, "").replace(/^apps\/web\//, "");
            continue;
        }
        const hunk = /^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@/.exec(raw);
        if (hunk) {
            next = Number(hunk[1]);
            continue;
        }
        if (file && raw.startsWith("+")) {
            out.push({ file, line: next, text: raw.slice(1) });
            next += 1;
        }
    }
    const untracked = git(["ls-files", "--others", "--exclude-standard", "--", "apps/web/src"]) ?? "";
    for (const path of untracked.split("\n").filter(Boolean)) {
        const file = path.replace(/^apps\/web\//, "");
        if (isCode(file)) out.push(...allLines(file));
    }
    return out;
};

const main = (): void => {
    if (!existsSync(web)) {
        console.log("verify-greps: SKIPPED (apps/web not found); report 6a-6i as skipped, not as passed");
        return;
    }
    const lines = scanAll
        ? walk(join(web, "src"))
              .map((f) => posix(relative(web, f)))
              .filter(isCode)
              .flatMap(allLines)
        : changedLines().filter((l) => isCode(l.file));

    let hits = 0;
    for (const check of CHECKS) {
        let checkHits = 0;
        for (const l of lines) {
            if (!check.roots.some((r) => under(l.file, r))) continue;
            if (check.exclude?.(l.file)) continue;
            if (!check.pattern.test(l.text)) continue;
            if (checkHits === 0) console.log(`\n[${check.id}] ${check.rule}`);
            checkHits += 1;
            console.log(`  apps/web/${l.file}:${l.line}: ${l.text.trim().slice(0, 160)}`);
        }
        hits += checkHits;
    }
    const scope = scanAll ? "all lines" : `${lines.length} added line(s)`;
    if (hits > 0) {
        console.log(`\nverify-greps: ${hits} hit(s) in ${scope}; each one is a finding with the rule id above.`);
        process.exit(1);
    }
    console.log(`verify-greps: no hit (6a-6i, ${scope})`);
};

main();
