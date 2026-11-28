import { afterEach, expect, test } from 'bun:test';
import { ApiError, api, apiConfig } from './api';

const originalFetch = globalThis.fetch;
const originalTimeout = apiConfig.timeoutMs;

afterEach(() => {
  apiConfig.timeoutMs = originalTimeout;
  globalThis.fetch = originalFetch;
});

/** A fetch that never resolves until its request signal is aborted. */
function hungFetch(): typeof fetch {
  return ((_input: RequestInfo | URL, init?: RequestInit) =>
    new Promise<Response>((_resolve, reject) => {
      const signal = init?.signal;
      if (!signal) {
        reject(new Error('request signal is missing'));
        return;
      }
      if (signal.aborted) {
        reject(signal.reason);
        return;
      }
      signal.addEventListener('abort', () => reject(signal.reason), { once: true });
    })) as typeof fetch;
}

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

test('api aborts a hung request after the timeout', async () => {
  apiConfig.timeoutMs = 20;
  globalThis.fetch = hungFetch();

  await expect(api.health()).rejects.toMatchObject({ name: 'TimeoutError' });
});

test('api still forwards an external abort signal', async () => {
  let seen: AbortSignal | null = null;
  globalThis.fetch = ((_input: RequestInfo | URL, init?: RequestInit) => {
    seen = init?.signal ?? null;
    return new Promise<Response>((_resolve, reject) => {
      seen?.addEventListener('abort', () => reject(seen?.reason), { once: true });
    });
  }) as typeof fetch;

  const controller = new AbortController();
  const pending = api.state('scn_test', undefined, controller.signal);
  controller.abort(new DOMException('polling cancelled', 'AbortError'));

  await expect(pending).rejects.toMatchObject({ name: 'AbortError' });
  expect(seen?.aborted).toBe(true);
});
