import { getAllCountries, getCountryForTimezone } from 'countries-and-timezones';
import type { CountryCode } from 'countries-and-timezones';

const WATCH_REGION_STORAGE_KEY = 'qt_watch_region';
const INVALID_REGIONS = new Set(['XX', 'T1']);

const watchRegionDisplay =
  typeof Intl !== 'undefined' ? new Intl.DisplayNames(['en'], { type: 'region' }) : null;

function normalizeRegion(code: string | null | undefined): string | undefined {
  if (!code) {
    return undefined;
  }
  const region = code.trim().toUpperCase();
  if (!/^[A-Z]{2}$/.test(region) || INVALID_REGIONS.has(region)) {
    return undefined;
  }
  return region;
}

export function getStoredWatchRegion(): string | undefined {
  if (typeof localStorage === 'undefined') {
    return undefined;
  }
  return normalizeRegion(localStorage.getItem(WATCH_REGION_STORAGE_KEY));
}

export function setStoredWatchRegion(code: string): void {
  const region = normalizeRegion(code);
  if (!region) {
    return;
  }
  localStorage.setItem(WATCH_REGION_STORAGE_KEY, region);
}

export function clearStoredWatchRegion(): void {
  localStorage.removeItem(WATCH_REGION_STORAGE_KEY);
}

function regionFromLocaleTag(tag: string): string | undefined {
  try {
    const region = new Intl.Locale(tag).region?.toUpperCase();
    return region && /^[A-Z]{2}$/.test(region) ? region : undefined;
  } catch {
    return undefined;
  }
}

export function regionFromNavigatorLanguages(): string | undefined {
  if (typeof navigator === 'undefined') {
    return undefined;
  }
  const tags =
    typeof navigator.languages !== 'undefined' && navigator.languages.length > 0
      ? [...navigator.languages]
      : [navigator.language];
  for (const tag of tags) {
    const region = regionFromLocaleTag(tag);
    if (region) {
      return region;
    }
  }
  return undefined;
}

/** Maps the device IANA time zone to ISO 3166-1 alpha-2 via maintained tz data. */
export function regionFromTimeZone(): string | undefined {
  if (typeof Intl === 'undefined') {
    return undefined;
  }
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone?.trim();
  if (!timeZone) {
    return undefined;
  }
  const country = getCountryForTimezone(timeZone);
  return normalizeRegion(country?.id);
}

/**
 * Region sent to the API: saved override, then device time zone, then browser locale.
 */
export function resolveBrowserWatchRegion(): string | undefined {
  return getStoredWatchRegion() ?? regionFromTimeZone() ?? regionFromNavigatorLanguages();
}

export function formatWatchRegionLabel(region: string | undefined): string {
  if (!region) {
    return '—';
  }
  const name = watchRegionDisplay?.of(region);
  if (!name || name === region) {
    return region;
  }
  return `${name} (${region})`;
}

let cachedCountryCodes: string[] | null = null;

export function listWatchRegionCodes(): string[] {
  if (cachedCountryCodes) {
    return cachedCountryCodes;
  }
  cachedCountryCodes = Object.values(getAllCountries())
    .map((country) => normalizeRegion(country.id))
    .filter((code): code is string => Boolean(code))
    .sort((a, b) => formatWatchRegionLabel(a).localeCompare(formatWatchRegionLabel(b)));
  return cachedCountryCodes;
}

export function isValidWatchRegion(code: string): code is CountryCode {
  return normalizeRegion(code) !== undefined && listWatchRegionCodes().includes(code.toUpperCase());
}
