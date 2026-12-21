/**
 * Type guard for a row key that a migration made nullable, for example `rm_id` after the item key (ADR 0029).
 * `rows.filter(hasKey("rm_id"))` keeps the rows that hold the key and narrows its type to non-null.
 */
export const hasKey =
    <K extends string>(key: K) =>
    <T extends { [P in K]: unknown }>(row: T): row is T & { [P in K]: NonNullable<T[P]> } =>
        row[key] !== null && row[key] !== undefined;
