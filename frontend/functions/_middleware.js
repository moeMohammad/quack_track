import { buildHeadInjectionHtml, isKnownCrawler, renderSnapshotHtml } from './seo.js';

const HTML_ACCEPT_PATTERN = /\btext\/html\b|\*\/\*/i;
const STATIC_ASSET_PATTERN = /\.(?:avif|css|gif|ico|jpg|jpeg|js|json|map|png|svg|txt|webmanifest|webp|woff2?)$/i;

class TitleHandler {
  constructor(title) {
    this.title = title;
  }

  element(element) {
    element.setInnerContent(this.title);
  }
}

class HeadHandler {
  constructor(html) {
    this.html = html;
  }

  element(element) {
    element.append(this.html, { html: true });
  }
}

class RootHandler {
  constructor(html) {
    this.html = html;
  }

  element(element) {
    element.setInnerContent(this.html, { html: true });
  }
}

export async function onRequest(context) {
  return handlePagesRequest(context.request, context.env, context);
}

export async function handlePagesRequest(request, env, context) {
  if (shouldProxySeoDocument(request)) {
    return proxySeoDocument(request, env, context);
  }

  if (!shouldHandleWithSeo(request)) {
    return context.next();
  }

  const cacheKey = seoCacheKey(request);
  const cached = await readCache(cacheKey);
  if (cached) {
    return cached;
  }

  try {
    const payload = await fetchSeoPayload(request, env);
    if (!payload) {
      return context.next();
    }
    if (payload.redirectPath) {
      return redirectToCanonical(request, env, payload.redirectPath);
    }

    const originResponse = await context.next();
    const contentType = originResponse.headers.get('content-type') || '';
    if (!originResponse.ok || !contentType.includes('text/html')) {
      return originResponse;
    }

    const requestUrl = publicRequestUrl(request, env);
    const headHtml = buildHeadInjectionHtml(payload, requestUrl);
    const snapshotHtml = renderSnapshotHtml(payload.snapshot);
    const transformed = new HTMLRewriter()
      .on('title', new TitleHandler(payload.title))
      .on('head', new HeadHandler(headHtml))
      .on('#root', new RootHandler(snapshotHtml))
      .transform(originResponse);
    const response = new Response(transformed.body, transformed);
    response.headers.delete('set-cookie');
    response.headers.set('x-quacktrack-seo', 'pages-rendered');
    response.headers.set('cache-control', seoCacheControl(env));

    context.waitUntil(caches.default.put(cacheKey, response.clone()));
    return response;
  } catch (error) {
    console.error(JSON.stringify({
      event: 'seo_render_failed',
      path: new URL(request.url).pathname,
      message: error instanceof Error ? error.message : String(error),
    }));
    return context.next();
  }
}

async function readCache(request) {
  try {
    return await caches.default.match(request);
  } catch (error) {
    console.warn(JSON.stringify({
      event: 'seo_cache_match_failed',
      message: error instanceof Error ? error.message : String(error),
    }));
    return undefined;
  }
}

function shouldHandleWithSeo(request) {
  if (request.method !== 'GET') {
    return false;
  }
  const url = new URL(request.url);
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/assets/') || STATIC_ASSET_PATTERN.test(url.pathname)) {
    return false;
  }
  const accept = request.headers.get('accept') || '';
  if (!HTML_ACCEPT_PATTERN.test(accept)) {
    return false;
  }
  return isKnownCrawler(request.headers.get('user-agent')) || isLegacyPublicRoute(url.pathname);
}

function isLegacyPublicRoute(pathname) {
  return pathname.startsWith('/media/') || pathname.startsWith('/u/');
}

function shouldProxySeoDocument(request) {
  if (request.method !== 'GET' && request.method !== 'HEAD') {
    return false;
  }
  const pathname = new URL(request.url).pathname;
  return pathname === '/robots.txt' || /^\/sitemap(?:_index|_(?:movies|tv|users)_\d+)\.xml$/.test(pathname);
}

async function proxySeoDocument(request, env, context) {
  try {
    const requestUrl = new URL(request.url);
    const apiUrl = new URL(requestUrl.pathname + requestUrl.search, env.API_BASE_URL || requestUrl.origin);
    const response = await fetch(apiUrl, {
      headers: {
        accept: requestUrl.pathname === '/robots.txt' ? 'text/plain,*/*' : 'application/xml,text/xml,*/*',
      },
    });
    if (!response.ok) {
      return context.next();
    }

    const headers = new Headers(response.headers);
    headers.delete('set-cookie');
    headers.set('cache-control', seoCacheControl(env));
    headers.set('x-quacktrack-seo', 'document-proxy');
    return new Response(request.method === 'HEAD' ? null : response.body, {
      status: response.status,
      statusText: response.statusText,
      headers,
    });
  } catch (error) {
    console.error(JSON.stringify({
      event: 'seo_document_proxy_failed',
      path: new URL(request.url).pathname,
      message: error instanceof Error ? error.message : String(error),
    }));
    return context.next();
  }
}

async function fetchSeoPayload(request, env) {
  const requestUrl = new URL(request.url);
  const apiUrl = new URL('/api/seo/render', env.API_BASE_URL || requestUrl.origin);
  apiUrl.searchParams.set('path', requestUrl.pathname + requestUrl.search);
  const response = await fetch(apiUrl, {
    headers: {
      accept: 'application/json',
    },
  });
  if (!response.ok) {
    return null;
  }
  return response.json();
}

function seoCacheKey(request) {
  const url = new URL(request.url);
  url.searchParams.set('__qt_seo', '1');
  return new Request(url.toString(), { method: 'GET' });
}

function redirectToCanonical(request, env, redirectPath) {
  const requestUrl = publicRequestUrl(request, env);
  const target = new URL(redirectPath, requestUrl.origin);
  if (!target.search && requestUrl.search) {
    target.search = requestUrl.search;
  }
  return new Response(null, {
    status: 301,
    headers: {
      location: target.toString(),
      'cache-control': seoCacheControl(env),
      'x-quacktrack-seo': 'canonical-redirect',
    },
  });
}

function publicRequestUrl(request, env) {
  const requestUrl = new URL(request.url);
  const publicSiteUrl = env.PUBLIC_SITE_URL || env.VITE_PUBLIC_SITE_URL;
  if (!publicSiteUrl) {
    return requestUrl;
  }
  try {
    const siteUrl = new URL(publicSiteUrl);
    return new URL(requestUrl.pathname + requestUrl.search, siteUrl.origin);
  } catch {
    return requestUrl;
  }
}

function seoCacheControl(env) {
  const seconds = cacheSeconds(env);
  return `public, max-age=0, s-maxage=${seconds}, stale-while-revalidate=${seconds}`;
}

function cacheSeconds(env) {
  const raw = Number(env.SEO_CACHE_SECONDS || '300');
  return Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 300;
}
