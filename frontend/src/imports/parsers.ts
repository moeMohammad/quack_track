import { parseCsv, type CsvRow } from './csv';

export type ImportSource = 'letterboxd' | 'imdb' | 'trakt';

export interface ImportEpisode {
  season: number;
  episode: number;
}

export interface ImportItem {
  mediaType?: 'movie' | 'tv';
  tmdbId?: number;
  imdbId?: string;
  title?: string;
  year?: number;
  status: 'completed' | 'planning' | 'watching';
  score?: number;
  watchedAt?: string;
  episodes?: ImportEpisode[];
}

export interface ImportFile {
  name: string;
  text: string;
}

export interface ParsedImport {
  source: ImportSource;
  items: ImportItem[];
  /** Rows that can't become library entries, such as individually rated episodes. */
  skipped: number;
}

export class ImportFileError extends Error {}

const UNSUPPORTED_FILE_MESSAGE =
  "We couldn't recognize this file. Use a Letterboxd export, an IMDb ratings or watchlist CSV, or Trakt JSON.";

const ISO_DATE_PATTERN = /^\d{4}-\d{2}-\d{2}(?:T.*)?$/;
const IMDB_TV_TYPES = new Set(['tvseries', 'tvminiseries']);
const IMDB_SKIPPED_TYPES = new Set(['tvepisode', 'videogame', 'podcastseries', 'podcastepisode']);

export function parseImportFiles(files: ImportFile[]): ParsedImport {
  const csvRows = files
    .filter((file) => file.name.toLowerCase().endsWith('.csv'))
    .map((file) => ({ file, rows: parseCsv(file.text) }));
  const jsonFiles = files.filter((file) => file.name.toLowerCase().endsWith('.json'));

  if (jsonFiles.length > 0) {
    return parseTrakt(jsonFiles);
  }
  const columns = new Set(csvRows.flatMap(({ rows }) => Object.keys(rows[0] ?? {})));
  if (columns.has('const')) {
    return parseImdb(csvRows.flatMap(({ rows }) => rows));
  }
  if (columns.has('name') && columns.has('year')) {
    return parseLetterboxd(csvRows);
  }
  throw new ImportFileError(UNSUPPORTED_FILE_MESSAGE);
}

function parseLetterboxd(files: Array<{ file: ImportFile; rows: CsvRow[] }>): ParsedImport {
  const films = new Map<string, ImportItem>();
  const filmFor = (row: CsvRow): ImportItem | null => {
    const title = row.name;
    if (!title) return null;
    const year = toInteger(row.year);
    const key = `${title.toLowerCase()}|${year ?? ''}`;
    const film = films.get(key) ?? { mediaType: 'movie' as const, title, year, status: 'planning' as const };
    films.set(key, film);
    return film;
  };

  // The watchlist goes first so anything also marked as watched ends up watched.
  const order = ['watchlist.csv', 'watched.csv', 'ratings.csv', 'diary.csv'];
  for (const name of order) {
    const rows = files.filter(({ file }) => baseName(file.name) === name).flatMap((entry) => entry.rows);
    for (const row of rows) {
      const film = filmFor(row);
      if (!film || name === 'watchlist.csv') continue;
      film.status = 'completed';
      const score = letterboxdScore(row.rating);
      if (score !== undefined) film.score = score;
      const watchedAt = toDate(row['watched date']) ?? (name === 'watched.csv' ? toDate(row.date) : undefined);
      if (watchedAt && (!film.watchedAt || watchedAt > film.watchedAt)) film.watchedAt = watchedAt;
    }
  }
  if (films.size === 0) {
    throw new ImportFileError(
      'This Letterboxd export has no films we can use. Include watched.csv, ratings.csv, diary.csv, or watchlist.csv.',
    );
  }
  return { source: 'letterboxd', items: [...films.values()], skipped: 0 };
}

/** Letterboxd rates from 0.5 to 5 stars, and QuackTrack scores out of 10. */
function letterboxdScore(value: string | undefined): number | undefined {
  const stars = value ? Number(value) : NaN;
  return stars > 0 && stars <= 5 ? stars * 2 : undefined;
}

function parseImdb(rows: CsvRow[]): ParsedImport {
  const items = new Map<string, ImportItem>();
  let skipped = 0;

  for (const row of rows) {
    const imdbId = row.const;
    if (!imdbId) continue;
    const titleType = (row['title type'] ?? '').toLowerCase().replace(/[^a-z]/g, '');
    if (IMDB_SKIPPED_TYPES.has(titleType)) {
      skipped += 1;
      continue;
    }
    const rating = toInteger(row['your rating']);
    const rated = rating !== undefined && rating >= 1 && rating <= 10;
    const known = items.get(imdbId);
    if (known && (known.score !== undefined || !rated)) continue;
    items.set(imdbId, {
      imdbId,
      mediaType: IMDB_TV_TYPES.has(titleType) ? 'tv' : undefined,
      title: row.title || undefined,
      year: toInteger(row.year),
      status: rated ? 'completed' : 'planning',
      score: rated ? rating : undefined,
      watchedAt: rated ? toDate(row['date rated'] ?? row['date added'] ?? row.created) : undefined,
    });
  }
  return { source: 'imdb', items: [...items.values()], skipped };
}

