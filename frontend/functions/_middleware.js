const DEFAULT_SEO_BACKEND_ORIGIN = 'https://api.quacktrack.tv';
const DEFAULT_OG_IMAGE_PATH = '/assets/og-default.png';
const SEO_ASSET_PATH_PATTERN =
  /^\/(?:robots\.txt|sitemap\.xml|sitemap_(?:index|pages|movies_\d+|tv_\d+|users_\d+|reviews_\d+|collections_\d+)\.xml)$/;
const PUBLIC_SEO_PATH_PATTERN = /^\/(?:movie|tv|people|media|reviews|user|u)\/.+$/;
const STATIC_SEO_PATH_PATTERN = /^\/(?:browse|about|contact|privacy|terms)?\/?$/;
const NOINDEX_APP_PATH_PATTERN =
  /^\/(?:login|signup|forgot-password|reset-password|notifications|settings(?:\/.*)?|admin(?:\/.*)?|profile(?:\/.*)?|search)$/;
const KNOWN_SPA_ROUTE_PATTERNS = [
  /^\/$/,
  /^\/(?:browse|search|social|notifications|shows|movies|login|signup|forgot-password|reset-password|about|contact|privacy|terms)$/,
  /^\/settings\/account$/,
  /^\/admin(?:\/.*)?$/,
  /^\/profile(?:\/[^/]+)?$/,
  /^\/user\/[^/]+(?:\/(?:overview|shows|movies|collections|stats|social|reviews|followers|following))?$/,
  /^\/user\/[^/]+\/collection\/[^/]+$/,
  /^\/u\/[^/]+(?:\/[^/]+)?$/,
  /^\/u\/[^/]+\/collections\/[^/]+$/,
  /^\/posts\/[^/]+$/,
  /^\/reviews\/[^/]+$/,
  /^\/movie\/[^/]+$/,
  /^\/tv\/[^/]+(?:\/specials(?:\/episode\/[^/]+)?|\/season\/\d+\/episode\/[^/]+)?$/,
  /^\/media\/(?:movie|tv)\/\d+(?:\/seasons\/\d+\/episodes\/\d+)?$/,
  /^\/people\/[^/]+$/,
];
const PROXIED_REQUEST_HEADERS = ['accept', 'accept-language', 'if-modified-since', 'if-none-match', 'user-agent'];
const SEO_RENDER_REQUEST_HEADERS = ['accept-language', 'user-agent'];
const CRAWLER_USER_AGENT_PATTERN =
  /\b(?:googlebot|google-inspectiontool|googleother|bingbot|bingpreview|duckduckbot|applebot|baiduspider|yandexbot|slurp|oai-searchbot|chatgpt-user|perplexitybot|claudebot|claude-searchbot|facebookexternalhit|twitterbot|linkedinbot|slackbot|discordbot|whatsapp|telegrambot|pinterestbot|redditbot|bluesky|cardyb|mastodon|embedly|snapchat)\b/i;
const URL_FIELD_NAMES = new Set(['@id', 'href', 'image', 'logo', 'url']);
const MEDIA_PATH_PATTERN = /^\/(?:movie|tv)\/([^/]+)(?:\/|$)/;
const MEDIA_ID_SLUG_PATTERN = /^\d+(?:-.*)?$/;
const REVIEW_LIST_SEO_PATH_PATTERN = /^\/(?:user|u)\/[^/]+\/reviews$/;
const SNAPSHOT_CACHE_VERSION = 'v4';
const UPSTREAM_FETCH_TIMEOUT_MS = 8000;
const CRAWLER_NOT_FOUND_HTML =
  '<!doctype html><html lang="en"><head><meta charset="UTF-8"><title>Not Found | QuackTrack</title><meta name="robots" content="noindex"></head><body><main><h1>Page Not Found</h1></main></body></html>';

// These can't interfere with Cloudflare's challenges. The enforced policy must
// not gain script-src or default-src until the report-only policy below is
// proven clean on production: Bot Fight Mode injects an inline script on every
// page, and blocking it silently weakens bot detection. Preview deployments
// can't show this because the zone's bot products don't run on pages.dev.
const SECURITY_HEADERS = {
  'content-security-policy': "base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'",
  'permissions-policy': 'camera=(), microphone=(), geolocation=(), payment=(), usb=()',
  'referrer-policy': 'strict-origin-when-cross-origin',
  'strict-transport-security': 'max-age=2592000; includeSubDomains',
  'x-content-type-options': 'nosniff',
  'x-frame-options': 'DENY',
};

