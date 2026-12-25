import type { LibraryEntryDetail } from './api';
import { isCatalogDateReleased } from './airDates';
import { posterButtonKind } from './entryDisplay';
import { alertError } from '../utils';
import { useMarkNextEpisode, useNextAiredEpisode, useUpsertLibraryItem } from './queryHooks';

export type QuickMark = ReturnType<typeof useQuickMark>;

export function useQuickMark(entry: LibraryEntryDetail, canMarkNext: boolean, enabled: boolean) {
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const upsert = useUpsertLibraryItem(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const kind = posterButtonKind(entry, canMarkNext);
  const movieKnownReleased = kind === 'movie-complete' && isCatalogDateReleased(entry.releaseDate);
  const nextAired = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    kind !== 'none' && !movieKnownReleased && enabled,
    entry.mediaVariant,
  );
  const lastWatched = nextAired.data?.lastWatched ?? null;
  const canAdvance = movieKnownReleased || nextAired.data?.canAdvance === true;
  const checking = !movieKnownReleased && nextAired.isLoading;
  const disabled =
    kind === 'tv-next'
      ? markNext.isPending || checking || (lastWatched != null && !canAdvance)
      : upsert.isPending || checking || !canAdvance;

  const onMark = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (kind === 'movie-complete') {
      upsert.mutate(
        { status: 'completed' },
        { onError: alertError('Could not mark completed') },
      );
      return;
    }
    markNext.mutate();
  };

  return { kind, lastWatched, canAdvance, checking, disabled, onMark };
}
