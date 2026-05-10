export interface SeoSnapshotLink {
  label: string;
  href: string;
}

export interface SeoSnapshot {
  kind: string;
  eyebrow: string;
  title: string;
  summary: string;
  imageUrl: string | null;
  imageAlt: string | null;
  facts: string[];
  links: SeoSnapshotLink[];
}

export interface SeoRenderPayload {
  title: string;
  description: string;
  canonicalPath: string;
  redirectPath?: string | null;
  robots: string;
  imageUrl: string | null;
  structuredData: Array<Record<string, unknown>>;
  snapshot: SeoSnapshot;
}

const CRAWLER_PATTERN =
  /\b(googlebot|bingbot|slurp|duckduckbot|baiduspider|yandexbot|applebot|facebookexternalhit|facebot|twitterbot|linkedinbot|slackbot|discordbot|whatsapp|telegrambot|pinterestbot|semrushbot|ahrefsbot|gptbot|chatgpt-user|ccbot|perplexitybot|bytespider)\b/i;

export function isKnownCrawler(userAgent: string | null): boolean {
  return Boolean(userAgent && CRAWLER_PATTERN.test(userAgent));
}

export function buildHeadInjectionHtml(payload: SeoRenderPayload, requestUrl: URL): string {
  const canonicalUrl = safeAbsoluteHttpUrl(payload.canonicalPath || requestUrl.pathname, requestUrl)
    ?? new URL(requestUrl.pathname, requestUrl.origin).toString();
  const imageUrl = payload.imageUrl ? safeAbsoluteHttpUrl(payload.imageUrl, requestUrl) : null;
  const tags = [
    `<link rel="canonical" href="${escapeAttr(canonicalUrl)}">`,
    `<meta name="description" content="${escapeAttr(payload.description)}">`,
    `<meta name="robots" content="${escapeAttr(payload.robots || 'index,follow')}">`,
    `<meta property="og:site_name" content="QuackTrack">`,
    `<meta property="og:type" content="${payload.snapshot.kind === 'website' ? 'website' : 'article'}">`,
    `<meta property="og:title" content="${escapeAttr(payload.title)}">`,
    `<meta property="og:description" content="${escapeAttr(payload.description)}">`,
    `<meta property="og:url" content="${escapeAttr(canonicalUrl)}">`,
    `<meta name="twitter:card" content="${imageUrl ? 'summary_large_image' : 'summary'}">`,
    `<meta name="twitter:title" content="${escapeAttr(payload.title)}">`,
    `<meta name="twitter:description" content="${escapeAttr(payload.description)}">`,
  ];

  if (imageUrl) {
    tags.push(`<meta property="og:image" content="${escapeAttr(imageUrl)}">`);
    tags.push(`<meta name="twitter:image" content="${escapeAttr(imageUrl)}">`);
  }

  for (const item of payload.structuredData ?? []) {
    tags.push(`<script type="application/ld+json">${safeJsonLd(item)}</script>`);
  }

  return tags.join('');
}

export function renderSnapshotHtml(snapshot: SeoSnapshot): string {
  const imageUrl = safeSnapshotUrl(snapshot.imageUrl);
  const image = imageUrl
    ? `<figure class="qt-seo-snapshot__media"><img src="${escapeAttr(imageUrl)}" alt="${escapeAttr(snapshot.imageAlt || snapshot.title)}"></figure>`
    : '';
  const facts = snapshot.facts.length
    ? `<ul class="qt-seo-snapshot__facts">${snapshot.facts.map((fact) => `<li>${escapeHtml(fact)}</li>`).join('')}</ul>`
    : '';
  const links = snapshot.links.length
    ? `<nav aria-label="Related pages"><ul>${snapshot.links
        .map((link) => {
          const href = safeSnapshotUrl(link.href);
          return href
            ? `<li><a href="${escapeAttr(href)}">${escapeHtml(link.label)}</a></li>`
            : `<li>${escapeHtml(link.label)}</li>`;
        })
        .join('')}</ul></nav>`
    : '';

  return [
    '<main class="qt-seo-snapshot" data-qt-seo-snapshot="true">',
    '<style>',
    '.qt-seo-snapshot{font-family:system-ui,-apple-system,BlinkMacSystemFont,"Segoe UI",sans-serif;max-width:1040px;margin:0 auto;padding:32px 20px;color:#101510;background:#fff}',
    '.qt-seo-snapshot article{display:grid;grid-template-columns:minmax(0,1fr) minmax(180px,280px);gap:28px;align-items:start}',
    '.qt-seo-snapshot__eyebrow{font-size:12px;text-transform:uppercase;letter-spacing:.08em;color:#55605a;font-weight:700}',
    '.qt-seo-snapshot h1{font-size:40px;line-height:1.08;margin:8px 0 14px}',
    '.qt-seo-snapshot p{font-size:16px;line-height:1.65;margin:0 0 18px}',
    '.qt-seo-snapshot__facts{display:flex;flex-wrap:wrap;gap:8px;list-style:none;padding:0;margin:0 0 18px}',
    '.qt-seo-snapshot__facts li{border:1px solid #d8ded9;border-radius:999px;padding:5px 9px;font-size:13px}',
    '.qt-seo-snapshot a{color:#4f6200;font-weight:700;text-decoration:none}',
    '.qt-seo-snapshot__media img{width:100%;height:auto;display:block;border-radius:8px}',
    '@media (max-width:720px){.qt-seo-snapshot article{grid-template-columns:1fr}.qt-seo-snapshot h1{font-size:30px}}',
    '</style>',
    '<article>',
    '<section>',
    `<div class="qt-seo-snapshot__eyebrow">${escapeHtml(snapshot.eyebrow)}</div>`,
    `<h1>${escapeHtml(snapshot.title)}</h1>`,
    `<p>${escapeHtml(snapshot.summary)}</p>`,
    facts,
    links,
    '</section>',
    image,
    '</article>',
    '</main>',
  ].join('');
}

export function safeJsonLd(value: unknown): string {
  return JSON.stringify(value)
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/&/g, '\\u0026');
}

function safeAbsoluteHttpUrl(value: string, requestUrl: URL): string | null {
  try {
    const url = new URL(value, requestUrl.origin);
    return url.protocol === 'http:' || url.protocol === 'https:' ? url.toString() : null;
  } catch {
    return null;
  }
}

function safeSnapshotUrl(value?: string | null): string | null {
  if (!value) {
    return null;
  }
  if (value.startsWith('/') || value.startsWith('#')) {
    return value;
  }
  try {
    const url = new URL(value);
    return url.protocol === 'http:' || url.protocol === 'https:' ? value : null;
  } catch {
    return null;
  }
}

function escapeHtml(value: string): string {
  return value
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

function escapeAttr(value: string): string {
  return escapeHtml(value)
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;');
}
