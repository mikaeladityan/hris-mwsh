export class AppError extends Error {
    public readonly statusCode: number;
    public readonly code: string;

    constructor(message: string, statusCode: number, code: string) {
        super(message);
        this.statusCode = statusCode;
        this.code = code;
        Object.setPrototypeOf(this, new.target.prototype);
    }
}

export class NotFoundError extends AppError {
    constructor(message = "Resource not found", code = "NOT_FOUND") {
        super(message, 404, code);
    }
}

export class BadRequestError extends AppError {
    constructor(message = "Bad request", code = "BAD_REQUEST") {
        super(message, 400, code);
    }
}

export class UnauthorizedError extends AppError {
    constructor(message = "Unauthorized", code = "UNAUTHORIZED") {
        super(message, 401, code);
    }
}

export class ForbiddenError extends AppError {
    constructor(message = "Forbidden", code = "FORBIDDEN") {
        super(message, 403, code);
    }
}

export class ValidationError extends AppError {
    public readonly details?: unknown;
    constructor(message = "Validation failed", details?: unknown, statusCode = 422, code = "VALIDATION_ERROR") {
        super(message, statusCode, code);
        this.details = details;
    }
}

export class ConflictError extends AppError {
    public readonly details?: unknown;
    constructor(message = "Conflict", code = "CONFLICT", details?: unknown) {
        super(message, 409, code);
        this.details = details;
    }
}

export class TooManyRequestsError extends AppError {
    constructor(message = "Too many requests", code = "TOO_MANY_REQUESTS") {
        super(message, 429, code);
    }
}

export class StorageError extends AppError {
    constructor(message = "Storage operation failed", code = "STORAGE_ERROR") {
        super(message, 502, code);
    }
}

export class PayloadTooLargeError extends AppError {
    constructor(message = "Payload too large", code = "PAYLOAD_TOO_LARGE") {
        super(message, 413, code);
    }
}

export class ImageProcessError extends AppError {
    constructor(message = "Image processing failed") {
        super(message, 500, "IMAGE_PROCESS_ERROR");
    }
}

export class ServiceUnavailableError extends AppError {
    public readonly retryAfterSeconds?: number;
    constructor(message = "Service temporarily unavailable", code = "SERVICE_UNAVAILABLE", retryAfterSeconds?: number) {
        super(message, 503, code);
        this.retryAfterSeconds = retryAfterSeconds;
    }
}

// Integration API: the database pool cannot start a transaction (P2028). The client retries after Retry-After.
export const integrationBusyError = () =>
    new ServiceUnavailableError("ERP sedang sibuk. Ulangi request setelah waktu di header Retry-After.", "INTEGRATION_BUSY", 1);
