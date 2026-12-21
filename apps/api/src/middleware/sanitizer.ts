import type { MiddlewareHandler } from 'hono';
import { AppError } from '../lib/errors.js';

const NULL_BYTE_RE = /\0/;
const MAX_QUERY_PARAM_LENGTH = 2000;
const MUTATION_METHODS = new Set(['POST', 'PUT', 'PATCH']);
const ALLOWED_CONTENT_TYPES = ['application/json', 'multipart/form-data', 'application/x-www-form-urlencoded'];

export const sanitizer: MiddlewareHandler = async (c, next) => {
  // Reject null bytes in query params (can bypass filters in downstream systems)
  for (const [key, value] of Object.entries(c.req.query())) {
    if (NULL_BYTE_RE.test(value)) {
      throw new AppError(`Invalid query parameter: ${key}`, 400, 'INVALID_INPUT');
    }
    if (value.length > MAX_QUERY_PARAM_LENGTH) {
      throw new AppError(`Query parameter too long: ${key}`, 400, 'INVALID_INPUT');
    }
  }

  // Require known content-type for mutation requests
  if (MUTATION_METHODS.has(c.req.method)) {
    const ct = c.req.header('content-type') ?? '';
    if (ct && !ALLOWED_CONTENT_TYPES.some((t) => ct.includes(t))) {
      throw new AppError('Unsupported content type', 415, 'UNSUPPORTED_MEDIA_TYPE');
    }
  }

  await next();
};
