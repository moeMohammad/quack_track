import { getAllCountries, getCountryForTimezone } from 'countries-and-timezones';

const WATCH_REGION_STORAGE_KEY = 'qt_watch_region';
const INVALID_REGIONS = new Set(['XX', 'T1']);

const watchRegionDisplay = new Intl.DisplayNames(['en'], { type: 'region' });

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
  try {
    return normalizeRegion(localStorage.getItem(WATCH_REGION_STORAGE_KEY));
  } catch {
    return undefined;
  }
}

export function setStoredWatchRegion(code: string): void {
  const region = normalizeRegion(code);
  if (!region) {
    return;
  }
  try {
    localStorage.setItem(WATCH_REGION_STORAGE_KEY, region);
  } catch {
    // Storage can be blocked; the choice then lasts until the page is reloaded.
  }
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
  for (const tag of navigator.languages) {
    const region = regionFromLocaleTag(tag);
    if (region) {
      return region;
    }
  }
  return undefined;
}

/** Maps the device IANA time zone to ISO 3166-1 alpha-2 via maintained tz data. */
function regionFromTimeZone(): string | undefined {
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

export function formatWatchRegionLabel(region: string): string {
  const name = watchRegionDisplay.of(region);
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
