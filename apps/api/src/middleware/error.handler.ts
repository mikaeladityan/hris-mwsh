import type { ErrorHandler } from 'hono';
import { HTTPException } from 'hono/http-exception';
import { AppError, ServiceUnavailableError, ValidationError } from '../lib/errors.js';
import { logger } from '../lib/logger.js';

export const errorHandler: ErrorHandler = (err, c) => {
  const requestId = c.get('requestId');

  if (err instanceof ValidationError) {
    return c.json(
      {
        success: false,
        error: 'ValidationError',
        message: err.message,
        code: err.code,
        ...(err.details === undefined ? {} : { details: err.details }),
        requestId,
      },
      err.statusCode as Parameters<typeof c.json>[1],
    );
  }

  if (err instanceof AppError) {
    if (err instanceof ServiceUnavailableError && err.retryAfterSeconds !== undefined) {
      c.header('Retry-After', String(err.retryAfterSeconds));
    }
    return c.json(
      {
        success: false,
        error: err.constructor.name,
        message: err.message,
        code: err.code,
        ...('details' in err && err.details !== undefined ? { details: err.details } : {}),
        requestId,
      },
      err.statusCode as Parameters<typeof c.json>[1],
    );
  }

  if (err instanceof HTTPException) {
    return c.json(
      {
        success: false,
        error: 'HttpException',
        message: err.message,
        code: 'HTTP_EXCEPTION',
        requestId,
      },
      err.status,
    );
  }

  logger.error('Unhandled Exception', {
    error: err.message,
    stack: process.env['NODE_ENV'] === 'production' ? undefined : err.stack,
    requestId,
  });

  return c.json(
    {
      success: false,
      error: 'InternalServerError',
      message: 'Internal Server Error',
      code: 'INTERNAL_SERVER_ERROR',
      requestId,
    },
    500,
  );
};
