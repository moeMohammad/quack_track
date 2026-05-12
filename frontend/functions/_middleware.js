const DEFAULT_SEO_BACKEND_ORIGIN = 'https://api.quacktrack.tv';
const SEO_PATH_PATTERN = /^\/(?:robots\.txt|sitemap_(?:index|movies_\d+|tv_\d+|users_\d+)\.xml)$/;
const PROXIED_REQUEST_HEADERS = ['accept', 'accept-language', 'if-modified-since', 'if-none-match', 'user-agent'];

export async function onRequest(context) {
  const url = new URL(context.request.url);

  if (!SEO_PATH_PATTERN.test(url.pathname)) {
    return context.next();
  }

  if (context.request.method !== 'GET' && context.request.method !== 'HEAD') {
    return new Response('Method Not Allowed', {
      status: 405,
      headers: {
        allow: 'GET, HEAD',
      },
    });
  }

  const upstreamUrl = new URL(url.pathname + url.search, seoBackendOrigin(context.env));
  const upstreamResponse = await fetch(new Request(upstreamUrl, {
    method: context.request.method,
    headers: proxiedHeaders(context.request.headers),
  }));

  return new Response(upstreamResponse.body, upstreamResponse);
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
