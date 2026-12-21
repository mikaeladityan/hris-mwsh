import type { MiddlewareHandler } from 'hono';
import { logger } from '../lib/logger.js';

const BODY_METHODS = new Set(['POST', 'PUT', 'PATCH']);
// A refused body is re-read only when it is small; a 413 or a large body (512 KB stock documents) is never re-read.
const RAW_BODY_LOG_MAX_BYTES = 64 * 1024;

const mayReadRawBody = (status: number, contentLength: string | undefined): boolean => {
  if (status === 413) return false;
  const bytes = Number(contentLength);
  return Number.isFinite(bytes) && bytes <= RAW_BODY_LOG_MAX_BYTES;
};

/** A request whose body is never logged. `methods` defaults to every body method. */
export type RequestLogOmission = { methods?: readonly string[]; path: RegExp };

export type RequestLoggerOptions = {
  // The caller decides which paths keep their body out of the log; the decision is taken before the route runs,
  // so it holds for accepted, refused and unauthenticated requests alike.
  omitBody?: readonly RequestLogOmission[];
};

export const createRequestLogger = (options: RequestLoggerOptions = {}): MiddlewareHandler => {
  const omissions = options.omitBody ?? [];
  return async (c, next) => {
    const start = Date.now();
    const omitBody = omissions.some(
      (rule) => (rule.methods ?? [...BODY_METHODS]).includes(c.req.method) && rule.path.test(c.req.path),
    );
    await next();
    const status = c.res.status;
    const duration = Date.now() - start;
    const level = status >= 500 ? 'error' : status >= 400 ? 'warn' : 'http';

    // Prefer the already-validated/parsed data (set by `validate()` downstream) over
    // re-reading the raw request — cheaper and never touches multipart/file bodies.
    const query = c.req.valid('query' as never) ?? c.req.query();
    let body: unknown;
    if (!omitBody && BODY_METHODS.has(c.req.method)) {
      body = c.req.valid('json' as never);
      if (
        body === undefined &&
        (c.req.header('content-type') ?? '').includes('application/json') &&
        mayReadRawBody(status, c.req.header('content-length'))
      ) {
        body = await c.req.json().catch(() => undefined);
      }
    }

    logger[level](`${c.req.method} ${c.req.path} ${status} ${duration}ms`, {
      requestId: c.get('requestId'),
      method: c.req.method,
      path: c.req.path,
      status,
      durationMs: duration,
      ...(Object.keys(query).length ? { query } : {}),
      ...(body !== undefined ? { body } : {}),
    });
  };
};

export const requestLogger: MiddlewareHandler = createRequestLogger();
