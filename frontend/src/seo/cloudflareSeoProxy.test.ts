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

  test('limits function invocation to SEO asset and public content routes', () => {
    const routes = JSON.parse(readFileSync('public/_routes.json', 'utf8')) as {
      version: number;
      include: string[];
      exclude: string[];
    };

    expect(routes).toEqual({
      version: 1,
      include: [
        '/robots.txt',
        '/sitemap_index.xml',
        '/sitemap_pages.xml',
        '/sitemap_movies_*',
        '/sitemap_tv_*',
        '/sitemap_users_*',
        '/sitemap_reviews_*',
        '/',
        '/browse',
        '/movie/*',
        '/tv/*',
        '/people/*',
        '/media/*',
        '/reviews/*',
        '/user/*',
        '/u/*',
        '/about',
        '/contact',
        '/privacy',
        '/terms',
      ],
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
    expect(response.headers.get('cache-control')).toBe('public, max-age=3600, s-maxage=86400');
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
});
