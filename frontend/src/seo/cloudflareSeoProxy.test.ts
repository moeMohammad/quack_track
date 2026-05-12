import { readFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';
import { afterEach, describe, expect, test, vi } from 'vitest';

type PagesContext = {
  request: Request;
  env?: Record<string, string>;
  next: () => Promise<Response>;
};

type SeoProxyModule = {
  onRequest: (context: PagesContext) => Promise<Response>;
};

describe('Cloudflare Pages SEO proxy', () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  test('limits function invocation to robots and sitemap routes', () => {
    const routes = JSON.parse(readFileSync('public/_routes.json', 'utf8')) as {
      version: number;
      include: string[];
      exclude: string[];
    };

    expect(routes).toEqual({
      version: 1,
      include: ['/robots.txt', '/sitemap_index.xml', '/sitemap_movies_*', '/sitemap_tv_*', '/sitemap_users_*'],
      exclude: [],
    });
  });

  test('proxies root sitemap requests to the API XML endpoint', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);

      expect(request.url).toBe('https://api.quacktrack.tv/sitemap_movies_2.xml');

      return new Response('<urlset />', {
        headers: {
          'content-type': 'application/xml',
        },
      });
    });
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/sitemap_movies_2.xml'),
      next: async () => new Response('spa fallback'),
    });

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(response.headers.get('content-type')).toBe('application/xml');
    expect(await response.text()).toBe('<urlset />');
  });
});
