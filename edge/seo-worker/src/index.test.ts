import { afterEach, describe, expect, test, vi } from 'vitest';
import { handleRequest } from './index';
import type { SeoRenderPayload } from './seo';

const payload: SeoRenderPayload = {
  title: 'The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack',
  description: 'Track The Quiet Hour on QuackTrack.',
  canonicalPath: '/movie/101-the-quiet-hour',
  redirectPath: '/movie/101-the-quiet-hour',
  robots: 'index,follow',
  imageUrl: null,
  structuredData: [],
  snapshot: {
    kind: 'media',
    eyebrow: 'Movie',
    title: 'The Quiet Hour',
    summary: 'Track The Quiet Hour on QuackTrack.',
    imageUrl: null,
    imageAlt: null,
    facts: [],
    links: [],
  },
};

describe('SEO Worker request handling', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('returns a permanent redirect when the SEO API marks the path as legacy', async () => {
    vi.stubGlobal('caches', {
      default: {
        match: vi.fn().mockResolvedValue(undefined),
        put: vi.fn(),
      },
    });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json(payload)));

    const response = await handleRequest(
      new Request('https://quacktrack.test/media/movie/101', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Googlebot',
        },
      }),
      {
        API_BASE_URL: 'http://localhost:8080',
        ORIGIN_BASE_URL: 'http://localhost:5173',
        SEO_CACHE_SECONDS: '300',
      },
      {
        waitUntil: vi.fn(),
        passThroughOnException: vi.fn(),
      } as unknown as ExecutionContext,
    );

    expect(response.status).toBe(301);
    expect(response.headers.get('location')).toBe('https://quacktrack.test/movie/101-the-quiet-hour');
  });

  test('redirects legacy HTML routes for ordinary browsers too', async () => {
    vi.stubGlobal('caches', {
      default: {
        match: vi.fn().mockResolvedValue(undefined),
        put: vi.fn(),
      },
    });
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue(Response.json(payload)));

    const response = await handleRequest(
      new Request('https://quacktrack.test/media/movie/101', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 Chrome/124 Safari/537.36',
        },
      }),
      {
        API_BASE_URL: 'http://localhost:8080',
        ORIGIN_BASE_URL: 'http://localhost:5173',
        SEO_CACHE_SECONDS: '300',
      },
      {
        waitUntil: vi.fn(),
        passThroughOnException: vi.fn(),
      } as unknown as ExecutionContext,
    );

    expect(response.status).toBe(301);
    expect(response.headers.get('location')).toBe('https://quacktrack.test/movie/101-the-quiet-hour');
  });
});
