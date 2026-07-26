import type { NavFn } from '../types';
import { EmptyState } from '../components/EmptyState';
import { EMPTY_LIBRARY_ENTRIES, useUserLibrary } from '../library/queryHooks';
import { PosterGrid, PosterSkeletonGrid, SectionTitleSkeleton } from '../library/PosterGrid';

export function OverviewSkeleton() {
  return (
    <div className="profile-overview-layout profile-tab-skeleton" aria-label="Loading overview" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        <section>
          <SectionTitleSkeleton width={160} />
          <PosterSkeletonGrid count={8} compact />
        </section>
        <section>
          <SectionTitleSkeleton width={190} />
          <PosterSkeletonGrid count={8} compact />
        </section>
      </div>
    </div>
  );
}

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
    return <OverviewSkeleton />;
  }

  if (entries.length === 0) {
    return <EmptyState label="Nothing in your overview yet" onNav={onNav} />;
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
