import { describe, test, expect } from 'bun:test';
import app from '../../app.js';
import prisma from '../../config/prisma.js';
import { hashPassword } from '../../lib/password.js';

const BASE = '/api/auth';
const PASSWORD = 'Password1!';

async function post(path: string, body: unknown, headers: Record<string, string> = {}) {
  return app.request(`${BASE}${path}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...headers },
    body: JSON.stringify(body),
  });
}

async function get(path: string, token: string) {
  return app.request(`${BASE}${path}`, {
    method: 'GET',
    headers: { Authorization: `Bearer ${token}` },
  });
}

/** Register endpoint is gone — seed accounts directly. */
async function createAccount(email: string) {
  const staff = await prisma.role.findUnique({ where: { slug: 'staff' } });
  if (!staff) throw new Error('STAFF role not found — check src/test/setup.ts');
  const acc = await prisma.account.create({
    data: {
      email,
      password: await hashPassword(PASSWORD),
      status: 'ACTIVE',
      role_id: staff.id,
    },
  });
  await prisma.user.create({
    data: { account_id: acc.id, first_name: 'Route' },
  });
  return acc;
}

// ── POST /register (removed) ──────────────────────────────────────────
describe('POST /api/auth/register', () => {
  test('404 — endpoint removed (internal app, accounts are created via Management User)', async () => {
    const res = await post('/register', {
      email: 'gone@example.com',
      password: PASSWORD,
      first_name: 'Gone',
    });
    expect(res.status).toBe(404);
  });
});

// ── POST /login ───────────────────────────────────────────────────────
describe('POST /api/auth/login', () => {
  test('200 with tokens and Set-Cookie header', async () => {
    await createAccount('login-r@example.com');
    const res = await post('/login', { email: 'login-r@example.com', password: PASSWORD });
    expect(res.status).toBe(200);
    const body = await res.json();
    expect(body.data.accessToken).toMatch(/^v3\.local\./);
    expect(body.data.refreshToken).toMatch(/^v3\.local\./);

    const cookie = res.headers.get('set-cookie') ?? '';
    expect(cookie).toContain('REFRESH-TOKEN=');
    expect(cookie.toLowerCase()).toContain('httponly');
    expect(cookie.toLowerCase()).toContain('samesite=strict');
  });

  test('rejects a form-style request instead of accepting cross-site login input', async () => {
    const res = await app.request(`${BASE}/login`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
      body: 'email=login-r@example.com&password=Password1%21',
    });
    expect(res.status).toBe(422);
  });

  test('bounds an oversized User-Agent before persistence', async () => {
    await createAccount('login-ua@example.com');
    const res = await post(
      '/login',
      { email: 'login-ua@example.com', password: PASSWORD },
      { 'User-Agent': 'u'.repeat(600) },
    );
    expect(res.status).toBe(200);

    const account = await prisma.account.findUnique({ where: { email: 'login-ua@example.com' } });
    const token = await prisma.refreshToken.findFirst({ where: { account_id: account?.id } });
    expect(token?.user_agent).toHaveLength(500);
  });

  test('401 on wrong password', async () => {
    await createAccount('login-w@example.com');
    const res = await post('/login', { email: 'login-w@example.com', password: 'WrongPass2@' });
    expect(res.status).toBe(401);
  });

  test('422 on missing body fields', async () => {
    const res = await post('/login', {});
    expect(res.status).toBe(422);
  });
});

// ── POST /refresh ─────────────────────────────────────────────────────
describe('POST /api/auth/refresh', () => {
  test('200 with new token pair', async () => {
    await createAccount('ref-r@example.com');
    const loginRes = await post('/login', { email: 'ref-r@example.com', password: PASSWORD });
    const loginBody = await loginRes.json();
    const { refreshToken } = loginBody.data;

    const res = await post('/refresh', { refreshToken });
    expect(res.status).toBe(200);
    const body = await res.json();
    expect(body.data.accessToken).toMatch(/^v3\.local\./);
    expect(body.data.refreshToken).not.toBe(refreshToken);
  });

  test('200 answers the account id of the refresh cookie account (s04-F1)', async () => {
    const first = await createAccount('ref-id-a@example.com');
    const second = await createAccount('ref-id-b@example.com');

    for (const [account, email] of [[first, 'ref-id-a@example.com'], [second, 'ref-id-b@example.com']] as const) {
      const loginRes = await post('/login', { email, password: PASSWORD });
      const { refreshToken } = (await loginRes.json()).data;

      const res = await post('/refresh', {}, { Cookie: `REFRESH-TOKEN=${refreshToken}` });
      expect(res.status).toBe(200);
      const body = await res.json();
      expect(body.data.accountId).toBe(account.id);
    }
  });

  test('401 without token in body or cookie', async () => {
    const res = await post('/refresh', {});
    expect(res.status).toBe(401);
    const body = await res.json();
    expect(body.error).toBe('UnauthorizedError');
  });
});

// ── POST /logout ──────────────────────────────────────────────────────
describe('POST /api/auth/logout', () => {
  test('200 ok and clears cookie', async () => {
    await createAccount('lo-r@example.com');
    const loginRes = await post('/login', { email: 'lo-r@example.com', password: PASSWORD });
    const { refreshToken } = (await loginRes.json()).data;

    const res = await post('/logout', { refreshToken });
    expect(res.status).toBe(200);
    expect((await res.json()).data.ok).toBe(true);

    // Token should be revoked — refresh should now fail
    const retryRes = await post('/refresh', { refreshToken });
    expect(retryRes.status).toBe(401);
  });

  test('200 idempotent — no token provided', async () => {
    const res = await post('/logout', {});
    expect(res.status).toBe(200);
  });
});

// ── GET /me ───────────────────────────────────────────────────────────
describe('GET /api/auth/me', () => {
  test('200 with account data', async () => {
    await createAccount('me-r@example.com');
    const loginRes = await post('/login', { email: 'me-r@example.com', password: PASSWORD });
    const { accessToken } = (await loginRes.json()).data;

    const res = await get('/me', accessToken);
    expect(res.status).toBe(200);
    const body = await res.json();
    expect(body.data.account.email).toBe('me-r@example.com');
    expect(body.data.account.position).toMatchObject({ name: expect.any(String), slug: 'staff' });
    expect(body.data.account.division).toMatchObject({ name: expect.any(String), slug: expect.any(String) });
  });

  test('401 without Authorization header', async () => {
    const res = await app.request(`${BASE}/me`, { method: 'GET' });
    expect(res.status).toBe(401);
    const body = await res.json();
    expect(body.error).toBe('UnauthorizedError');
  });

  test('401 with invalid token', async () => {
    const res = await get('/me', 'v3.local.invalid');
    expect(res.status).toBe(401);
  });
});

// ── GET /me: no feature flags ─────────────────────────────────────────
describe('GET /api/auth/me — features', () => {
  test('the response carries no ERP feature flag', async () => {
    await createAccount('me-features@example.com');
    const loginRes = await post('/login', { email: 'me-features@example.com', password: PASSWORD });
    const token = (await loginRes.json()).data.accessToken;
    const body = await (await get('/me', token)).json();
    expect(body.data.account.features).toBeUndefined();
  });
});
