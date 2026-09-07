type ParsedAirDate =
  | { precision: 'date'; date: Date }
  | { precision: 'dateTime'; date: Date };

const MONTH_LABELS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

const CATALOG_DATE_PATTERN = /^(\d{4})-(\d{2})-(\d{2})$/;

function parseAirDate(airDate: string | null | undefined): ParsedAirDate | null {
  if (!airDate) return null;

  const match = CATALOG_DATE_PATTERN.exec(airDate);
  if (match) {
    const [, year, month, day] = match;
    const parsed = new Date(Number(year), Number(month) - 1, Number(day));
    if (
      Number.isNaN(parsed.getTime()) ||
      parsed.getFullYear() !== Number(year) ||
      parsed.getMonth() !== Number(month) - 1 ||
      parsed.getDate() !== Number(day)
    ) {
      return null;
    }
    return { precision: 'date', date: parsed };
  }

  const parsed = new Date(airDate);
  return Number.isNaN(parsed.getTime()) ? null : { precision: 'dateTime', date: parsed };
}

// Release gating compares calendar dates in UTC to match the backend
// (todayUTC), so the client never allows an action the server rejects.
function utcDateString(date: Date): string {
  return date.toISOString().slice(0, 10);
}

function normalizeCatalogDate(value: string | null | undefined): string | null {
  if (!value) return null;
  const match = CATALOG_DATE_PATTERN.exec(value);
  if (!match) return null;
  const [, year, month, day] = match;
  const utc = new Date(Date.UTC(Number(year), Number(month) - 1, Number(day)));
  if (
    utc.getUTCFullYear() !== Number(year) ||
    utc.getUTCMonth() !== Number(month) - 1 ||
    utc.getUTCDate() !== Number(day)
  ) {
    return null;
  }
  return value;
}

export function isCatalogDateReleased(value: string | null | undefined, now: Date = new Date()): boolean {
  const normalized = normalizeCatalogDate(value);
  return normalized !== null && normalized <= utcDateString(now);
}

export function seasonHasPremiered(
  season: { airDate?: string | null } | null,
  episodes: Array<{ airDate?: string | null }>,
  now: Date = new Date(),
): boolean {
  if (season?.airDate) {
    return isCatalogDateReleased(season.airDate, now);
  }
  return episodes.some((episode) => isCatalogDateReleased(episode.airDate, now));
}

// Mirrors the backend's isTVEnded so the "can complete" gate agrees with the
// API regardless of how TMDB cases the status string.
export function isTvEndedStatus(status: string | null | undefined): boolean {
  const value = (status ?? '').trim().toLowerCase();
  return value === 'ended' || value === 'canceled';
}

function sameLocalDay(a: Date, b: Date): boolean {
  return (
    a.getFullYear() === b.getFullYear() &&
    a.getMonth() === b.getMonth() &&
    a.getDate() === b.getDate()
  );
}

function calendarDateLabel(date: Date, now: Date): string {
  if (sameLocalDay(date, now)) return 'Today';

  const label = `${MONTH_LABELS[date.getMonth()]} ${date.getDate()}`;
  return date.getFullYear() === now.getFullYear() ? label : `${label}, ${date.getFullYear()}`;
}

function preciseTimeUntil(target: Date, now: Date): string {
  const diff = target.getTime() - now.getTime();
  if (diff <= 0) return 'Today';

  const minutes = Math.floor(diff / 60_000);
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);

  if (days > 0) return `${days}d ${hours % 24}h ${minutes % 60}m`;
  if (hours > 0) return `${hours}h ${minutes % 60}m`;
  return `${minutes}m`;
}

export function isEpisodeUnaired(airDate: string | null | undefined, now: Date = new Date()): boolean {
  if (!airDate) return true;

  if (CATALOG_DATE_PATTERN.test(airDate)) {
    const normalized = normalizeCatalogDate(airDate);
    if (!normalized) return false;
    return normalized > utcDateString(now);
  }

  const parsed = new Date(airDate);
  if (Number.isNaN(parsed.getTime())) return false;
  return parsed.getTime() > now.getTime();
}

export function timeUntilAir(airDate: string | null | undefined, now: Date = new Date()): string {
  const target = parseAirDate(airDate);
  if (!target) return 'TBD';

  if (target.precision === 'date') {
    return calendarDateLabel(target.date, now);
  }

  return preciseTimeUntil(target.date, now);
}

export type AiringHorizon = 'week' | 'month' | 'year' | 'all';

export const AIRING_HORIZON_STORAGE_KEY = 'qt-airing-soon-horizon';
export const DEFAULT_AIRING_HORIZON: AiringHorizon = 'month';

const AIRING_HORIZONS: readonly AiringHorizon[] = ['week', 'month', 'year', 'all'];

export function isAiringHorizon(value: string): value is AiringHorizon {
  return (AIRING_HORIZONS as readonly string[]).includes(value);
}

export function readStoredAiringHorizon(): AiringHorizon {
  if (typeof window === 'undefined') return DEFAULT_AIRING_HORIZON;
  try {
    const stored = window.localStorage.getItem(AIRING_HORIZON_STORAGE_KEY);
    return stored && isAiringHorizon(stored) ? stored : DEFAULT_AIRING_HORIZON;
  } catch {
    return DEFAULT_AIRING_HORIZON;
  }
}

export function writeStoredAiringHorizon(horizon: AiringHorizon): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(AIRING_HORIZON_STORAGE_KEY, horizon);
  } catch {
    // localStorage can be unavailable in private or restricted browser contexts.
  }
}

export function isAiringWithinHorizon(
  airDate: string | null | undefined,
  horizon: AiringHorizon,
  now: Date = new Date(),
): boolean {
  if (horizon === 'all') return true;

  const target = parseAirDate(airDate);
  if (!target) return false;

  if (target.precision === 'date') {
    const deadline = addHorizon(
      new Date(now.getFullYear(), now.getMonth(), now.getDate()),
      horizon,
    );
    const candidate = new Date(target.date.getFullYear(), target.date.getMonth(), target.date.getDate());
    return candidate.getTime() <= deadline.getTime();
  }

  return target.date.getTime() <= addHorizon(new Date(now.getTime()), horizon).getTime();
}

function addHorizon(start: Date, horizon: Exclude<AiringHorizon, 'all'>): Date {
  const deadline = new Date(start.getTime());
  if (horizon === 'week') {
    deadline.setDate(deadline.getDate() + 7);
  } else if (horizon === 'month') {
    deadline.setMonth(deadline.getMonth() + 1);
  } else {
    deadline.setFullYear(deadline.getFullYear() + 1);
  }
  return deadline;
}
