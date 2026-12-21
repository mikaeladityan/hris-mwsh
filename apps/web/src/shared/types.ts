// FE-only shared types. Enums + HTTP envelope moved to @hris/shared (SP4a) —
// import them from "@hris/shared" instead.

export type ImportPreviewResponseDTO = {
    total: number;
    valid: number;
    invalid: number;
    preview: unknown[];
    errors: {
        row: number;
        error: unknown;
    }[];
};

export type RedisProduct = {
    id: number;
    code: string;
    name: string;
    type?: string;
    size: string;
};

export type RedisRawMaterial = {
    id: number;
    name: string;
};
