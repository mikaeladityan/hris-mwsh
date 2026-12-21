// Typed access to docs/design.rules.json — the machine-readable companion of
// docs/DESIGN.md. Parsing runs at import time, so malformed or drifted rule
// data fails loudly instead of reaching tooling as an untyped value.
import raw from "./docs/design.rules.json" with { type: "json" };

export type DesignRuleSeverity = "error" | "warning";
export type DesignRuleEnforcement = "gated" | "review";
export type DesignTheme = "light" | "dark";

export interface DesignRule {
    readonly id: string;
    readonly title: string;
    readonly severity: DesignRuleSeverity;
    readonly scope: readonly string[];
    readonly exclude: readonly string[];
    readonly enforcement: DesignRuleEnforcement;
    /** Path of the test/lint that enforces the rule; present only when gated. */
    readonly gate?: string;
    readonly message: string;
}

export interface DesignConfig {
    readonly version: number;
    readonly source: string;
    readonly tokenSource: string;
    readonly themes: { readonly implemented: readonly DesignTheme[]; readonly target: readonly DesignTheme[] };
    readonly rules: readonly DesignRule[];
}

const RULE_ID = /^DS-[A-Z]\d{2}$/;

function isRecord(value: unknown): value is Record<string, unknown> {
    return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isStringArray(value: unknown): value is string[] {
    return Array.isArray(value) && value.every((item) => typeof item === "string");
}

function isTheme(value: unknown): value is DesignTheme {
    return value === "light" || value === "dark";
}

function themes(value: unknown, field: string): DesignTheme[] {
    if (!Array.isArray(value) || !value.every(isTheme)) throw new Error(`design.rules.json: invalid themes.${field}`);
    return value;
}

function parseRule(value: unknown, index: number): DesignRule {
    const where = `design.rules.json: rules[${index}]`;
    if (!isRecord(value)) throw new Error(`${where} is not an object`);
    const { id, title, severity, scope, exclude = [], enforcement, gate, message } = value;
    if (typeof id !== "string" || !RULE_ID.test(id)) throw new Error(`${where}.id must match DS-X00`);
    if (typeof title !== "string" || typeof message !== "string") throw new Error(`${where} (${id}) needs title and message`);
    if (severity !== "error" && severity !== "warning") throw new Error(`${where} (${id}) has invalid severity`);
    if (!isStringArray(scope) || scope.length === 0 || !isStringArray(exclude)) throw new Error(`${where} (${id}) has invalid scope/exclude`);
    if (enforcement !== "gated" && enforcement !== "review") throw new Error(`${where} (${id}) has invalid enforcement`);
    if (enforcement === "gated" && typeof gate !== "string") throw new Error(`${where} (${id}) is gated but names no gate`);
    if (enforcement === "review" && gate !== undefined) throw new Error(`${where} (${id}) is review-only but names a gate`);
    return { id, title, severity, scope, exclude, enforcement, ...(typeof gate === "string" ? { gate } : {}), message };
}

export function parseDesignConfig(value: unknown): DesignConfig {
    if (!isRecord(value)) throw new Error("design.rules.json: root is not an object");
    const { version, source, tokenSource, themes: themeSet, rules } = value;
    if (typeof version !== "number" || typeof source !== "string" || typeof tokenSource !== "string") {
        throw new Error("design.rules.json: version, source, and tokenSource are required");
    }
    if (!isRecord(themeSet)) throw new Error("design.rules.json: themes is required");
    if (!Array.isArray(rules)) throw new Error("design.rules.json: rules must be an array");
    const parsed = rules.map(parseRule);
    const duplicate = parsed.find((rule, index) => parsed.findIndex((other) => other.id === rule.id) !== index);
    if (duplicate) throw new Error(`design.rules.json: duplicate rule id ${duplicate.id}`);
    return {
        version,
        source,
        tokenSource,
        themes: { implemented: themes(themeSet.implemented, "implemented"), target: themes(themeSet.target, "target") },
        rules: parsed,
    };
}

export const designConfig: DesignConfig = parseDesignConfig(raw);

export function getDesignRule(id: string): DesignRule | undefined {
    return designConfig.rules.find((rule) => rule.id === id);
}

export default designConfig;