// Cloudflare reads the nonce from the response header and adds it to the scripts
// it injects, so it has to change per request and can't live in a _headers file.
function reportOnlyPolicy(nonce) {
  return [
    "default-src 'self'",
    `script-src 'self' 'nonce-${nonce}' https://static.cloudflareinsights.com`,
    "style-src 'self' 'unsafe-inline' https://fonts.bunny.net",
    // The Bunny stylesheet points its font files at jsDelivr.
    "font-src 'self' https://fonts.bunny.net https://cdn.jsdelivr.net",
    "img-src 'self' data: blob: https://image.tmdb.org https://cdn.quacktrack.tv",
    "connect-src 'self' https://api.quacktrack.tv https://*.r2.cloudflarestorage.com https://cloudflareinsights.com",
    "worker-src 'self' blob:",
  ].join('; ');
}

function createNonce() {
  return btoa(String.fromCharCode(...crypto.getRandomValues(new Uint8Array(16))));
}

function applySecurityHeaders(headers) {
  for (const [name, value] of Object.entries(SECURITY_HEADERS)) {
    headers.set(name, value);
  }
  headers.set('content-security-policy-report-only', reportOnlyPolicy(createNonce()));
}

function withSecurityHeaders(response) {
  if (!response.headers.get('content-type')?.includes('text/html')) {
    return response;
  }
  if (response.headers.has('content-security-policy-report-only')) {
    return response;
  }
  const secured = new Response(response.body, response);
  applySecurityHeaders(secured.headers);
  return secured;
}

export async function onRequest(context) {
  return withSecurityHeaders(await routeRequest(context));
}

