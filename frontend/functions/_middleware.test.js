import { afterEach, describe, expect, test, vi } from 'vitest';
import { handlePagesRequest } from './_middleware.js';

const env = {
  API_BASE_URL: 'https://api.quacktrack.tv',
  VITE_PUBLIC_SITE_URL: 'https://quacktrack.tv',
  SEO_CACHE_SECONDS: '300',
};

const payload = {
  title: 'Fight Club - Cast, Reviews & Watchlist | QuackTrack',
  description: 'Track Fight Club on QuackTrack.',
  canonicalPath: '/movie/550-fight-club',
  redirectPath: '/movie/550-fight-club',
  robots: 'index,follow',
  imageUrl: null,
  structuredData: [],
  snapshot: {
    kind: 'media',
    eyebrow: 'Movie',
    title: 'Fight Club',
    summary: 'Track Fight Club on QuackTrack.',
    imageUrl: null,
    imageAlt: null,
    facts: [],
    links: [],
  },
};

function pagesContext(response = new Response('<!doctype html><title>QuackTrack</title><div id="root"></div>', {
  headers: { 'content-type': 'text/html; charset=utf-8' },
})) {
  return {
    next: vi.fn().mockResolvedValue(response),
    waitUntil: vi.fn(),
  };
}

describe('Pages SEO middleware', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('lets ordinary browser requests use the Pages asset directly', async () => {
    const context = pagesContext();
    vi.stubGlobal('fetch', vi.fn());

    const response = await handlePagesRequest(
      new Request('https://quacktrack.tv/movie/550-fight-club', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 Chrome/124 Safari/537.36',
        },
      }),
      env,
      context,
    );

    expect(context.next).toHaveBeenCalledOnce();
    expect(fetch).not.toHaveBeenCalled();
    expect(response.headers.get('content-type')).toContain('text/html');
  });

  test('redirects legacy public media routes before the app loads', async () => {
    vi.stubGlobal('caches', {
      default: {
        match: vi.fn().mockResolvedValue(undefined),
        put: vi.fn(),
      },
    });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json(payload)));
    const context = pagesContext();

    const response = await handlePagesRequest(
      new Request('https://quacktrack-frontend.pages.dev/media/movie/550', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 Chrome/124 Safari/537.36',
        },
      }),
      env,
      context,
    );

    expect(response.status).toBe(301);
    expect(response.headers.get('location')).toBe('https://quacktrack.tv/movie/550-fight-club');
    expect(response.headers.get('x-quacktrack-seo')).toBe('canonical-redirect');
    expect(context.next).not.toHaveBeenCalled();
  });

  test('falls back to Pages when the SEO API has no payload', async () => {
    vi.stubGlobal('caches', {
      default: {
        match: vi.fn().mockResolvedValue(undefined),
        put: vi.fn(),
      },
    });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('Not found', { status: 404 })));
    const context = pagesContext();

    await handlePagesRequest(
      new Request('https://quacktrack.tv/people/287', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Googlebot',
        },
      }),
      env,
      context,
    );

    expect(context.next).toHaveBeenCalledOnce();
  });

  test('proxies robots.txt from the API domain', async () => {
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(new Response('User-agent: *', {
      headers: { 'content-type': 'text/plain' },
    })));
    const context = pagesContext();

    const response = await handlePagesRequest(
      new Request('https://quacktrack.tv/robots.txt'),
      env,
      context,
    );

    expect(fetch).toHaveBeenCalledWith(new URL('https://api.quacktrack.tv/robots.txt'), {
      headers: {
        accept: 'text/plain,*/*',
      },
    });
    expect(response.headers.get('x-quacktrack-seo')).toBe('document-proxy');
    expect(await response.text()).toBe('User-agent: *');
    expect(context.next).not.toHaveBeenCalled();
  });
});
