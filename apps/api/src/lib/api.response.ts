import type { Context } from "hono";

export function sendSuccess<T>(c: Context, data: T, status: 200 | 201 | 202 = 200): Response {
    return c.json({ status: "success", data }, status);
}

/**
 * Create an HTTP Response that serves a CSV file as download.
 *
 * Buffer is runtime-compatible with BodyInit (Uint8Array) but TypeScript's
 * strict structural check doesn't see it — the cast is centralized here so
 * module controllers never need `as unknown as BodyInit`.
 */
export function csvResponse(buffer: Buffer, filename: string): Response {
    return new Response(buffer as unknown as BodyInit, {
        status: 200,
        headers: {
            "Content-Type": "text/csv; charset=utf-8",
            "Content-Disposition": `attachment; filename="${filename}"`,
        },
    });
}
