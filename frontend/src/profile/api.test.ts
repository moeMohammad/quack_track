import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

describe('profile media api', () => {
  const originalFetch = globalThis.fetch;

  beforeEach(() => {
    vi.resetModules();
    vi.stubEnv('VITE_TEST_ENABLE_CSRF', 'true');
  });

  afterEach(() => {
    globalThis.fetch = originalFetch;
    vi.unstubAllEnvs();
  });

  it('requests an authenticated upload target from the backend', async () => {
    vi.stubEnv('VITE_API_BASE_URL', 'http://localhost:8080/');
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      if (String(input).endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(
        JSON.stringify({
          objectKey: 'users/u/profile/avatar/file.webp',
          publicUrl: 'https://cdn.quacktrack.test/users/u/profile/avatar/file.webp',
          uploadUrl: 'https://upload.quacktrack.test/avatar',
          uploadHeaders: { 'Content-Type': 'image/webp' },
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    }) as unknown as typeof fetch;

    const api = await import('./api');

    await api.createProfileMediaUpload({
      slot: 'avatar',
      contentType: 'image/webp',
      fileSize: 120_000,
    });

    expect(globalThis.fetch).toHaveBeenNthCalledWith(
      2,
      'http://localhost:8080/api/profile-media/upload',
      expect.objectContaining({
        method: 'POST',
        credentials: 'include',
        headers: expect.objectContaining({
          Accept: 'application/json',
          'Content-Type': 'application/json',
        }),
      }),
    );
  });

  it('completes the upload through the authenticated backend endpoint', async () => {
    vi.stubEnv('VITE_API_BASE_URL', 'http://localhost:8080/');
    globalThis.fetch = vi.fn(async (input: RequestInfo | URL) => {
      if (String(input).endsWith('/api/auth/csrf')) {
        return new Response(JSON.stringify({ headerName: 'X-XSRF-TOKEN', token: 'csrf-token' }), {
          status: 200,
          headers: { 'Content-Type': 'application/json' },
        });
      }
      return new Response(
        JSON.stringify({
          id: 'user-1',
          email: 'duck@example.com',
          username: 'duckfan',
          bio: '',
          avatarUrl: 'https://cdn.quacktrack.test/users/u/profile/avatar/file.webp',
          bannerUrl: null,
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      );
    }) as unknown as typeof fetch;

    const api = await import('./api');

    await api.completeProfileMediaUpload({
      slot: 'avatar',
      objectKey: 'users/u/profile/avatar/file.webp',
    });

    expect(globalThis.fetch).toHaveBeenNthCalledWith(
      2,
      'http://localhost:8080/api/profile-media/complete',
      expect.objectContaining({
        method: 'POST',
        credentials: 'include',
      }),
    );
  });

  it('uploads the cropped file to the presigned R2 URL with the required headers', async () => {
    const blob = new Blob(['duck'], { type: 'image/webp' });
    globalThis.fetch = vi.fn().mockResolvedValue(new Response(null, { status: 200 })) as unknown as typeof fetch;

    const api = await import('./api');

    await api.uploadProfileMediaBlob('https://upload.quacktrack.test/avatar', blob, {
      'Content-Type': 'image/webp',
    });

    expect(globalThis.fetch).toHaveBeenCalledWith(
      'https://upload.quacktrack.test/avatar',
      expect.objectContaining({
        method: 'PUT',
        headers: {
          'Content-Type': 'image/webp',
        },
        body: blob,
      }),
    );
  });
});
