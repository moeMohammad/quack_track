import type { NavFn } from '../types';
import { EmptyState } from '../components/EmptyState';
import { LoadError } from '../components/LoadError';
import { EMPTY_LIBRARY_ENTRIES, useUserLibrary } from '../library/queryHooks';
import { PosterGrid } from '../library/PosterGrid';
import { OverviewTabSkeleton } from './tabSkeletons';

export function OverviewTab({
  onNav,
  username,
  isSelf,
}: {
  onNav: NavFn;
  username: string | null;
  isSelf: boolean;
}) {
  const query = useUserLibrary(username);
  const entries = query.data ?? EMPTY_LIBRARY_ENTRIES;
  const favoriteShows = entries.filter((e) => e.favorite && e.mediaType === 'tv');
  const favoriteMovies = entries.filter((e) => e.favorite && e.mediaType === 'movie');
  const activeRewatches = entries.filter((e) => e.activeRewatch).slice(0, 6);
  const watching = entries.filter((e) => e.status === 'watching' && !e.activeRewatch).slice(0, 6);
  const recentlyCompleted = entries
    .filter((e) => e.status === 'completed')
    .slice(0, 6);

  if (query.isLoading) {
    return <OverviewTabSkeleton />;
  }

  if (query.isLoadingError) {
    return <LoadError message="Could not load this library." onRetry={() => void query.refetch()} />;
  }

  if ([favoriteShows, favoriteMovies, activeRewatches, watching, recentlyCompleted].every((list) => list.length === 0)) {
    return isSelf ? (
      <EmptyState label="Nothing in your overview yet" onNav={onNav} />
    ) : (
      <EmptyState label="Nothing to show here yet" />
    );
  }

  return (
    <div className="profile-overview-layout">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        {favoriteShows.length > 0 && (
          <section>
            <div className="section-head"><h2>Favorite Shows</h2></div>
            <PosterGrid entries={favoriteShows} compact />
          </section>
        )}
        {favoriteMovies.length > 0 && (
          <section>
            <div className="section-head"><h2>Favorite Movies</h2></div>
            <PosterGrid entries={favoriteMovies} compact />
          </section>
        )}
        {watching.length > 0 && (
          <section>
            <div className="section-head"><h2>Currently watching</h2></div>
            <PosterGrid entries={watching} canMarkNext={isSelf} compact />
          </section>
        )}
        {activeRewatches.length > 0 && (
          <section>
            <div className="section-head"><h2>Rewatching</h2></div>
            <PosterGrid entries={activeRewatches} compact />
          </section>
        )}
        {recentlyCompleted.length > 0 && (
          <section>
            <div className="section-head"><h2>Recently completed</h2></div>
            <PosterGrid entries={recentlyCompleted} compact />
          </section>
        )}
      </div>
    </div>
  );
}
