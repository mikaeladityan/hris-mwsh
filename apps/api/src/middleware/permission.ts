// src/middleware/permission.ts
import type { MiddlewareHandler } from 'hono';
import type { PermissionKey } from '@hris/shared/rbac/permissions';
import { ForbiddenError } from '../lib/errors.js';
import type { RequestUser } from '../types/index.js';

export const requirePerm = (key: PermissionKey): MiddlewareHandler<{ Variables: { user: RequestUser } }> =>
  async (c, next) => {
    const user = c.get('user');
    // System positions bypass per-key checks — access must not depend on the
    // seed keeping permissions[] in sync with the registry after new keys ship.
    if (user?.is_system) {
      await next();
      return;
    }
    const allowed = user?.perms?.some((perm) => perm === key);
    if (!allowed) {
      throw new ForbiddenError(`Permission required: ${key}`);
    }
    await next();
  };

export const requireAnyPerm = (...keys: PermissionKey[]): MiddlewareHandler<{ Variables: { user: RequestUser } }> =>
  async (c, next) => {
    const user = c.get('user');
    if (user?.is_system || keys.some((key) => user?.perms?.includes(key))) {
      await next();
      return;
    }
    throw new ForbiddenError(`One permission required: ${keys.join(', ')}`);
  };
