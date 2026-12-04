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

  test('runs the middleware on every page but not on static assets', () => {
    const routes = JSON.parse(readFileSync('public/_routes.json', 'utf8')) as unknown;

    expect(routes).toEqual({
      version: 1,
      include: ['/*'],
      exclude: ['/assets/*', '/favicon.ico', '/favicon.svg', '/icons.svg'],
    });
  });

  describe('security headers', () => {
    const loadMiddleware = async () =>
      await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const spaResponse = () => new Response('<!doctype html>', { headers: { 'content-type': 'text/html; charset=utf-8' } });
    const requestPage = async (path: string) => {
      const { onRequest } = await loadMiddleware();
      return onRequest({ request: new Request(`https://quacktrack.tv${path}`), next: async () => spaResponse() });
    };

    test('protects app pages that crawlers never see', async () => {
      const response = await requestPage('/login');

      expect(await response.text()).toBe('<!doctype html>');
      expect(response.headers.get('strict-transport-security')).toBe('max-age=2592000; includeSubDomains');
      expect(response.headers.get('x-frame-options')).toBe('DENY');
      expect(response.headers.get('x-content-type-options')).toBe('nosniff');
      expect(response.headers.get('content-security-policy')).toContain("frame-ancestors 'none'");
    });

    test('does not enforce script rules that would block Cloudflare bot detection', async () => {
      const response = await requestPage('/browse');
      const enforced = response.headers.get('content-security-policy') ?? '';

      expect(enforced).not.toContain('script-src');
      expect(enforced).not.toContain('default-src');
      expect(response.headers.get('content-security-policy-report-only')).toContain("script-src 'self' 'nonce-");
    });

    test('reports against every third-party host the app loads from', async () => {
      const policy = (await requestPage('/browse')).headers.get('content-security-policy-report-only');

      for (const host of [
        'static.cloudflareinsights.com',
        'cloudflareinsights.com',
        'fonts.bunny.net',
        'cdn.jsdelivr.net',
        'image.tmdb.org',
        'cdn.quacktrack.tv',
        'api.quacktrack.tv',
        '*.r2.cloudflarestorage.com',
      ]) {
        expect(policy).toContain(`https://${host}`);
      }
    });

    test('uses a fresh nonce for every response', async () => {
      const nonceOf = async () => {
        const policy = (await requestPage('/browse')).headers.get('content-security-policy-report-only') ?? '';
        return /'nonce-([^']+)'/.exec(policy)?.[1];
      };

      const [first, second] = [await nonceOf(), await nonceOf()];

      expect(first).toMatch(/^[A-Za-z0-9+/]{22}==$/);
      expect(first).not.toBe(second);
    });

    test('keeps the 404 status for unknown media pages', async () => {
      const response = await requestPage('/movie/not-a-real-title');

      expect(response.status).toBe(404);
      expect(response.headers.get('x-robots-tag')).toBe('noindex');
      expect(response.headers.get('x-frame-options')).toBe('DENY');
    });

    test('leaves non-HTML responses alone', async () => {
      const { onRequest } = await loadMiddleware();
      const response = await onRequest({
        request: new Request('https://quacktrack.tv/some-file.txt'),
        next: async () => new Response('plain text', { headers: { 'content-type': 'text/plain' } }),
      });

      expect(response.headers.get('content-security-policy')).toBeNull();
      expect(response.headers.get('strict-transport-security')).toBeNull();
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

  test('proxies static pages sitemap requests to the API XML endpoint', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);

      expect(request.url).toBe('https://api.quacktrack.tv/sitemap_pages.xml');

      return new Response('<urlset />', {
        headers: {
          'content-type': 'application/xml',
        },
      });
    });
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/sitemap_pages.xml'),
      next: async () => new Response('spa fallback'),
    });

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(response.headers.get('content-type')).toBe('application/xml');
    expect(await response.text()).toBe('<urlset />');
  });

  test('lets regular browser requests for SEO pages use the SPA fallback', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/movie/514999-murder-mystery', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0',
        },
      }),
      next: async () => new Response('spa fallback'),
    });

    expect(fetchMock).not.toHaveBeenCalled();
    expect(await response.text()).toBe('spa fallback');
  });

  test('renders static SEO HTML for crawler requests to public routes', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      void input;
      return Response.json({
        title: 'Murder Mystery (2019) - Cast, Reviews & Watchlist | QuackTrack',
        description: 'A New York City cop and his wife solve a baffling murder aboard a yacht.',
        canonicalPath: '/movie/514999-murder-mystery',
        redirectPath: null,
        robots: 'index,follow',
        imageUrl: 'https://image.tmdb.org/t/p/w500/poster.jpg',
        structuredData: [
          {
            '@context': 'https://schema.org',
            '@type': 'Movie',
            name: 'Murder Mystery',
            url: '/movie/514999-murder-mystery',
          },
        ],
        snapshot: {
          eyebrow: 'Movie',
          title: 'Murder Mystery',
          summary: 'A New York City cop and his wife solve a baffling murder aboard a yacht.',
          imageUrl: 'https://image.tmdb.org/t/p/w500/poster.jpg',
          imageAlt: 'Murder Mystery Movie Poster',
          facts: ['Movie', 'Released', 'PG-13'],
          links: [{ label: 'Adam Sandler as Nick Spitz', href: '/people/19292' }],
        },
      });
    });
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/movie/514999-murder-mystery', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)',
        },
      }),
      next: async () => new Response('spa fallback'),
    });
    const html = await response.text();

    expect(fetchMock).toHaveBeenCalledOnce();
    const rawSeoRequest = fetchMock.mock.calls[0][0];
    const seoRequest = rawSeoRequest instanceof Request ? rawSeoRequest : new Request(rawSeoRequest);
    expect(seoRequest.url).toBe('https://api.quacktrack.tv/api/seo/render?path=%2Fmovie%2F514999-murder-mystery');
    expect(seoRequest.headers.get('accept')).toBe('application/json');
    expect(seoRequest.headers.get('user-agent')).toContain('Googlebot');
    expect(response.headers.get('content-type')).toContain('text/html');
    expect(response.headers.get('cache-control')).toBe('public, max-age=3600, s-maxage=86400, stale-while-revalidate=86400');
    expect(response.headers.get('vary')).toBe('Accept, User-Agent');
    expect(html).toContain('<title>Murder Mystery (2019) - Cast, Reviews &amp; Watchlist | QuackTrack</title>');
    expect(html).toContain('<meta name="description" content="A New York City cop and his wife solve a baffling murder aboard a yacht.">');
    expect(html).toContain('<link rel="canonical" href="https://quacktrack.tv/movie/514999-murder-mystery">');
    expect(html).toContain('<script type="application/ld+json">');
    expect(html).toContain('"url":"https://quacktrack.tv/movie/514999-murder-mystery"');
    expect(html).toContain('Adam Sandler as Nick Spitz');
    expect(html).not.toContain('spa fallback');
  });

  test('returns 404 with the SPA fallback for malformed media ids', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    for (const path of ['/movie/null', '/tv/null', '/movie/undefined', '/tv/null/season/1']) {
      const response = await onRequest({
        request: new Request(`https://quacktrack.tv${path}`, {
          headers: {
            accept: 'text/html',
            'user-agent':
              'Mozilla/5.0 (compatible; meta-externalagent/1.1 (+https://developers.facebook.com/docs/sharing/webmasters/crawler))',
          },
        }),
        next: async () => new Response('spa fallback'),
      });

      expect(response.status).toBe(404);
      expect(response.headers.get('x-robots-tag')).toBe('noindex');
      expect(await response.text()).toBe('spa fallback');
    }
    expect(fetchMock).not.toHaveBeenCalled();
  });

  test('keeps serving valid media ids without a slug suffix', async () => {
    const fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/movie/514999', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0',
        },
      }),
      next: async () => new Response('spa fallback'),
    });

    expect(response.status).toBe(200);
    expect(await response.text()).toBe('spa fallback');
  });

  test('renders static SEO HTML for crawler requests to /browse', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      expect(request.url).toBe('https://api.quacktrack.tv/api/seo/render?path=%2Fbrowse');
      return Response.json({
        title: 'Browse Movies, TV Shows & Specials | QuackTrack',
        description: 'Track, review, and organize everything you watch with QuackTrack.',
        canonicalPath: '/browse',
        redirectPath: null,
        robots: 'index,follow',
        imageUrl: null,
        structuredData: [],
        snapshot: {
          eyebrow: 'Browse',
          title: 'Browse Movies, TV Shows & Specials',
          summary: 'Track, review, and organize everything you watch with QuackTrack.',
          imageUrl: null,
          imageAlt: null,
          facts: ['QuackTrack'],
          links: [],
        },
      });
    });
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/browse', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)',
        },
      }),
      next: async () => new Response('spa fallback'),
    });

    expect(response.status).toBe(200);
    expect(fetchMock).toHaveBeenCalledOnce();
    const html = await response.text();
    expect(html).toContain('Browse Movies, TV Shows &amp; Specials');
  });

  test('proxies review sitemap requests to the API XML endpoint', async () => {
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      expect(request.url).toBe('https://api.quacktrack.tv/sitemap_reviews_1.xml');
      return new Response('<urlset />', { headers: { 'content-type': 'application/xml; charset=utf-8' } });
    });
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/sitemap_reviews_1.xml'),
      next: async () => new Response('spa fallback'),
    });

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(await response.text()).toBe('<urlset />');
  });

  test('renders snapshot sections and community reviews as crawlable HTML', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({
      title: 'QuackTrack | Track Movies, TV Shows & Discover What to Watch',
      description: 'Track movies and TV shows.',
      canonicalPath: '/',
      redirectPath: null,
      robots: 'index,follow',
      imageUrl: null,
      structuredData: [],
      snapshot: {
        type: 'website',
        title: 'QuackTrack',
        description: 'Track movies and TV shows.',
        facts: [],
        links: [],
        sections: [
          { heading: 'Track everything you watch', paragraphs: ['Log films <and> shows.'] },
          { heading: 'Popular movies on QuackTrack', links: [{ label: 'Fight Club', href: '/movie/550-fight-club' }] },
          { heading: 'Empty section', paragraphs: [], links: [] },
        ],
        reviewsHeading: 'Latest community reviews',
        reviews: [
          {
            author: 'duckfan',
            subject: 'Fight Club',
            body: 'First rule: <script>alert(1)</script>',
            sentiment: 'Good',
            date: 'September 1, 2026',
            href: '/reviews/55555555-5555-5555-5555-555555555555',
          },
          { author: 'brief', body: 'Loved it.' },
        ],
      },
    })));

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)',
        },
      }),
      next: async () => new Response('spa fallback'),
    });
    const html = await response.text();

    expect(html).toContain('<link rel="icon" href="https://quacktrack.tv/assets/favicon.ico" sizes="48x48">');
    expect(html).toContain('<link rel="icon" type="image/png" sizes="48x48" href="https://quacktrack.tv/assets/favicon-48x48.png">');
    expect(html).toContain('<link rel="icon" type="image/png" sizes="96x96" href="https://quacktrack.tv/assets/favicon-96x96.png">');
    expect(html).toContain('<link rel="icon" type="image/png" sizes="192x192" href="https://quacktrack.tv/assets/pwa/icon-192.png">');
    expect(html).toContain('<link rel="icon" type="image/svg+xml" href="https://quacktrack.tv/assets/favicon.svg">');
    expect(html).toContain('<link rel="apple-touch-icon" sizes="180x180" href="https://quacktrack.tv/assets/pwa/apple-touch-icon.png">');
    expect(html).not.toContain('href="https://quacktrack.tv/favicon.svg"');
    expect(html).toContain('<meta property="og:type" content="website">');
    expect(html).toContain('<section><h2>Track everything you watch</h2><p>Log films &lt;and&gt; shows.</p></section>');
    expect(html).toContain('<h2>Popular movies on QuackTrack</h2><ul><li><a href="https://quacktrack.tv/movie/550-fight-club">Fight Club</a></li></ul>');
    expect(html).not.toContain('Empty section');
    expect(html).toContain('<h2>Latest community reviews</h2>');
    expect(html).toContain('duckfan on Fight Club · Good · September 1, 2026');
    expect(html).toContain('First rule: &lt;script&gt;alert(1)&lt;/script&gt;');
    expect(html).not.toContain('<script>alert(1)</script>');
    expect(html).toContain('<a href="https://quacktrack.tv/reviews/55555555-5555-5555-5555-555555555555">Read the full review</a>');
    expect(html.match(/Read the full review/g)).toHaveLength(1);
  });

  test('redirects crawler requests when the SEO payload has a canonical redirect path', async () => {
    vi.stubGlobal('fetch', vi.fn(async () => Response.json({
      title: 'The Quiet Hour (2024) - Cast, Reviews & Watchlist | QuackTrack',
      description: 'A precise mystery.',
      canonicalPath: '/movie/101-the-quiet-hour',
      redirectPath: '/movie/101-the-quiet-hour',
      robots: 'index,follow',
      imageUrl: null,
      structuredData: [],
      snapshot: null,
    })));

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/media/movie/101', {
        headers: {
          accept: 'text/html',
          'user-agent': 'Google-InspectionTool/1.0',
        },
      }),
      next: async () => new Response('spa fallback'),
    });

    expect(response.status).toBe(301);
    expect(response.headers.get('location')).toBe('https://quacktrack.tv/movie/101-the-quiet-hour');
  });

  test('proxies /sitemap.xml and collection sitemaps to the API XML endpoint', async () => {
    const requestedUrls: string[] = [];
    vi.stubGlobal('fetch', vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      requestedUrls.push(request.url);
      return new Response('<urlset />', { headers: { 'content-type': 'application/xml; charset=utf-8' } });
    }));

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    for (const path of ['/sitemap.xml', '/sitemap_collections_1.xml']) {
      const response = await onRequest({
        request: new Request(`https://quacktrack.tv${path}`),
        next: async () => new Response('spa fallback'),
      });
      expect(response.status).toBe(200);
      expect(await response.text()).toBe('<urlset />');
    }

    expect(requestedUrls).toEqual([
      'https://api.quacktrack.tv/sitemap.xml',
      'https://api.quacktrack.tv/sitemap_collections_1.xml',
    ]);
  });

  test('301-redirects non-root trailing slashes while preserving query params', async () => {
    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/browse/?ref=nav'),
      next: async () => new Response('spa fallback', { headers: { 'content-type': 'text/html' } }),
    });

    expect(response.status).toBe(301);
    expect(response.headers.get('location')).toBe('https://quacktrack.tv/browse?ref=nav');
  });

  test('returns HTTP 404 with noindex for unknown HTML routes to prevent soft 404s', async () => {
    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const response = await onRequest({
      request: new Request('https://quacktrack.tv/definitely-not-a-route'),
      next: async () => new Response('<!doctype html>', { headers: { 'content-type': 'text/html; charset=utf-8' } }),
    });

    expect(response.status).toBe(404);
    expect(response.headers.get('x-robots-tag')).toBe('noindex');
  });

  test('marks auth, settings, and admin HTML routes as noindex, nofollow', async () => {
    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    for (const path of ['/login', '/signup', '/settings/account', '/admin/users']) {
      const response = await onRequest({
        request: new Request(`https://quacktrack.tv${path}`),
        next: async () => new Response('<!doctype html>', { headers: { 'content-type': 'text/html; charset=utf-8' } }),
      });

      expect(response.status).toBe(200);
      expect(response.headers.get('x-robots-tag')).toBe('noindex, nofollow');
    }
  });

  test('serves crawler snapshots to Applebot, AI search bots, and social unfurlers with raster OG fallback', async () => {
    const fetchMock = vi.fn(async () => Response.json({
      title: 'Browse Movies & TV Shows | QuackTrack',
      description: 'Browse tracked titles.',
      canonicalPath: '/browse',
      redirectPath: null,
      robots: 'index,follow',
      imageUrl: null,
      structuredData: [],
      snapshot: { type: 'website', title: 'Browse Movies & TV Shows', description: 'Browse tracked titles.' },
    }));
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    for (const ua of [
      'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15 (Applebot/0.1)',
      'Mozilla/5.0 AppleWebKit/537.36 (KHTML, like Gecko; compatible; PerplexityBot/1.0)',
      'OAI-SearchBot/1.0',
      'Cardyb/1.0 (Bluesky)',
      'redditbot/1.0',
    ]) {
      const response = await onRequest({
        request: new Request('https://quacktrack.tv/browse', {
          headers: { accept: 'text/html', 'user-agent': ua },
        }),
        next: async () => new Response('spa fallback'),
      });
      const html = await response.text();
      expect(response.status).toBe(200);
      expect(html).toContain('<meta property="og:image" content="https://quacktrack.tv/assets/og-default.png">');
      expect(html).toContain('<meta property="og:image:width" content="1200">');
      expect(html).toContain('<nav aria-label="Primary">');
    }
    expect(fetchMock).toHaveBeenCalledTimes(5);
  });

  test('caches crawler snapshots in Cloudflare caches.default', async () => {
    const store = new Map<string, Response>();
    const cacheMock = {
      match: vi.fn(async (req: Request) => store.get(req.url)?.clone()),
      put: vi.fn(async (req: Request, res: Response) => {
        store.set(req.url, res.clone());
      }),
    };
    vi.stubGlobal('caches', { default: cacheMock });
    const fetchMock = vi.fn(async () => Response.json({
      title: 'About Us | QuackTrack',
      description: 'About QuackTrack.',
      canonicalPath: '/about',
      redirectPath: null,
      robots: 'index,follow',
      imageUrl: '/assets/og-default.png',
      structuredData: [],
      snapshot: { type: 'website', title: 'About QuackTrack', description: 'About QuackTrack.' },
    }));
    vi.stubGlobal('fetch', fetchMock);

    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;
    const makeReq = () => new Request('https://quacktrack.tv/about', {
      headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
    });

    const first = await onRequest({ request: makeReq(), next: async () => new Response('spa') });
    const second = await onRequest({ request: makeReq(), next: async () => new Response('spa') });

    expect(first.status).toBe(200);
    expect(second.status).toBe(200);
    expect(first.headers.get('vary')).toBe('Accept, User-Agent');
    expect(second.headers.get('vary')).toBe('Accept, User-Agent');
    expect(fetchMock).toHaveBeenCalledOnce();
    expect(cacheMock.put).toHaveBeenCalledOnce();
  });

  test('canonicalizes crawler query strings and caches sitemaps, 301 redirects, and 404s', async () => {
    const store = new Map<string, Response>();
    const cacheMock = {
      match: vi.fn(async (req: Request) => store.get(req.url)?.clone()),
      put: vi.fn(async (req: Request, res: Response) => {
        store.set(req.url, res.clone());
      }),
    };
    vi.stubGlobal('caches', { default: cacheMock });

    const requestedUrls: string[] = [];
    const fetchMock = vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      requestedUrls.push(request.url);
      if (request.url.endsWith('/sitemap.xml')) {
        return new Response('<sitemapindex />', { headers: { 'content-type': 'application/xml' } });
      }
      if (request.url.includes('path=%2Fmedia%2Fmovie%2F101')) {
        return Response.json({
          title: 'Redirected',
          description: '',
          canonicalPath: '/movie/101-the-quiet-hour',
          redirectPath: '/movie/101-the-quiet-hour',
          robots: 'index,follow',
          imageUrl: null,
          structuredData: [],
          snapshot: null,
        });
      }
      if (request.url.includes('path=%2Fuser%2Fmissing')) {
        return new Response('Not Found', { status: 404 });
      }
      return Response.json({
        title: 'User Reviews',
        description: 'Reviews page 2.',
        canonicalPath: '/user/duckfan/reviews',
        redirectPath: null,
        robots: 'noindex,follow',
        imageUrl: null,
        structuredData: [],
        snapshot: { type: 'website', title: 'User Reviews', description: 'Reviews page 2.' },
      });
    });
    vi.stubGlobal('fetch', fetchMock);

    const nextMock = vi.fn(async () => new Response('spa fallback'));
    const { onRequest } = await import(pathToFileURL(`${process.cwd()}/functions/_middleware.js`).href) as SeoProxyModule;

    // Sitemap strips tracking query params and caches 200 GET responses.
    const sm1 = await onRequest({ request: new Request('https://quacktrack.tv/sitemap.xml?utm_source=bot'), next: nextMock });
    const sm2 = await onRequest({ request: new Request('https://quacktrack.tv/sitemap.xml?ref=other'), next: nextMock });
    expect(sm1.status).toBe(200);
    expect(sm2.status).toBe(200);

    // Reviews pagination preserves ?page=2 while stripping tracking params.
    const rev1 = await onRequest({
      request: new Request('https://quacktrack.tv/user/duckfan/reviews?page=2&utm_campaign=x', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    const rev2 = await onRequest({
      request: new Request('https://quacktrack.tv/user/duckfan/reviews?page=2&fbclid=y', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    expect(rev1.status).toBe(200);
    expect(rev2.status).toBe(200);

    // 301 canonical redirects are cached at the edge.
    const redir1 = await onRequest({
      request: new Request('https://quacktrack.tv/media/movie/101?utm=1', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    const redir2 = await onRequest({
      request: new Request('https://quacktrack.tv/media/movie/101?utm=2', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    expect(redir1.status).toBe(301);
    expect(redir2.status).toBe(301);

    // Crawler 404s return minimal cached HTML without calling context.next().
    const nf1 = await onRequest({
      request: new Request('https://quacktrack.tv/user/missing', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    const nf2 = await onRequest({
      request: new Request('https://quacktrack.tv/user/missing', {
        headers: { accept: 'text/html', 'user-agent': 'Googlebot/2.1' },
      }),
      next: nextMock,
    });
    expect(nf1.status).toBe(404);
    expect(nf2.status).toBe(404);
    expect(nf1.headers.get('x-robots-tag')).toBe('noindex');
    expect(nextMock).not.toHaveBeenCalled();

    expect(requestedUrls).toEqual([
      'https://api.quacktrack.tv/sitemap.xml',
      'https://api.quacktrack.tv/api/seo/render?path=%2Fuser%2Fduckfan%2Freviews%3Fpage%3D2',
      'https://api.quacktrack.tv/api/seo/render?path=%2Fmedia%2Fmovie%2F101',
      'https://api.quacktrack.tv/api/seo/render?path=%2Fuser%2Fmissing',
    ]);
  });
});