interface TraktMedia {
  title?: string;
  year?: number;
  ids?: { tmdb?: number | null; imdb?: string | null };
}

interface TraktEntry {
  type?: string;
  movie?: TraktMedia;
  show?: TraktMedia;
  episode?: { season?: number; number?: number };
  seasons?: Array<{ number?: number; episodes?: Array<{ number?: number }> }>;
  rating?: number;
  rated_at?: string;
  listed_at?: string;
  watched_at?: string;
  last_watched_at?: string;
  plays?: number;
}

function parseTrakt(files: ImportFile[]): ParsedImport {
  const entries = files.flatMap((file) => findTraktEntries(readJson(file)));
  if (entries.length === 0) {
    throw new ImportFileError(UNSUPPORTED_FILE_MESSAGE);
  }
  const items = new Map<string, ImportItem>();
  let skipped = 0;

  for (const entry of entries) {
    const media = entry.movie ?? entry.show;
    const mediaType = entry.movie ? ('movie' as const) : ('tv' as const);
    if (!media || ['season', 'person'].includes(entry.type ?? '')) {
      skipped += 1;
      continue;
    }
    const isEpisodeRating = entry.type === 'episode' && entry.rated_at !== undefined;
    if (isEpisodeRating) {
      skipped += 1;
      continue;
    }
    const key = `${mediaType}:${media.ids?.tmdb ?? media.ids?.imdb ?? `${media.title}|${media.year}`}`;
    const item = items.get(key) ?? traktItem(media, mediaType);
    items.set(key, item);
    applyTraktEntry(item, entry);
  }
  return { source: 'trakt', items: [...items.values()], skipped };
}

function traktItem(media: TraktMedia, mediaType: 'movie' | 'tv'): ImportItem {
  return {
    mediaType,
    tmdbId: media.ids?.tmdb ?? undefined,
    imdbId: media.ids?.imdb ?? undefined,
    title: media.title,
    year: media.year,
    status: 'planning',
  };
}

function applyTraktEntry(item: ImportItem, entry: TraktEntry) {
  if (entry.rating !== undefined && entry.rating >= 1 && entry.rating <= 10) {
    item.score = entry.rating;
  }
  const watchedAt = toDate(entry.last_watched_at ?? entry.watched_at ?? entry.rated_at);
  if (watchedAt && (!item.watchedAt || watchedAt > item.watchedAt)) {
    item.watchedAt = watchedAt;
  }
  if (!isWatchedTraktEntry(entry)) {
    return;
  }
  item.status = item.mediaType === 'tv' ? 'watching' : 'completed';
  const episodes = traktEpisodes(entry);
  if (episodes.length > 0) {
    item.episodes = [...(item.episodes ?? []), ...episodes];
  }
}

/** Backups also list titles the user only collected or put on a list. */
function isWatchedTraktEntry(entry: TraktEntry): boolean {
  return (
    (entry.last_watched_at ?? entry.watched_at ?? entry.rated_at) !== undefined ||
    (entry.plays ?? 0) > 0 ||
    (entry.rating !== undefined && entry.listed_at === undefined)
  );
}

function traktEpisodes(entry: TraktEntry): ImportEpisode[] {
  if (entry.episode?.season !== undefined && entry.episode.number !== undefined) {
    return [{ season: entry.episode.season, episode: entry.episode.number }];
  }
  return (entry.seasons ?? []).flatMap((season) =>
    (season.episodes ?? [])
      .filter((episode) => season.number !== undefined && episode.number !== undefined)
      .map((episode) => ({ season: season.number as number, episode: episode.number as number })),
  );
}

/** Trakt data comes as a plain list or a backup with lists nested under keys. */
function findTraktEntries(value: unknown): TraktEntry[] {
  if (Array.isArray(value)) {
    return value.flatMap((entry) => (isTraktEntry(entry) ? [entry] : findTraktEntries(entry)));
  }
  if (typeof value === 'object' && value !== null) {
    return Object.values(value).flatMap(findTraktEntries);
  }
  return [];
}

function isTraktEntry(value: unknown): value is TraktEntry {
  return typeof value === 'object' && value !== null && ('movie' in value || 'show' in value);
}

function readJson(file: ImportFile): unknown {
  try {
    return JSON.parse(file.text);
  } catch {
    throw new ImportFileError(`${file.name} isn't valid JSON.`);
  }
}

function baseName(path: string): string {
  return path.split('/').pop()?.toLowerCase() ?? '';
}

function toInteger(value: string | undefined): number | undefined {
  const parsed = value ? Number.parseInt(value, 10) : NaN;
  return Number.isNaN(parsed) ? undefined : parsed;
}

function toDate(value: string | undefined): string | undefined {
  return value && ISO_DATE_PATTERN.test(value) ? value : undefined;
}
