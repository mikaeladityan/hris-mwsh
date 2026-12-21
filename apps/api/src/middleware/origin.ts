import type { MiddlewareHandler } from 'hono';
import { env } from '../config/env.js';
import { corsConfig } from '../config/env.js';
import { ForbiddenError } from '../lib/errors.js';

export const originGuard: MiddlewareHandler = async (c, next) => {
  if (env.isDevelopment || process.env.NODE_ENV === 'test') {
    await next();
    return;
  }

  const origin = c.req.header('Origin');
  if (!origin) throw new ForbiddenError('Origin header required');
  if (!corsConfig.origins.includes(origin)) throw new ForbiddenError('Origin not allowed');

  await next();
};
