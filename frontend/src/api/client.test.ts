import { beforeEach, describe, expect, test, vi } from 'vitest';
import { apiFetch, clearCsrfTokenForTests } from './client';

describe('apiFetch', () => {
  beforeEach(() => {
    clearCsrfTokenForTests();
    vi.stubEnv('VITE_API_BASE_URL', 'http://localhost:8080');
    vi.stubEnv('VITE_TEST_ENABLE_CSRF', 'true');
    global.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    }) as typeof fetch;
  });

  test('fetches and attaches csrf token for mutating backend requests', async () => {
    await apiFetch<{ ok: boolean }>('/api/feed', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ body: 'hi' }),
    });

    expect(fetch).toHaveBeenNthCalledWith(
      1,
      'http://localhost:8080/api/auth/csrf',
      expect.objectContaining({ credentials: 'include' }),
    );
    expect(fetch).toHaveBeenNthCalledWith(
      2,
      'http://localhost:8080/api/feed',
      expect.objectContaining({
        credentials: 'include',
        headers: expect.objectContaining({ 'X-XSRF-TOKEN': 'csrf-token' }),
      }),
    );
  });

  test('refreshes csrf token and retries once when the server rejects it', async () => {
    let csrfCalls = 0;
    let apiCalls = 0;
    global.fetch = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const url = String(input);
      if (url.endsWith('/api/auth/csrf')) {
        csrfCalls += 1;
        return new Response(
          JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: `csrf-token-${csrfCalls}` }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      }
      apiCalls += 1;
      const token = (init?.headers as Record<string, string>)['X-XSRF-TOKEN'];
      if (token !== 'csrf-token-2') {
        return new Response(JSON.stringify({ message: 'CSRF token is missing or invalid' }), {
          status: 403,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ ok: true }), {
        status: 200,
        headers: { 'Content-Type': 'application/json' },
      });
    }) as typeof fetch;

    const result = await apiFetch<{ ok: boolean }>('/api/feed', { method: 'POST' });

    expect(result).toEqual({ ok: true });
    expect(csrfCalls).toBe(2);
    expect(apiCalls).toBe(2);
  });

  test('surfaces csrf rejection after a single retry', async () => {
    global.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ message: 'CSRF token is missing or invalid' }), {
        status: 403,
        headers: { 'Content-Type': 'application/json' },
      });
    }) as typeof fetch;

    await expect(apiFetch('/api/feed', { method: 'POST' })).rejects.toMatchObject({
      message: 'CSRF token is missing or invalid',
      status: 403,
    });
    // csrf fetch + request, then one refresh + replay — no further retries.
    expect(fetch).toHaveBeenCalledTimes(4);
  });

  test('does not retry non-csrf 403 responses', async () => {
    global.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ message: 'Your account is restricted' }), {
        status: 403,
        headers: { 'Content-Type': 'application/json' },
      });
    }) as typeof fetch;

    await expect(apiFetch('/api/feed', { method: 'POST' })).rejects.toMatchObject({
      message: 'Your account is restricted',
      status: 403,
    });
    expect(fetch).toHaveBeenCalledTimes(2);
  });

  test('throws retry-aware error for rate limits', async () => {
    global.fetch = vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input);
      if (url.endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(JSON.stringify({ message: 'Too many requests' }), {
        status: 429,
        headers: { 'Content-Type': 'application/json', 'Retry-After': '30' },
      });
    }) as typeof fetch;

    await expect(apiFetch('/api/feed', { method: 'POST' })).rejects.toMatchObject({
      message: 'Too many requests',
      status: 429,
      retryAfter: 30,
    });
  });
});
