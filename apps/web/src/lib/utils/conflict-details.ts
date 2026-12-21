export interface ConflictIssue {
    path?: string | (string | number)[];
    message: string;
}

function isValidConflictPath(path: unknown): path is string | (string | number)[] | undefined {
    if (path === undefined) return true;
    if (typeof path === "string") return true;
    if (Array.isArray(path)) {
        return path.every((segment) => typeof segment === "string" || typeof segment === "number");
    }
    return false;
}

/** True when a 409 body has no `details`, or `details` is a list of `{ path?, message }` issues. */
export function isConflictDetailsBody(body: unknown): body is { details?: ConflictIssue[] } {
    if (typeof body !== "object" || body === null) return false;
    if (!("details" in body)) return true;
    const details = (body as { details?: unknown }).details;
    if (details === undefined || details === null) return true;
    if (!Array.isArray(details)) return false;
    return details.every(
        (item) =>
            typeof item === "object" &&
            item !== null &&
            "message" in item &&
            typeof item.message === "string" &&
            isValidConflictPath((item as { path?: unknown }).path),
    );
}
