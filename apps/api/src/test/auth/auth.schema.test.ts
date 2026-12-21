import { describe, test, expect } from 'bun:test';
import { RequestLoginSchema, RequestRefreshSchema } from '../../modules/auth/auth.schema.js';

describe('RequestLoginSchema', () => {
  test('accepts valid credentials', () => {
    expect(RequestLoginSchema.safeParse({ email: 'user@example.com', password: 'any' }).success).toBe(true);
  });

  test('accepts weak password (min=1 — wrong-creds must not shadow 422)', () => {
    expect(RequestLoginSchema.safeParse({ email: 'user@example.com', password: 'a' }).success).toBe(true);
  });

  test('rejects empty password', () => {
    expect(RequestLoginSchema.safeParse({ email: 'user@example.com', password: '' }).success).toBe(false);
  });

  test('rejects invalid email', () => {
    expect(RequestLoginSchema.safeParse({ email: 'bad', password: 'any' }).success).toBe(false);
  });
});

describe('RequestRefreshSchema', () => {
  test('accepts empty object (cookie-based)', () => {
    expect(RequestRefreshSchema.safeParse({}).success).toBe(true);
  });

  test('accepts with refreshToken in body', () => {
    expect(RequestRefreshSchema.safeParse({ refreshToken: 'v3.local.xxx' }).success).toBe(true);
  });

  test('rejects empty string refreshToken', () => {
    expect(RequestRefreshSchema.safeParse({ refreshToken: '' }).success).toBe(false);
  });
});
