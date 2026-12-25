import type { LibraryEntryDetail } from './api';

export function libraryEntryKey(entry: Pick<LibraryEntryDetail, 'mediaType' | 'mediaVariant' | 'tmdbId'>) {
  return `${entry.mediaType}-${entry.tmdbId}-${entry.mediaVariant ?? 'main'}`;
}

type PosterButtonKind = 'tv-next' | 'movie-complete' | 'none';

export function posterButtonKind(
  entry: LibraryEntryDetail,
  allowed: boolean,
): PosterButtonKind {
  if (!allowed) return 'none';
  if (entry.mediaType === 'tv') {
    if (entry.status === 'watching' || entry.status === 'planning') return 'tv-next';
    return 'none';
  }
  if (entry.status === 'planning') return 'movie-complete';
  return 'none';
}

export function formatRewatchCount(count: number) {
  return `${count} ${count === 1 ? 'rewatch' : 'rewatches'}`;
}

export function completedSeasonRatioLabel(entry: LibraryEntryDetail) {
  if (entry.mediaType !== 'tv' || entry.status === 'completed') return null;

  const seasons = entry.seasons.filter((season) => season.seasonNumber > 0);
  if (seasons.length === 0) return null;

  const completed = seasons.filter((season) => season.completed || season.status === 'completed').length;
  if (completed === 0) return null;
  const seasonCount = entry.airedSeasonCount ?? entry.seasonCount;
  if (!seasonCount) return null;

  return `${completed}/${seasonCount} ${seasonCount === 1 ? 'season' : 'seasons'}`;
}
