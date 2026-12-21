import type { Context } from 'hono';
import { getCookie, setCookie, deleteCookie } from 'hono/cookie';
import { getConnInfo } from 'hono/bun';
import { env } from '../../config/env.js';
import { sendSuccess } from '../../lib/api.response.js';
import { getValidated } from '../../lib/validator.js';
import { logActivityFor } from '../../lib/activity-logger.js';
import * as authService from './auth.service.js';
import type { RequestLoginDTO, RequestRefreshDTO } from './auth.schema.js';
import type { RequestUser } from '../../types/index.js';

type HonoVars = { Variables: { user: RequestUser } };

function cookieOptions(maxAge: number) {
  return {
    httpOnly: true,
    sameSite: 'Strict' as const,
    path: '/api/auth',
    maxAge,
    secure: env.isProduction,
    domain: env.isProduction && env.COOKIE_DOMAIN ? env.COOKIE_DOMAIN : undefined,
  };
}

function getDevice(c: Context) {
  let ip = '127.0.0.1';
  try {
    const info = getConnInfo(c);
    if (info?.remote?.address) ip = info.remote.address;
  } catch {}
  return {
    ip,
    userAgent: (c.req.header('user-agent') ?? 'unknown').slice(0, 500),
  };
}

function getRefreshToken(c: Context, body: RequestRefreshDTO): string | undefined {
  return body.refreshToken ?? getCookie(c, env.REFRESH_COOKIE_NAME);
}

export async function loginHandler(c: Context) {
  const input = getValidated<RequestLoginDTO>(c, 'json');
  const data = await authService.login(input, getDevice(c));
  await logActivityFor(input.email, 'LOGIN', 'User logged in');
  setCookie(c, env.REFRESH_COOKIE_NAME, data.refreshToken, cookieOptions(data.refreshTokenExpiresIn));
  return sendSuccess(c, data);
}

export async function refreshHandler(c: Context) {
  const body = getValidated<RequestRefreshDTO>(c, 'json');
  const rawToken = getRefreshToken(c, body);
  const data = await authService.refresh(rawToken, getDevice(c));
  setCookie(c, env.REFRESH_COOKIE_NAME, data.refreshToken, cookieOptions(data.refreshTokenExpiresIn));
  return sendSuccess(c, data);
}

export async function logoutHandler(c: Context) {
  const body = getValidated<RequestRefreshDTO>(c, 'json');
  const rawToken = getRefreshToken(c, body);
  const email = await authService.logout(rawToken);
  if (email) await logActivityFor(email, 'LOGOUT', 'User logged out');
  deleteCookie(c, env.REFRESH_COOKIE_NAME, cookieOptions(0));
  return sendSuccess(c, { ok: true });
}

export async function meHandler(c: Context<HonoVars>) {
  const user = c.var.user;
  const data = await authService.me(user.id);
  return sendSuccess(c, data);
}
