import { Skeleton } from '../components/Skeleton';

export type ProfileTabKey = 'overview' | 'shows' | 'movies' | 'collections' | 'stats' | 'social' | 'reviews';

export function ProfileSectionTitleSkeleton({ width = 180 }: { width?: number }) {
  return <Skeleton style={{ width, height: 22, marginBottom: 14 }} />;
}

export function ProfilePosterSkeletonGrid({ count = 6, compact = false }: { count?: number; compact?: boolean }) {
  return (
    <div className={`poster-grid${compact ? ' poster-grid-compact' : ''}`}>
      {Array.from({ length: count }, (_, index) => (
        <div key={index}>
          <Skeleton style={{ aspectRatio: '2 / 3', width: '100%' }} />
          <Skeleton style={{ width: '82%', height: 12, marginTop: 8 }} />
          <Skeleton style={{ width: '46%', height: 10, marginTop: 6 }} />
        </div>
      ))}
    </div>
  );
}

export function OverviewTabSkeleton() {
  return (
    <div className="profile-overview-layout profile-tab-skeleton" aria-label="Loading overview" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        <section>
          <ProfileSectionTitleSkeleton width={160} />
          <ProfilePosterSkeletonGrid count={8} compact />
        </section>
        <section>
          <ProfileSectionTitleSkeleton width={190} />
          <ProfilePosterSkeletonGrid count={8} compact />
        </section>
      </div>
    </div>
  );
}

export function ShowListTabSkeleton({ moviesOnly = false }: { moviesOnly?: boolean }) {
  return (
    <div className="profile-split-layout" aria-label="Loading profile list" aria-busy="true">
      <aside aria-label={moviesOnly ? 'Movie list filters loading' : 'Show list filters loading'}>
        <div className="profile-side-nav">
          <Skeleton style={{ width: 54, height: 10, marginBottom: 10 }} />
          <div className="profile-side-nav-list">
            {Array.from({ length: moviesOnly ? 3 : 5 }, (_, index) => (
              <Skeleton key={index} style={{ width: index === 0 ? 88 : 120, height: 32 }} />
            ))}
          </div>
        </div>
      </aside>
      <div>
        <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'center', marginBottom: 18 }}>
          <Skeleton style={{ width: 90, height: 14 }} />
          <div style={{ display: 'inline-flex', gap: 8 }}>
            <Skeleton style={{ width: 34, height: 34 }} />
            <Skeleton style={{ width: 70, height: 34 }} />
          </div>
        </div>
        <ProfileSectionTitleSkeleton width={130} />
        <ProfilePosterSkeletonGrid count={6} />
      </div>
    </div>
  );
}

export function StatsTabLoadingSkeleton() {
  return (
    <div className="profile-stats-layout" aria-label="Loading stats" aria-busy="true">
      {Array.from({ length: 3 }, (_, index) => (
        <section key={index} style={index === 2 ? { gridColumn: '1 / -1' } : undefined}>
          <ProfileSectionTitleSkeleton width={index === 2 ? 180 : 160} />
          <div className="card" style={{ padding: 24 }}>
            <div className="profile-skeleton-section">
              {Array.from({ length: index === 2 ? 5 : 6 }, (_, row) => (
                <Skeleton key={row} style={{ width: `${92 - row * 8}%`, height: index === 2 ? 18 : 13 }} />
              ))}
            </div>
          </div>
        </section>
      ))}
    </div>
  );
}

export function SocialTabLoadingSkeleton() {
  return (
    <div className="profile-split-layout" aria-label="Loading social list" aria-busy="true">
      <aside>
        <div className="profile-side-nav">
          <Skeleton style={{ width: 48, height: 10, marginBottom: 10 }} />
          <div className="profile-side-nav-list">
            <Skeleton style={{ width: 90, height: 32 }} />
            <Skeleton style={{ width: 90, height: 32 }} />
          </div>
        </div>
      </aside>
      <div className="profile-social-skeleton-grid">
        {Array.from({ length: 6 }, (_, index) => (
          <Skeleton key={index} style={{ width: 100, height: 100 }} />
        ))}
      </div>
    </div>
  );
}

export function ReviewsTabLoadingSkeleton() {
  return (
    <div className="profile-tab-skeleton" aria-label="Loading reviews" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="card" style={{ padding: 18 }}>
            <Skeleton style={{ width: '42%', height: 18, marginBottom: 14 }} />
            <Skeleton style={{ width: '94%', height: 12, marginBottom: 8 }} />
            <Skeleton style={{ width: '78%', height: 12 }} />
          </div>
        ))}
      </div>
    </div>
  );
}

export function CollectionFolderSkeletonGrid() {
  return (
    <div className="collection-folder-grid">
      {Array.from({ length: 3 }, (_, index) => (
        <div key={index} className="card" style={{ padding: 18 }}>
          <Skeleton style={{ width: '100%', height: 80, marginBottom: 14 }} />
          <Skeleton style={{ width: '70%', height: 16, marginBottom: 10 }} />
          <Skeleton style={{ width: '46%', height: 12 }} />
        </div>
      ))}
    </div>
  );
}

export function CollectionsTabLoadingSkeleton() {
  return (
    <div style={{ paddingBottom: 80 }} aria-label="Loading collections" aria-busy="true">
      <div className="section-head">
        <ProfileSectionTitleSkeleton width={130} />
      </div>
      <CollectionFolderSkeletonGrid />
    </div>
  );
}

export function ProfileTabLoadingSkeleton({ tab }: { tab: ProfileTabKey }) {
  if (tab === 'shows' || tab === 'movies') {
    return <ShowListTabSkeleton moviesOnly={tab === 'movies'} />;
  }
  if (tab === 'stats') {
    return <StatsTabLoadingSkeleton />;
  }
  if (tab === 'social') {
    return <SocialTabLoadingSkeleton />;
  }
  if (tab === 'reviews') {
    return <ReviewsTabLoadingSkeleton />;
  }
  if (tab === 'collections') {
    return <CollectionsTabLoadingSkeleton />;
  }
  return <OverviewTabSkeleton />;
}
