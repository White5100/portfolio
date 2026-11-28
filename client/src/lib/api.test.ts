import { afterEach, expect, test } from 'bun:test';
import { ApiError, api } from './api';

const originalFetch = globalThis.fetch;

afterEach(() => {
  globalThis.fetch = originalFetch;
});

test('api.health parses a healthy response', async () => {
  globalThis.fetch = async () =>
    new Response(
      JSON.stringify({ service: 'gateway', status: 'ok', version: 'test', commit: 'abc' }),
      { status: 200, headers: { 'Content-Type': 'application/json' } },
    );

  const health = await api.health();
  expect(health.status).toBe('ok');
  expect(health.commit).toBe('abc');
});

test('api surfaces the server error code and message', async () => {
  globalThis.fetch = async () =>
    new Response(
      JSON.stringify({ error: { code: 'store_failed', message: 'failed to persist scenario' } }),
      { status: 500, headers: { 'Content-Type': 'application/json' } },
    );

  try {
    await api.health();
    throw new Error('expected api.health to reject');
  } catch (error) {
    expect(error).toBeInstanceOf(ApiError);
    expect((error as ApiError).status).toBe(500);
    expect((error as ApiError).code).toBe('store_failed');
    expect((error as ApiError).message).toBe('failed to persist scenario');
  }
});
