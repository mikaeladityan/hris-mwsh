import { describe, test, expect } from 'bun:test';
import { hashPassword, verifyPassword } from './password.js';

describe('hashPassword', () => {
  test('returns argon2id hash string', async () => {
    const hash = await hashPassword('Password1!');
    expect(hash).toMatch(/^\$argon2id\$/);
  });

  test('produces unique salt per call', async () => {
    const h1 = await hashPassword('Password1!');
    const h2 = await hashPassword('Password1!');
    expect(h1).not.toBe(h2);
  });
});

describe('verifyPassword', () => {
  test('returns true for correct password', async () => {
    const hash = await hashPassword('Password1!');
    expect(await verifyPassword(hash, 'Password1!')).toBe(true);
  });

  test('returns false for wrong password', async () => {
    const hash = await hashPassword('Password1!');
    expect(await verifyPassword(hash, 'WrongPass2@')).toBe(false);
  });
});
