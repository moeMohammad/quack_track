import type { LibraryEntryDetail } from './api';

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
  // movie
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
  const seasonCount = entry.airedSeasonCount ?? entry.seasonCount ?? seasons.length;
  if (seasonCount <= 0) return null;

  return `${completed}/${seasonCount} ${seasonCount === 1 ? 'season' : 'seasons'}`;
}