async function routeRequest(context) {
  const url = new URL(context.request.url);

  if (SEO_ASSET_PATH_PATTERN.test(url.pathname)) {
    return proxySeoAsset(context, url);
  }

  if (
    (context.request.method === 'GET' || context.request.method === 'HEAD') &&
    url.pathname.length > 1 &&
    url.pathname.endsWith('/')
  ) {
    const cleanPath = url.pathname.replace(/\/+$/, '') || '/';
    return new Response(null, {
      status: 301,
      headers: {
        location: `${url.origin}${cleanPath}${url.search}`,
        'cache-control': 'public, max-age=3600',
      },
    });
  }

  const mediaPathMatch = MEDIA_PATH_PATTERN.exec(url.pathname);
  if (mediaPathMatch && !MEDIA_ID_SLUG_PATTERN.test(mediaPathMatch[1])) {
    return notFoundSpaFallback(context);
  }

  if (
    (PUBLIC_SEO_PATH_PATTERN.test(url.pathname) || STATIC_SEO_PATH_PATTERN.test(url.pathname)) &&
    shouldRenderCrawlerSnapshot(context.request)
  ) {
    return renderCrawlerSnapshot(context, url);
  }

  const response = await context.next();
  if (!response.headers.get('content-type')?.includes('text/html')) {
    return response;
  }

  if (!isKnownSpaRoute(url.pathname)) {
    return withNotFoundHtmlHeaders(response);
  }

  if (NOINDEX_APP_PATH_PATTERN.test(url.pathname)) {
    const headers = new Headers(response.headers);
    headers.set('x-robots-tag', 'noindex, nofollow');
    applySecurityHeaders(headers);
    return new Response(response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  }

  return response;
}

function isKnownSpaRoute(pathname) {
  return KNOWN_SPA_ROUTE_PATTERNS.some((pattern) => pattern.test(pathname));
}

function withNotFoundHtmlHeaders(response) {
  const headers = new Headers(response.headers);
  headers.set('x-robots-tag', 'noindex');
  if (headers.get('content-type')?.includes('text/html')) {
    applySecurityHeaders(headers);
  }
  return new Response(response.body, {
    status: 404,
    headers,
  });
}

async function notFoundSpaFallback(context) {
  const response = await context.next();
  return withNotFoundHtmlHeaders(response);
}

function fetchTimeoutSignal() {
  return typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function'
    ? AbortSignal.timeout(UPSTREAM_FETCH_TIMEOUT_MS)
    : undefined;
}

async function storeInCache(context, cache, cacheKey, response) {
  const putPromise = cache.put(cacheKey, response);
  if (typeof context.waitUntil === 'function') {
    context.waitUntil(putPromise);
  } else {
    await putPromise;
  }
}

async function proxySeoAsset(context, url) {
  if (context.request.method !== 'GET' && context.request.method !== 'HEAD') {
    return new Response('Method Not Allowed', {
      status: 405,
      headers: {
        allow: 'GET, HEAD',
      },
    });
  }

  const cache = globalThis.caches?.default;
  const cacheKey = cache
    ? new Request(`https://seo-asset.quacktrack.internal/${SNAPSHOT_CACHE_VERSION}${url.pathname}`, { method: 'GET' })
    : null;
  if (cache && cacheKey) {
    const cached = await cache.match(cacheKey);
    if (cached) {
      if (context.request.method === 'HEAD') {
        return new Response(null, { status: cached.status, headers: cached.headers });
      }
      return cached;
    }
  }

  const upstreamUrl = new URL(url.pathname, seoBackendOrigin(context.env));
  let upstreamResponse;
  try {
    upstreamResponse = await fetch(
      new Request(upstreamUrl, {
        method: context.request.method,
        headers: proxiedHeaders(context.request.headers),
      }),
      { signal: fetchTimeoutSignal() },
    );
  } catch {
    return new Response('SEO asset temporarily unavailable', {
      status: 503,
      headers: {
        'retry-after': '300',
        'cache-control': 'no-store',
      },
    });
  }

  if (cache && cacheKey && context.request.method === 'GET' && upstreamResponse.status === 200) {
    const response = new Response(upstreamResponse.body, upstreamResponse);
    const cacheCopy = response.clone();
    const cacheHeaders = new Headers(cacheCopy.headers);
    if (!cacheHeaders.has('cache-control')) {
      cacheHeaders.set('cache-control', 'public, max-age=300, s-maxage=3600, stale-while-revalidate=86400');
    }
    cacheHeaders.set('vary', 'Accept-Encoding');
    await storeInCache(
      context,
      cache,
      cacheKey,
      new Response(cacheCopy.body, { status: 200, headers: cacheHeaders }),
    );
    return response;
  }

  return new Response(upstreamResponse.body, upstreamResponse);
}

async function renderCrawlerSnapshot(context, url) {
  if (context.request.method !== 'GET' && context.request.method !== 'HEAD') {
    return new Response('Method Not Allowed', {
      status: 405,
      headers: {
        allow: 'GET, HEAD',
      },
    });
  }

  const canonicalPath = canonicalSnapshotPath(url);
  const cache = globalThis.caches?.default;
  const cacheKey = cache ? buildSnapshotCacheKey(canonicalPath) : null;
  if (cache && cacheKey) {
    const cached = await cache.match(cacheKey);
    if (cached) {
      const headers = new Headers(cached.headers);
      headers.set('vary', 'Accept, User-Agent');
      if (headers.get('content-type')?.includes('text/html')) {
        applySecurityHeaders(headers);
      }
      return new Response(context.request.method === 'HEAD' ? null : cached.body, {
        status: cached.status,
        headers,
      });
    }
  }

  const upstream = await fetchSeoPayload(context, canonicalPath);
  if (upstream.status === 'not-found') {
    const headers = new Headers({
      'content-type': 'text/html; charset=utf-8',
      'cache-control': 'public, max-age=60, s-maxage=300',
      'x-robots-tag': 'noindex',
      vary: 'Accept, User-Agent',
    });
    if (cache && cacheKey) {
      const cacheHeaders = new Headers(headers);
      cacheHeaders.set('vary', 'Accept-Encoding');
      await storeInCache(context, cache, cacheKey, new Response(CRAWLER_NOT_FOUND_HTML, { status: 404, headers: cacheHeaders }));
    }
    applySecurityHeaders(headers);
    return new Response(context.request.method === 'HEAD' ? null : CRAWLER_NOT_FOUND_HTML, {
      status: 404,
      headers,
    });
  }
  if (upstream.status === 'error') {
    return new Response('Snapshot temporarily unavailable', {
      status: 503,
      headers: {
        'retry-after': '300',
        'cache-control': 'no-store',
      },
    });
  }
  const payload = upstream.payload;

  if (payload.redirectPath) {
    const headers = new Headers({
      location: absoluteUrl(payload.redirectPath, url.origin),
      'cache-control': 'public, max-age=3600, s-maxage=86400',
      vary: 'Accept, User-Agent',
    });
    if (cache && cacheKey) {
      const cacheHeaders = new Headers(headers);
      cacheHeaders.set('vary', 'Accept-Encoding');
      await storeInCache(context, cache, cacheKey, new Response(null, { status: 301, headers: cacheHeaders }));
    }
    return new Response(null, {
      status: 301,
      headers,
    });
  }

  const headers = new Headers({
    'content-type': 'text/html; charset=utf-8',
    'cache-control': 'public, max-age=3600, s-maxage=86400, stale-while-revalidate=86400',
    vary: 'Accept, User-Agent',
  });
  if (payload.robots) {
    headers.set('x-robots-tag', payload.robots);
  }

  const html = renderSeoHtml(payload, url.origin);
  if (cache && cacheKey) {
    const cacheHeaders = new Headers(headers);
    // Cloudflare Cache API refuses to store responses with Vary: User-Agent;
    // the synthetic cacheKey already scopes entries strictly to crawler snapshots.
    cacheHeaders.set('vary', 'Accept-Encoding');
    await storeInCache(context, cache, cacheKey, new Response(html, { status: 200, headers: cacheHeaders }));
  }

  applySecurityHeaders(headers);
  return new Response(
    context.request.method === 'HEAD' ? null : html,
    {
      status: 200,
      headers,
    },
  );
}

function canonicalSnapshotPath(url) {
  if (REVIEW_LIST_SEO_PATH_PATTERN.test(url.pathname)) {
    const rawPage = url.searchParams.get('page');
    if (rawPage && /^\d+$/.test(rawPage)) {
      const page = Number.parseInt(rawPage, 10);
      if (page > 1) {
        return `${url.pathname}?page=${page}`;
      }
    }
  }
  return url.pathname;
}

function buildSnapshotCacheKey(canonicalPath) {
  return new Request(
    `https://seo-snapshot.quacktrack.internal/${SNAPSHOT_CACHE_VERSION}${canonicalPath}`,
    { method: 'GET' },
  );
}

async function fetchSeoPayload(context, canonicalPath) {
  const upstreamUrl = new URL('/api/seo/render', seoBackendOrigin(context.env));
  upstreamUrl.searchParams.set('path', canonicalPath);

  try {
    const upstreamResponse = await fetch(
      new Request(upstreamUrl, {
        method: 'GET',
        headers: seoRenderHeaders(context.request.headers),
      }),
      { signal: fetchTimeoutSignal() },
    );
    if (upstreamResponse.status === 404 || upstreamResponse.status === 410) {
      return { status: 'not-found' };
    }
    if (!upstreamResponse.ok) {
      return { status: 'error' };
    }
    return { status: 'ok', payload: await upstreamResponse.json() };
  } catch {
    return { status: 'error' };
  }
}

function renderSeoHtml(payload, origin) {
  const title = payload.title || 'QuackTrack';
  const description = payload.description || 'Track movies and TV shows on QuackTrack.';
  const canonicalUrl = absoluteUrl(payload.canonicalPath || '/', origin);
  const rawImageUrl = payload.imageUrl || DEFAULT_OG_IMAGE_PATH;
  const imageUrl = absoluteUrl(rawImageUrl, origin);
  const isDefaultOgImage = rawImageUrl === DEFAULT_OG_IMAGE_PATH;
  const robots = payload.robots || 'index,follow';
  const structuredData = Array.isArray(payload.structuredData)
    ? payload.structuredData.map((item) => absolutizeStructuredData(item, origin))
    : [];
  const snapshot = payload.snapshot || {};
  const snapshotTitle = snapshot.title || title;
  const snapshotSummary = snapshot.description || description;
  const snapshotImageUrl = payload.imageUrl ? absoluteUrl(payload.imageUrl, origin) : null;
  const imageAlt = snapshot.imageAlt || `${snapshotTitle} on QuackTrack`;
  const ogType = snapshot.type === 'website' ? 'website' : 'article';
  const faviconIcoUrl = absoluteUrl('/assets/favicon.ico', origin);
  const favicon48Url = absoluteUrl('/assets/favicon-48x48.png', origin);
  const favicon96Url = absoluteUrl('/assets/favicon-96x96.png', origin);
  const favicon192Url = absoluteUrl('/assets/pwa/icon-192.png', origin);
  const faviconSvgUrl = absoluteUrl('/assets/favicon.svg', origin);
  const appleTouchIconUrl = absoluteUrl('/assets/pwa/apple-touch-icon.png', origin);

  return `<!doctype html>
<html lang="en">
  <head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <link rel="icon" href="${escapeAttribute(faviconIcoUrl)}" sizes="48x48">
    <link rel="icon" type="image/png" sizes="48x48" href="${escapeAttribute(favicon48Url)}">
    <link rel="icon" type="image/png" sizes="96x96" href="${escapeAttribute(favicon96Url)}">
    <link rel="icon" type="image/png" sizes="192x192" href="${escapeAttribute(favicon192Url)}">
    <link rel="icon" type="image/svg+xml" href="${escapeAttribute(faviconSvgUrl)}">
    <link rel="apple-touch-icon" sizes="180x180" href="${escapeAttribute(appleTouchIconUrl)}">
    <title>${escapeHtml(title)}</title>
    <meta name="description" content="${escapeAttribute(description)}">
    <meta name="robots" content="${escapeAttribute(robots)}">
    <link rel="canonical" href="${escapeAttribute(canonicalUrl)}">
    <meta property="og:site_name" content="QuackTrack">
    <meta property="og:type" content="${ogType}">
    <meta property="og:title" content="${escapeAttribute(title)}">
    <meta property="og:description" content="${escapeAttribute(description)}">
    <meta property="og:url" content="${escapeAttribute(canonicalUrl)}">
    <meta property="og:image" content="${escapeAttribute(imageUrl)}">
    <meta property="og:image:alt" content="${escapeAttribute(imageAlt)}">
    ${isDefaultOgImage ? '<meta property="og:image:width" content="1200">\n    <meta property="og:image:height" content="630">' : ''}
    <meta name="twitter:card" content="summary_large_image">
    <meta name="twitter:title" content="${escapeAttribute(title)}">
    <meta name="twitter:description" content="${escapeAttribute(description)}">
    <meta name="twitter:image" content="${escapeAttribute(imageUrl)}">
    <meta name="twitter:image:alt" content="${escapeAttribute(imageAlt)}">
    ${structuredData.map((item) => `<script type="application/ld+json">${escapeJsonForHtml(item)}</script>`).join('\n    ')}
    <style>
      body { margin: 0; font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; color: #f4f4ee; background: #10120f; }
      header, footer { border-color: #2c2f28; padding: 16px 20px; max-width: 760px; margin: 0 auto; }
      header { border-bottom: 1px solid #2c2f28; }
      footer { border-top: 1px solid #2c2f28; color: #a5a69c; font-size: 0.85rem; }
      header nav, footer nav { display: flex; flex-wrap: wrap; gap: 16px; }
      main { max-width: 760px; margin: 0 auto; padding: 32px 20px; }
      img { max-width: 220px; width: 100%; height: auto; border-radius: 8px; }
      a { color: #f7df72; }
      .eyebrow { color: #f7df72; font-size: 0.78rem; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; }
      .summary, section p, blockquote { color: #dadad0; line-height: 1.65; }
      blockquote { margin: 8px 0 0; white-space: pre-line; }
      article { border-top: 1px solid #2c2f28; padding: 12px 0; }
      .meta { color: #a5a69c; font-size: 0.85rem; margin: 0; }
    </style>
  </head>
  <body>
    <header>
      <nav aria-label="Primary">
        <a href="${escapeAttribute(absoluteUrl('/', origin))}">QuackTrack</a>
        <a href="${escapeAttribute(absoluteUrl('/browse', origin))}">Browse</a>
        <a href="${escapeAttribute(absoluteUrl('/about', origin))}">About</a>
        <a href="${escapeAttribute(absoluteUrl('/contact', origin))}">Contact</a>
      </nav>
    </header>
    <main>
      ${snapshot.label ? `<p class="eyebrow">${escapeHtml(snapshot.label)}</p>` : ''}
      <h1>${escapeHtml(snapshotTitle)}</h1>
      ${snapshotImageUrl ? `<img src="${escapeAttribute(snapshotImageUrl)}" alt="${escapeAttribute(imageAlt)}">` : ''}
      <p class="summary">${escapeHtml(snapshotSummary)}</p>
      ${renderList(snapshot.facts)}
      ${renderSections(snapshot.sections, origin)}
      ${renderReviews(snapshot.reviews, snapshot.reviewsHeading, origin)}
      ${renderLinks(snapshot.links, origin)}
    </main>
    <footer>
      <nav aria-label="Footer">
        <a href="${escapeAttribute(absoluteUrl('/about', origin))}">About</a>
        <a href="${escapeAttribute(absoluteUrl('/contact', origin))}">Contact</a>
        <a href="${escapeAttribute(absoluteUrl('/terms', origin))}">Terms</a>
        <a href="${escapeAttribute(absoluteUrl('/privacy', origin))}">Privacy</a>
      </nav>
    </footer>
  </body>
</html>`;
}

function renderList(items) {
  if (!Array.isArray(items) || items.length === 0) {
    return '';
  }
  return `<ul>${items.map((item) => `<li>${escapeHtml(item)}</li>`).join('')}</ul>`;
}

function renderLinks(links, origin) {
  const items = renderLinkItems(links, origin);
  return items ? `<nav aria-label="Related links"><ul>${items}</ul></nav>` : '';
}

function renderLinkItems(links, origin) {
  if (!Array.isArray(links) || links.length === 0) {
    return '';
  }
  return links
    .map((link) => {
      if (!link?.label || !link?.href) {
        return '';
      }
      return `<li><a href="${escapeAttribute(absoluteUrl(link.href, origin))}">${escapeHtml(link.label)}</a></li>`;
    })
    .filter(Boolean)
    .join('');
}

function renderSections(sections, origin) {
  if (!Array.isArray(sections) || sections.length === 0) {
    return '';
  }
  return sections
    .map((section) => {
      if (!section?.heading) {
        return '';
      }
      const paragraphs = Array.isArray(section.paragraphs)
        ? section.paragraphs.filter(Boolean).map((paragraph) => `<p>${escapeHtml(paragraph)}</p>`).join('')
        : '';
      const links = renderLinkItems(section.links, origin);
      if (!paragraphs && !links) {
        return '';
      }
      return `<section><h2>${escapeHtml(section.heading)}</h2>${paragraphs}${links ? `<ul>${links}</ul>` : ''}</section>`;
    })
    .join('');
}

function renderReviews(reviews, heading, origin) {
  if (!Array.isArray(reviews) || reviews.length === 0) {
    return '';
  }
  const items = reviews
    .map((review) => {
      if (!review?.author || !review?.body) {
        return '';
      }
      const byline = [
        review.subject ? `${review.author} on ${review.subject}` : review.author,
        review.sentiment,
        review.date,
      ].filter(Boolean).join(' · ');
      const link = review.href
        ? `<p class="meta"><a href="${escapeAttribute(absoluteUrl(review.href, origin))}">Read the full review</a></p>`
        : '';
      return `<article><p class="meta">${escapeHtml(byline)}</p><blockquote>${escapeHtml(review.body)}</blockquote>${link}</article>`;
    })
    .filter(Boolean)
    .join('');
  return items ? `<section><h2>${escapeHtml(heading || 'Community reviews')}</h2>${items}</section>` : '';
}

function absolutizeStructuredData(value, origin, key = '') {
  if (Array.isArray(value)) {
    return value.map((item) => absolutizeStructuredData(item, origin, key));
  }
  if (value && typeof value === 'object') {
    return Object.fromEntries(
      Object.entries(value).map(([entryKey, entryValue]) => [
        entryKey,
        absolutizeStructuredData(entryValue, origin, entryKey),
      ]),
    );
  }
  if (typeof value === 'string' && URL_FIELD_NAMES.has(key)) {
    return absoluteUrl(value, origin);
  }
  return value;
}

function shouldRenderCrawlerSnapshot(request) {
  const accept = request.headers.get('accept') || '';
  const userAgent = request.headers.get('user-agent') || '';
  return acceptsHtml(accept) && CRAWLER_USER_AGENT_PATTERN.test(userAgent);
}

function acceptsHtml(accept) {
  return accept === '' || accept.includes('text/html') || accept.includes('*/*');
}

function seoBackendOrigin(env) {
  return (env?.SEO_BACKEND_ORIGIN || DEFAULT_SEO_BACKEND_ORIGIN).replace(/\/$/, '');
}

function proxiedHeaders(headers) {
  const proxied = new Headers();

  for (const header of PROXIED_REQUEST_HEADERS) {
    const value = headers.get(header);
    if (value) {
      proxied.set(header, value);
    }
  }

  return proxied;
}

function seoRenderHeaders(headers) {
  const proxied = new Headers({
    accept: 'application/json',
  });

  for (const header of SEO_RENDER_REQUEST_HEADERS) {
    const value = headers.get(header);
    if (value) {
      proxied.set(header, value);
    }
  }

  return proxied;
}

function absoluteUrl(value, origin) {
  if (!value) {
    return origin;
  }
  if (/^https?:\/\//i.test(value)) {
    return value;
  }
  return `${origin}${value.startsWith('/') ? value : `/${value}`}`;
}

function escapeHtml(value) {
  return String(value)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

function escapeAttribute(value) {
  return escapeHtml(value)
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}

function escapeJsonForHtml(value) {
  return JSON.stringify(value)
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/&/g, '\\u0026')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029');
}
