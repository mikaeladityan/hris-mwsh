// Pure helpers of the parameter version form: the value fields that the JSON Schema of a catalog entry
// asks for (D4), the form-to-wire conversion, the browser check, and the display of a value.
// The browser checks the type and the required fields only; the server checks the full schema (BR3).
import type { ResponseSettingsParameterDTO } from "@/lib/contract-types";

export type ScopeLevel = ResponseSettingsParameterDTO["scope_levels"][number];
type JsonSchema = Record<string, unknown>;

export type ValueFieldKind = "integer" | "number" | "boolean" | "text" | "enum";

export interface ValueField {
    /** The react-hook-form path: `value`, or `value.<property>` for an object schema. */
    path: string;
    label: string;
    kind: ValueFieldKind;
    required: boolean;
    options?: { value: string; label: string }[];
    min?: number;
    max?: number;
}

export interface ValueIssue {
    path: string[];
    message: string;
}

const isRecord = (value: unknown): value is JsonSchema => typeof value === "object" && value !== null && !Array.isArray(value);

function kindOf(schema: JsonSchema): ValueFieldKind {
    if (Array.isArray(schema.enum)) return "enum";
    if (schema.type === "integer") return "integer";
    if (schema.type === "number") return "number";
    if (schema.type === "boolean") return "boolean";
    return "text";
}

function fieldOf(path: string, label: string, schema: JsonSchema, required: boolean): ValueField {
    const kind = kindOf(schema);
    const field: ValueField = { path, label, kind, required };
    if (kind === "enum" && Array.isArray(schema.enum)) {
        field.options = schema.enum.map((option) => ({ value: String(option), label: String(option) }));
    }
    if (typeof schema.minimum === "number") field.min = schema.minimum;
    if (typeof schema.maximum === "number") field.max = schema.maximum;
    return field;
}

function propertiesOf(schema: JsonSchema): [string, JsonSchema][] {
    if (schema.type !== "object" || !isRecord(schema.properties)) return [];
    return Object.entries(schema.properties).flatMap(([key, property]) => (isRecord(property) ? [[key, property] as [string, JsonSchema]] : []));
}

/** One field per JSON Schema type. An object schema gives one field per property (one level deep). */
export function buildValueFields(schema: JsonSchema): ValueField[] {
    const properties = propertiesOf(schema);
    if (schema.type !== "object") return [fieldOf("value", "Nilai", schema, true)];
    const required = Array.isArray(schema.required) ? schema.required : [];
    return properties.map(([key, property]) =>
        fieldOf(`value.${key}`, typeof property.title === "string" ? property.title : key, property, required.includes(key)),
    );
}

const emptyOf = (schema: JsonSchema): string | boolean => (kindOf(schema) === "boolean" ? false : "");

/** The value of a new form: text for a number, `false` for a switch. */
export function emptyValue(schema: JsonSchema): unknown {
    if (schema.type !== "object") return emptyOf(schema);
    return Object.fromEntries(propertiesOf(schema).map(([key, property]) => [key, emptyOf(property)]));
}

const toFormScalar = (schema: JsonSchema, value: unknown): string | boolean => {
    if (kindOf(schema) === "boolean") return value === true;
    return value === null || value === undefined ? "" : String(value);
};

/** A wire value → the form value (a number becomes text, so the input keeps what the user typed). */
export function valueToForm(schema: JsonSchema, value: unknown): unknown {
    if (schema.type !== "object") return toFormScalar(schema, value);
    const source = isRecord(value) ? value : {};
    return Object.fromEntries(propertiesOf(schema).map(([key, property]) => [key, toFormScalar(property, source[key])]));
}

function fromFormScalar(schema: JsonSchema, value: unknown): unknown {
    const kind = kindOf(schema);
    if (kind === "boolean") return value === true;
    if (kind === "integer" || kind === "number") return Number(String(value ?? "").trim());
    return typeof value === "string" ? value : "";
}

const isBlank = (value: unknown): boolean => typeof value !== "boolean" && String(value ?? "").trim() === "";

