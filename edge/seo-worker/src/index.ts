import {
  buildHeadInjectionHtml,
  isKnownCrawler,
  renderSnapshotHtml,
  type SeoRenderPayload,
} from './seo';

const HTML_ACCEPT_PATTERN = /\btext\/html\b|\*\/\*/i;
const STATIC_ASSET_PATTERN = /\.(?:avif|css|gif|ico|jpg|jpeg|js|json|map|png|svg|txt|webmanifest|webp|woff2?)$/i;

class TitleHandler {
  constructor(private readonly title: string) {}

  element(element: Element): void {
    element.setInnerContent(this.title);
  }
}

class HeadHandler {
  constructor(private readonly html: string) {}

  element(element: Element): void {
    element.append(this.html, { html: true });
  }
}

class RootHandler {
  constructor(private readonly html: string) {}

  element(element: Element): void {
    element.setInnerContent(this.html, { html: true });
  }
}

export default {
  async fetch(request, env, ctx): Promise<Response> {
    return handleRequest(request, env, ctx);
  },
} satisfies ExportedHandler<Env>;

export async function handleRequest(request: Request, env: Env, ctx: ExecutionContext): Promise<Response> {
  if (!shouldHandleWithSeo(request)) {
    return fetchOrigin(request, env);
  }

  const cacheKey = seoCacheKey(request);
  const cached = await readCache(cacheKey);
  if (cached) {
    return cached;
  }

  try {
    const payload = await fetchSeoPayload(request, env);
    if (!payload) {
      return fetchOrigin(request, env);
    }
    if (payload.redirectPath) {
      return redirectToCanonical(request, env, payload.redirectPath);
    }

    const originResponse = await fetchOrigin(request, env);
    const contentType = originResponse.headers.get('content-type') || '';
    if (!originResponse.ok || !contentType.includes('text/html')) {
      return originResponse;
    }

    const requestUrl = new URL(request.url);
    const headHtml = buildHeadInjectionHtml(payload, requestUrl);
    const snapshotHtml = renderSnapshotHtml(payload.snapshot);
    const transformed = new HTMLRewriter()
      .on('title', new TitleHandler(payload.title))
      .on('head', new HeadHandler(headHtml))
      .on('#root', new RootHandler(snapshotHtml))
      .transform(originResponse);
    const response = new Response(transformed.body, transformed);
    response.headers.delete('set-cookie');
    response.headers.set('x-quacktrack-seo', 'edge-rendered');
    response.headers.set('cache-control', seoCacheControl(env));

    ctx.waitUntil(caches.default.put(cacheKey, response.clone()));
    return response;
  } catch (error) {
    console.error(JSON.stringify({
      event: 'seo_render_failed',
      path: new URL(request.url).pathname,
      message: error instanceof Error ? error.message : String(error),
    }));
    return fetchOrigin(request, env);
  }
}

async function readCache(request: Request): Promise<Response | undefined> {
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

function shouldHandleWithSeo(request: Request): boolean {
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

function isLegacyPublicRoute(pathname: string): boolean {
  return pathname.startsWith('/media/') || pathname.startsWith('/u/');
}

async function fetchSeoPayload(request: Request, env: Env): Promise<SeoRenderPayload | null> {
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
  return await response.json<SeoRenderPayload>();
}

function fetchOrigin(request: Request, env: Env): Promise<Response> {
  if (!env.ORIGIN_BASE_URL) {
    return fetch(request);
  }
  const originalUrl = new URL(request.url);
  const originUrl = new URL(originalUrl.pathname + originalUrl.search, env.ORIGIN_BASE_URL);
  return fetch(new Request(originUrl, request));
}

function seoCacheKey(request: Request): Request {
  const url = new URL(request.url);
  url.searchParams.set('__qt_seo', '1');
  return new Request(url.toString(), { method: 'GET' });
}

function redirectToCanonical(request: Request, env: Env, redirectPath: string): Response {
  const requestUrl = new URL(request.url);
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

function seoCacheControl(env: Env): string {
  const seconds = cacheSeconds(env);
  return `public, max-age=0, s-maxage=${seconds}, stale-while-revalidate=${seconds}`;
}

function cacheSeconds(env: Env): number {
  const raw = Number(env.SEO_CACHE_SECONDS || '300');
  return Number.isFinite(raw) && raw > 0 ? Math.floor(raw) : 300;
}
