import { readFileSync, readdirSync, statSync } from "node:fs";
import { join, relative } from "node:path";
import { describe, expect, test } from "vitest";

const SRC_ROOT = join(process.cwd(), "src");
const PRINT_FILES = new Set([
    "components/ui/print-report.tsx",
    "lib/utils/print-report.ts",
]);
const NAMED_COLOR = /\b(?:bg|text|border|ring|from|via|to|divide|placeholder)-(?:slate|zinc|gray|blue|sky|indigo|violet|purple|emerald|green|teal|yellow|amber|orange|red|rose)-\d{2,3}(?:\/[\d.]+)?\b/g;
const SEMANTIC_SOLID = /bg-(success|warning|info|destructive)\b[^"'`\n]*text-(primary|success|warning|info|destructive)-foreground/g;
// A `-foreground` token is white, made for the solid background. On a light tint (5–30 %, `bg-warning/10`) it is
// unreadable; the tint takes the base token (`text-warning`, docs/DESIGN.md → Peringatan). The check reads each class
// string as a set, so the class order does not matter, and it compares classes of the same variant only
// (`hover:bg-warning hover:text-warning-foreground` is a solid hover state and stays allowed).
const CLASS_STRING = /["'`]([^"'`\n]*\b(?:bg|text)-(?:success|warning|info|destructive)[^"'`\n]*)["'`]/g;
const TINT = /^bg-(?:success|warning|info|destructive)\/(?:[5-9]|[12]\d|30)$/;
const ON_TINT_FOREGROUND = /^text-(?:success|warning|info|destructive)-foreground$/;
function foregroundOnTint(classes: string): boolean {
    const byVariant = new Map<string, string[]>();
    for (const token of classes.split(/\s+/).filter(Boolean)) {
        const cut = token.lastIndexOf(":");
        const variant = cut < 0 ? "" : token.slice(0, cut);
        byVariant.set(variant, [...(byVariant.get(variant) ?? []), token.slice(cut + 1)]);
    }
    const base = byVariant.get("") ?? [];
    // Color utilities only: `text-sm` or `bg-clip-text` set no color, so they do not replace an inherited one.
    const SEMANTIC = "(?:primary|secondary|muted|accent|success|warning|info|destructive|background|foreground|card|popover|border|transparent|white|black|current|inherit)";
    const isBackground = (utility: string) => new RegExp(`^bg-${SEMANTIC}(?:-foreground)?(?:\\/\\d+)?$`).test(utility);
    const isText = (utility: string) => new RegExp(`^text-${SEMANTIC}(?:-foreground)?(?:\\/\\d+)?$`).test(utility);
    // A variant keeps the base background and text color unless it sets its own (`hover:text-x` on a base tint).
    const effective = (variant: string, own: string[]) => variant === ""
        ? own
        : [...(own.some(isBackground) ? [] : base.filter(isBackground)), ...(own.some(isText) ? [] : base.filter(isText)), ...own];
    return [...byVariant.entries()].some(([variant, own]) => {
        const utilities = effective(variant, own);
        return utilities.some((utility) => TINT.test(utility)) && utilities.some((utility) => ON_TINT_FOREGROUND.test(utility));
    });
}

function sourceFiles(directory: string): string[] {
    return readdirSync(directory).flatMap((entry) => {
        const path = join(directory, entry);
        if (statSync(path).isDirectory()) return sourceFiles(path);
        return /\.(?:css|ts|tsx)$/.test(entry) ? [path] : [];
    });
}

describe("frontend palette contract", () => {
    test("defines the approved blue palette and uses Poppins for every font role", () => {
        const styles = readFileSync(join(SRC_ROOT, "styles.css"), "utf8");
        const root = readFileSync(join(SRC_ROOT, "app/__root.tsx"), "utf8");

        expect(styles.toLowerCase()).toMatch(/--foreground:\s*#19293b/);
        expect(styles.toLowerCase()).toMatch(/--sidebar:\s*#19293b/);
        expect(styles.toLowerCase()).toMatch(/--accent-foreground:\s*#253e51/);
        expect(styles.toLowerCase()).toMatch(/--primary:\s*#416e8b/);
        expect(styles.toLowerCase()).toMatch(/--sidebar-accent:\s*#6f9fbc/);
        expect(styles.toLowerCase()).toMatch(/--border:\s*#cbdae6/);
        expect(styles).toMatch(/--font-mono:\s*"Poppins"/);
        expect(root).not.toContain("geist-mono");
    });

    test("defines highlight tokens for forecast group rank", () => {
        const styles = readFileSync(join(SRC_ROOT, "styles.css"), "utf8");
        const theme = styles.match(/@theme inline\s*\{([^}]*)\}/)?.[1] ?? "";
        const root = styles.match(/:root\s*\{([^}]*)\}/)?.[1] ?? "";

        expect(root).toMatch(/--highlight:\s*#b8935a\s*;/i);
        expect(root).toMatch(/--highlight-foreground:\s*#6b4f1f\s*;/i);
        expect(theme).toMatch(/--color-highlight:\s*var\(--highlight\)\s*;/);
        expect(theme).toMatch(/--color-highlight-foreground:\s*var\(--highlight-foreground\)\s*;/);
    });

    test("screen UI uses semantic color tokens without legacy Gold or named Tailwind palettes", () => {
        const violations = sourceFiles(SRC_ROOT)
            .filter((path) => !path.includes("/test/") && !PRINT_FILES.has(relative(SRC_ROOT, path)))
            .flatMap((path) => {
                const source = readFileSync(path, "utf8");
                const matches = [...source.matchAll(NAMED_COLOR)].map((match) => match[0]);
                matches.push(
                    ...[...source.matchAll(SEMANTIC_SOLID)]
                        .filter((match) => match[1] !== match[2])
                        .map((match) => match[0]),
                );
                matches.push(...[...source.matchAll(CLASS_STRING)].map((match) => match[1]!).filter(foregroundOnTint));
                if (/\bgold(?:-soft|-rule)?\b|Flamboyan Gold/i.test(source)) matches.push("legacy-gold");
                return matches.length ? [`${relative(SRC_ROOT, path)}: ${[...new Set(matches)].join(", ")}`] : [];
            });

        expect(violations).toEqual([]);
    });

    test("the tint guard ignores class order and compares one variant at a time", () => {
        expect(foregroundOnTint("bg-warning/10 p-2 text-warning-foreground")).toBe(true);
        expect(foregroundOnTint("text-warning-foreground p-2 bg-warning/10")).toBe(true);
        expect(foregroundOnTint("hover:bg-warning/20 hover:text-warning-foreground")).toBe(true);
        expect(foregroundOnTint("bg-warning/10 text-warning hover:bg-warning hover:text-warning-foreground")).toBe(false);
        expect(foregroundOnTint("bg-destructive/90 text-destructive-foreground")).toBe(false);
        expect(foregroundOnTint("bg-warning text-warning-foreground")).toBe(false);
        // A variant inherits the base background: a white hover text over the base tint is unreadable.
        expect(foregroundOnTint("bg-warning/10 text-warning hover:text-warning-foreground")).toBe(true);
        expect(foregroundOnTint("bg-warning hover:bg-warning/10 hover:text-warning")).toBe(false);
        expect(foregroundOnTint("bg-warning text-warning-foreground hover:bg-warning/10")).toBe(true);
        // A size or clip utility is not a color: the white base text stays over the hover tint.
        expect(foregroundOnTint("bg-warning text-warning-foreground hover:bg-warning/10 hover:text-sm")).toBe(true);
        expect(foregroundOnTint("bg-warning/10 text-warning hover:text-warning-foreground hover:text-xs")).toBe(true);
    });
});