/** The form value → the wire value. A blank optional property of an object is left out. */
export function valueFromForm(schema: JsonSchema, value: unknown): unknown {
    if (schema.type !== "object") return fromFormScalar(schema, value);
    const source = isRecord(value) ? value : {};
    const entries = propertiesOf(schema)
        .filter(([key, property]) => kindOf(property) === "boolean" || !isBlank(source[key]))
        .map(([key, property]) => [key, fromFormScalar(property, source[key])]);
    return Object.fromEntries(entries);
}

function issueOf(schema: JsonSchema, label: string, value: unknown, required: boolean): string | null {
    const kind = kindOf(schema);
    if (kind === "boolean") return null;
    if (isBlank(value)) return required ? `${label} wajib diisi` : null;
    const text = String(value).trim();
    if (kind === "integer") {
        if (Number.isNaN(Number(text))) return `${label} harus berupa angka`;
        return Number.isInteger(Number(text)) ? null : `${label} harus bilangan bulat`;
    }
    if (kind === "number") return Number.isNaN(Number(text)) ? `${label} harus berupa angka` : null;
    return null;
}

/** The browser check: required and type. The limits and the full schema stay with the server (BR3). */
export function validateValue(schema: JsonSchema, value: unknown): ValueIssue[] {
    if (schema.type !== "object") {
        const message = issueOf(schema, "Nilai", value, true);
        return message ? [{ path: ["value"], message }] : [];
    }
    const source = isRecord(value) ? value : {};
    const required = Array.isArray(schema.required) ? schema.required : [];
    return propertiesOf(schema).flatMap(([key, property]) => {
        const label = typeof property.title === "string" ? property.title : key;
        const message = issueOf(property, label, source[key], required.includes(key));
        return message ? [{ path: ["value", key], message }] : [];
    });
}

/** Levels the actor may write. Without `company:access:all`, only the levels bound to one company (AC44). */
// An employee belongs to one company, so the level Karyawan is bound to one company too (settings/flow.md → Scope write rule).
const COMPANY_BOUND_LEVELS: readonly ScopeLevel[] = ["company", "location", "employee"];

export const isCompanyBoundLevel = (level: ScopeLevel): boolean => COMPANY_BOUND_LEVELS.includes(level);

/** Koreksi and Batalkan Versi: a scheduled version without a pending change, at a scope the actor may write (BR11, AC33). */
export function canChangeVersion(
    version: { status: string; pending_change_id: string | null; scope: { level: ScopeLevel } },
    canManage: boolean,
    canAccessAll: boolean,
): boolean {
    return (
        canManage &&
        version.status === "scheduled" &&
        version.pending_change_id === null &&
        (canAccessAll || isCompanyBoundLevel(version.scope.level))
    );
}

export function allowedScopeLevels(levels: readonly ScopeLevel[], canAccessAll: boolean): ScopeLevel[] {
    return levels.filter((level) => canAccessAll || isCompanyBoundLevel(level));
}

/** The limits of a catalog entry as one short text: a range, one bound, the allowed values, or a dash. */
export function formatLimits(limits: Record<string, unknown>): string {
    const { minimum, maximum, allowed_values: allowed } = limits;
    if (Array.isArray(allowed) && allowed.length > 0) return allowed.map(String).join(", ");
    if (typeof minimum === "number" && typeof maximum === "number") return `${minimum}–${maximum}`;
    if (typeof minimum === "number") return `≥ ${minimum}`;
    if (typeof maximum === "number") return `≤ ${maximum}`;
    return "—";
}

/** A value as a table cell shows it: a number with its unit, a boolean as Ya or Tidak, an object as JSON. */
export function formatParameterValue(value: unknown, unit: string | null): string {
    if (value === null || value === undefined) return "—";
    if (typeof value === "boolean") return value ? "Ya" : "Tidak";
    if (typeof value === "number") {
        const text = value.toLocaleString("id-ID", { maximumFractionDigits: 6 });
        return unit ? `${text} ${unit}` : text;
    }
    if (typeof value === "string") return unit ? `${value} ${unit}` : value;
    return JSON.stringify(value);
}
