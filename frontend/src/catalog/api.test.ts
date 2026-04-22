import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

describe('apiFetch', () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.resetModules();
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        content: [],
        page: 1,
        totalPages: 1,
        totalElements: 0,
        size: 20,
        last: true,
      }),
    }) as unknown as typeof fetch;
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.unstubAllEnvs();
  });

  it('includes credentials for cookie-backed auth', async () => {
    vi.stubEnv('VITE_API_BASE_URL', 'http://localhost:8080/');
    const api = await import('./api');

    await api.getTrendingMedia();

    expect(globalThis.fetch).toHaveBeenCalledWith(
      'http://localhost:8080/api/media/trending?type=all&window=week&page=1',
      expect.objectContaining({
        credentials: 'include',
      })
    );
  });
});
