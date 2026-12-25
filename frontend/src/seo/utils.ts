import type { MediaReview } from '../types';

const SITE_NAME = 'QuackTrack';
export const DEFAULT_OG_IMAGE_PATH = '/assets/og-default.png';
export const DEFAULT_SEO_DESCRIPTION =
  'Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.';
const META_DESCRIPTION_MAX_RUNES = 160;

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

/** Names what was reviewed, such as "Pond Show S1 E2". Matches reviewSubject in backend/internal/seo. */
export function reviewSubject({ media, seasonNumber, episodeNumber }: MediaReview) {
  const specials = media.mediaVariant === 'specials';
  if (episodeNumber != null) {
    return specials
      ? `${media.title} Episode ${episodeNumber}`
      : `${media.title} S${seasonNumber} E${episodeNumber}`;
  }
  return seasonNumber != null && !specials ? `${media.title} Season ${seasonNumber}` : media.title;
}

export function plainTextSummary(value: string | null | undefined, fallback = DEFAULT_SEO_DESCRIPTION) {
  const summary = (value ?? '')
    .replace(/!\[[^\]]*]\([^)]+\)/g, '')
    .replace(/\[([^\]]+)]\([^)]+\)/g, '$1')
    .replace(/[*_~`>#|]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
  const selected = summary || fallback;
  const runes = Array.from(selected);
  if (runes.length <= META_DESCRIPTION_MAX_RUNES) {
    return selected;
  }
  let cut = runes.slice(0, META_DESCRIPTION_MAX_RUNES - 1).join('');
  const lastSpace = cut.lastIndexOf(' ');
  if (lastSpace > cut.length / 2) {
    cut = cut.slice(0, lastSpace);
  }
  return `${cut.trimEnd()}…`;
}

export function absoluteSeoUrl(value: string) {
  if (/^https?:\/\//i.test(value)) {
    return value;
  }
  const origin = (import.meta.env.VITE_PUBLIC_SITE_URL || window.location.origin || '').replace(/\/$/, '');
  const path = value.startsWith('/') ? value : `/${value}`;
  return `${origin}${path}`;
}
