const SITE_NAME = 'QuackTrack';
export const DEFAULT_SEO_DESCRIPTION =
  'Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.';

export function mediaSeoTitle(title: string, year: number | null | undefined) {
  const titleWithYear = year ? `${title} (${year})` : title;
  return `${titleWithYear} - Cast, Reviews & Watchlist | ${SITE_NAME}`;
}

export function profileSeoTitle(username: string) {
  return `${username}'s Movie & TV Profile | ${SITE_NAME}`;
}

export function reviewSeoTitle(username: string, title: string) {
  return `${username}'s Review of ${title} | ${SITE_NAME}`;
}

export function plainTextSummary(value: string | null | undefined, fallback = DEFAULT_SEO_DESCRIPTION) {
  const summary = (value ?? '')
    .replace(/!\[[^\]]*]\([^)]+\)/g, '')
    .replace(/\[([^\]]+)]\([^)]+\)/g, '$1')
    .replace(/[*_~`>#|]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  const selected = summary || fallback;
  return selected.length <= 180 ? selected : `${selected.slice(0, 177).trimEnd()}...`;
}

export function absoluteSeoUrl(value: string) {
  if (/^https?:\/\//i.test(value)) {
    return value;
  }
  const origin = (import.meta.env.VITE_PUBLIC_SITE_URL || window.location.origin || '').replace(/\/$/, '');
  const path = value.startsWith('/') ? value : `/${value}`;
  return `${origin}${path}`;
}
