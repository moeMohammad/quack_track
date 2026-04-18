import { Link } from 'react-router-dom';
import { CatalogPosterCard } from '../components/CatalogPosterCard';
import { useDiscoveredCatalog, useTrendingCatalog } from '../catalog/queryHooks';
import { formatCommunityScore, formatRating10, getMediaHref, formatReleaseYear, tmdbImageUrl } from '../catalog/utils';
import type { MediaSummary } from '../types';
import { posterHatch } from '../utils';

export function BrowsePage() {
  const trendingQuery = useTrendingCatalog();
  const topRatedQuery = useDiscoveredCatalog('movie', 'vote_average.desc');
  const recentlyAddedQuery = useDiscoveredCatalog('movie', 'primary_release_date.desc');
  const seasonalQuery = useDiscoveredCatalog('tv', 'popularity.desc');

  const trending = trendingQuery.data?.content ?? [];
  const topRated = uniqueMedia(topRatedQuery.data?.content ?? [], trending);
  const recentlyAdded = uniqueMedia(recentlyAddedQuery.data?.content ?? [], [...trending, ...topRated]);
  const seasonal = uniqueMedia(
    (seasonalQuery.data?.content ?? []).filter((item) => item.mediaType === 'tv'),
    [...trending, ...topRated, ...recentlyAdded],
  );

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <section className="card" style={{ padding: 32, marginBottom: 40 }}>
        <div style={{ maxWidth: 720 }}>
          <div>
            <div className="pill pill-accent" style={{ marginBottom: 14 }}>
              TMDB catalog · Live now
            </div>
            <h1
              style={{
                margin: 0,
                fontSize: 38,
                fontWeight: 700,
                letterSpacing: '-0.02em',
                lineHeight: 1.08,
                textWrap: 'balance',
              }}
            >
              Browse real movies, TV, and people instead of the prototype placeholders.
            </h1>
            <p style={{ marginTop: 12, fontSize: 14, color: 'var(--text-dim)', lineHeight: 1.6, textWrap: 'pretty' }}>
              This first catalog slice is now backed by TMDB through the QuackTrack backend. Search from the navbar,
              open live detail pages, and follow people through to their credits.
            </p>
            <div style={{ display: 'flex', gap: 10, marginTop: 20, flexWrap: 'wrap' }}>
              <a className="btn btn-primary" href="#seasonal-calendar">
                Explore seasonal
              </a>
              <Link className="btn" to={trending[0] ? getMediaHref(trending[0]) : '/browse'}>
                Open a live title
              </Link>
            </div>
          </div>
        </div>
      </section>

      <section style={{ marginBottom: 48 }}>
        <div className="section-head">
          <h2>Trending now</h2>
          <span className="more">Live from TMDB</span>
        </div>
        <CatalogGrid items={trending} isLoading={trendingQuery.isLoading} isError={trendingQuery.isError} ranked />
      </section>

      <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 32, marginBottom: 48 }}>
        <section>
          <div className="section-head">
            <h2>Top rated</h2>
          </div>
          <CatalogList
            items={topRated}
            isLoading={topRatedQuery.isLoading}
            isError={topRatedQuery.isError}
            emptyLabel="No top-rated titles yet."
          />
        </section>

        <section>
          <div className="section-head">
            <h2>Recently added</h2>
          </div>
          <CatalogList
            items={recentlyAdded}
            isLoading={recentlyAddedQuery.isLoading}
            isError={recentlyAddedQuery.isError}
            emptyLabel="No recent titles yet."
          />
        </section>
      </div>

      <section id="seasonal-calendar">
        <div className="section-head">
          <h2>Seasonal calendar</h2>
          <span className="more">Spring-ready prototype</span>
        </div>
        <CatalogCalendar items={seasonal} isLoading={seasonalQuery.isLoading} isError={seasonalQuery.isError} />
      </section>
    </div>
  );
}

function CatalogGrid({
  items,
  isLoading,
  isError,
  ranked = false,
}: {
  items: MediaSummary[];
  isLoading: boolean;
  isError: boolean;
  ranked?: boolean;
}) {
  if (isLoading) {
    return <CatalogState label="Loading live catalog cards…" />;
  }

  if (isError) {
    return <CatalogState label="That TMDB section failed to load." />;
  }

  return (
    <div style={{ display: 'grid', gridTemplateColumns: 'repeat(5, 1fr)', gap: 14 }}>
      {items.map((item, index) => (
        <CatalogPosterCard key={`${item.mediaType}-${item.id}`} media={item} rank={ranked ? index + 1 : undefined} />
      ))}
    </div>
  );
}

function CatalogList({
  items,
  isLoading,
  isError,
  emptyLabel,
}: {
  items: MediaSummary[];
  isLoading: boolean;
  isError: boolean;
  emptyLabel: string;
}) {
  if (isLoading) {
    return <CatalogState label="Loading this section…" />;
  }

  if (isError) {
    return <CatalogState label="This section couldn't be loaded from TMDB." />;
  }

  if (items.length === 0) {
    return <CatalogState label={emptyLabel} />;
  }

  return (
    <div className="card" style={{ padding: 10, display: 'flex', flexDirection: 'column' }}>
      {items.map((item, index) => {
        const posterUrl = tmdbImageUrl(item.posterPath, 'w185');
        return (
          <Link
            key={`${item.mediaType}-${item.id}`}
            to={getMediaHref(item)}
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: 12,
              padding: 10,
              borderRadius: 8,
              color: 'inherit',
              textDecoration: 'none',
            }}
          >
            <div
              style={{
                width: 24,
                textAlign: 'center',
                fontFamily: 'var(--font-mono)',
                color: 'var(--text-mute)',
                fontSize: 12,
                fontWeight: 700,
              }}
            >
              {index + 1}
            </div>
            <div
              style={{
                width: 40,
                height: 58,
                borderRadius: 6,
                overflow: 'hidden',
                flexShrink: 0,
                background: 'var(--bg-hover)',
                ...(!posterUrl ? posterHatch(item.mediaType === 'movie' ? 24 : 210) : {}),
              }}
            >
              {posterUrl ? (
                <img src={posterUrl} alt={item.title} style={{ width: '100%', height: '100%', objectFit: 'cover' }} />
              ) : null}
            </div>

            <div style={{ flex: 1, minWidth: 0 }}>
              <div style={{ fontSize: 13, fontWeight: 600 }}>{item.title}</div>
              <div style={{ fontSize: 11, color: 'var(--text-dim)', marginTop: 3 }}>
                {item.mediaType.toUpperCase()} · {formatReleaseYear(item.releaseYear)}
              </div>
            </div>

            <div style={{ textAlign: 'right' }}>
              <div
                style={{
                  fontSize: 13,
                  fontWeight: 700,
                  color: 'var(--accent)',
                  fontFamily: 'var(--font-mono)',
                }}
              >
                {formatRating10(item.rating10)}
              </div>
              <div style={{ fontSize: 10, color: 'var(--text-mute)', marginTop: 3 }}>
                {formatCommunityScore(item.communityScore100)}
              </div>
            </div>
          </Link>
        );
      })}
    </div>
  );
}

function CatalogCalendar({
  items,
  isLoading,
  isError,
}: {
  items: MediaSummary[];
  isLoading: boolean;
  isError: boolean;
}) {
  const weekdayLabels = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

  if (isLoading) {
    return <CatalogState label="Loading the seasonal calendar…" />;
  }

  if (isError) {
    return <CatalogState label="The seasonal calendar is waiting on a TMDB response." />;
  }

  return (
    <div className="card" style={{ padding: 20 }}>
      <div style={{ display: 'grid', gridTemplateColumns: 'repeat(7, 1fr)', gap: 0 }}>
        {weekdayLabels.map((day) => (
          <div
            key={day}
            style={{
              fontSize: 11,
              fontWeight: 600,
              color: 'var(--text-mute)',
              letterSpacing: '0.08em',
              textTransform: 'uppercase',
              padding: '0 10px 12px',
              borderBottom: '1px solid var(--border-soft)',
            }}
          >
            {day}
          </div>
        ))}

        {weekdayLabels.map((_, index) => {
          const dayItems = items.slice(index, index + 2);
          return (
            <div
              key={index}
              style={{
                minHeight: 144,
                borderRight: index < weekdayLabels.length - 1 ? '1px solid var(--border-soft)' : 'none',
                padding: '12px 10px',
                display: 'flex',
                flexDirection: 'column',
                gap: 8,
              }}
            >
              {dayItems.map((item) => (
                <Link
                  key={`${item.mediaType}-${item.id}`}
                  to={getMediaHref(item)}
                  style={{ display: 'flex', gap: 8, color: 'inherit', textDecoration: 'none', alignItems: 'center' }}
                >
                  <div
                    style={{
                      width: 22,
                      height: 32,
                      borderRadius: 3,
                      overflow: 'hidden',
                      flexShrink: 0,
                      background: 'var(--bg-hover)',
                      ...(!item.posterPath ? posterHatch(item.mediaType === 'movie' ? 24 : 210) : {}),
                    }}
                  >
                    {item.posterPath ? (
                      <img
                        src={tmdbImageUrl(item.posterPath, 'w185') || undefined}
                        alt={item.title}
                        style={{ width: '100%', height: '100%', objectFit: 'cover' }}
                      />
                    ) : null}
                  </div>
                  <div style={{ minWidth: 0 }}>
                    <div
                      style={{
                        fontSize: 11,
                        fontWeight: 600,
                        whiteSpace: 'nowrap',
                        overflow: 'hidden',
                        textOverflow: 'ellipsis',
                      }}
                    >
                      {item.title}
                    </div>
                    <div style={{ fontSize: 10, color: 'var(--text-mute)', fontFamily: 'var(--font-mono)' }}>
                      {item.mediaType.toUpperCase()}
                    </div>
                  </div>
                </Link>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function CatalogState({ label }: { label: string }) {
  return (
    <div className="card" style={{ padding: 20, color: 'var(--text-dim)' }}>
      {label}
    </div>
  );
}

function uniqueMedia(items: MediaSummary[], seenItems: MediaSummary[]) {
  const seen = new Set(seenItems.map((item) => `${item.mediaType}-${item.id}`));
  return items.filter((item) => !seen.has(`${item.mediaType}-${item.id}`));
}
