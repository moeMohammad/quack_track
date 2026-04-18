import { useEffect, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { useMediaDetail, useSeasonEpisodes } from '../catalog/queryHooks';
import {
  formatCommunityScore,
  formatRating10,
  getPersonHref,
  isMediaType,
  tmdbImageUrl,
} from '../catalog/utils';
import { Avatar } from '../components/Avatar';
import { posterHatch } from '../utils';

export function MediaPage() {
  const params = useParams();
  const mediaType = isMediaType(params.mediaType) ? params.mediaType : null;
  const tmdbId = params.tmdbId ? Number(params.tmdbId) : null;

  const detailQuery = useMediaDetail(mediaType, tmdbId);
  const detail = detailQuery.data;

  const [selectedSeason, setSelectedSeason] = useState<number | null>(null);

  useEffect(() => {
    if (detail?.seasons?.length) {
      setSelectedSeason(detail.seasons[0].seasonNumber);
    } else {
      setSelectedSeason(null);
    }
  }, [detail?.id, detail?.seasons]);

  const episodesQuery = useSeasonEpisodes(mediaType, tmdbId, selectedSeason);
  const backdropUrl = tmdbImageUrl(detail?.backdropPath, 'w780');
  const posterUrl = tmdbImageUrl(detail?.posterPath, 'w500');

  if (!mediaType || !tmdbId) {
    return <InvalidState title="That media page doesn't exist." />;
  }

  if (detailQuery.isLoading) {
    return <CenteredState title="Loading title page…" description="Pulling the latest catalog details from TMDB." />;
  }

  if (detailQuery.isError || !detail) {
    return (
      <CenteredState
        title="We couldn't load that title."
        description="The TMDB detail request failed, so the page doesn't have enough data to render yet."
      />
    );
  }

  const infoPairs: Array<[string, string]> = [
    ['Status', detail.status || 'Unknown'],
    ['Runtime', detail.runtime ? `${detail.runtime} min` : '—'],
    ['Seasons', detail.seasonCount ? String(detail.seasonCount) : '—'],
    ['Episodes', detail.episodeCount ? String(detail.episodeCount) : '—'],
    ['Studio', detail.networkOrStudio || '—'],
    ['Country', detail.country || '—'],
    ['Rated', detail.certification || '—'],
  ];

  return (
    <div>
      <div
        style={{
          position: 'relative',
          minHeight: 320,
          background: backdropUrl ? undefined : 'var(--bg-elev)',
          borderBottom: '1px solid var(--border-soft)',
          overflow: 'hidden',
        }}
      >
        {backdropUrl ? (
          <img
            src={backdropUrl}
            alt={detail.title}
            style={{
              position: 'absolute',
              inset: 0,
              width: '100%',
              height: '100%',
              objectFit: 'cover',
              filter: 'saturate(0.95)',
            }}
          />
        ) : (
          <div style={{ position: 'absolute', inset: 0, ...posterHatch(mediaType === 'movie' ? 24 : 210) }} />
        )}

        <div
          style={{
            position: 'absolute',
            inset: 0,
            background:
              'linear-gradient(180deg, rgba(8,10,8,0.18) 0%, rgba(8,10,8,0.72) 72%, var(--bg) 100%)',
          }}
        />
      </div>

      <div className="container" style={{ marginTop: -96, position: 'relative', zIndex: 1, paddingBottom: 80 }}>
        <div style={{ display: 'grid', gridTemplateColumns: '220px 1fr', gap: 32, alignItems: 'start' }}>
          <aside style={{ position: 'sticky', top: 76 }}>
            <div
              className="card"
              style={{
                overflow: 'hidden',
                border: '1px solid var(--border-soft)',
                background: 'var(--bg-card)',
              }}
            >
              <div
                style={{
                  aspectRatio: '2 / 3',
                  position: 'relative',
                  background: 'var(--bg-hover)',
                  ...(!posterUrl ? posterHatch(mediaType === 'movie' ? 24 : 210) : {}),
                }}
              >
                {posterUrl ? (
                  <img
                    src={posterUrl}
                    alt={detail.title}
                    style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
                  />
                ) : (
                  <div
                    style={{
                      position: 'absolute',
                      inset: 0,
                      display: 'flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      color: 'rgba(255,255,255,0.85)',
                      fontSize: 12,
                      fontFamily: 'var(--font-mono)',
                    }}
                  >
                    Poster
                  </div>
                )}
              </div>
            </div>

            <div className="card" style={{ padding: 18, marginTop: 16 }}>
              <div style={{ display: 'grid', gap: 10, fontSize: 12.5 }}>
                {infoPairs.map(([label, value]) => (
                  <div key={label} style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
                    <span style={{ color: 'var(--text-mute)' }}>{label}</span>
                    <span style={{ fontWeight: 600, textAlign: 'right' }}>{value}</span>
                  </div>
                ))}
              </div>

              <div style={{ borderTop: '1px solid var(--border-soft)', marginTop: 16, paddingTop: 16 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, marginBottom: 8 }}>
                  <span style={{ color: 'var(--text-mute)', fontSize: 12 }}>TMDB Rating</span>
                  <span style={{ color: 'var(--accent)', fontWeight: 700, fontFamily: 'var(--font-mono)' }}>
                    {formatRating10(detail.rating10)}
                  </span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, marginBottom: 8 }}>
                  <span style={{ color: 'var(--text-mute)', fontSize: 12 }}>Community Score</span>
                  <span style={{ fontWeight: 700, fontFamily: 'var(--font-mono)' }}>
                    {formatCommunityScore(detail.communityScore100)}
                  </span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
                  <span style={{ color: 'var(--text-mute)', fontSize: 12 }}>Votes</span>
                  <span style={{ fontWeight: 700, fontFamily: 'var(--font-mono)' }}>
                    {detail.voteCount?.toLocaleString() || '—'}
                  </span>
                </div>
              </div>
            </div>
          </aside>

          <main style={{ minWidth: 0 }}>
            <div style={{ marginBottom: 28 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10, flexWrap: 'wrap' }}>
                <span className="pill pill-accent">{detail.mediaType.toUpperCase()}</span>
                <span className="pill">{detail.status || 'Catalog'}</span>
                <span style={{ fontSize: 12, color: 'var(--text-mute)', fontFamily: 'var(--font-mono)' }}>
                  {detail.releaseYear || 'TBA'}
                </span>
              </div>

              <h1
                style={{
                  margin: 0,
                  fontSize: 44,
                  fontWeight: 700,
                  letterSpacing: '-0.03em',
                  lineHeight: 1.05,
                  textWrap: 'balance',
                }}
              >
                {detail.title}
              </h1>

              {detail.originalTitle && detail.originalTitle !== detail.title && (
                <div style={{ marginTop: 10, color: 'var(--text-dim)', fontSize: 14 }}>{detail.originalTitle}</div>
              )}

              {detail.genres.length > 0 && (
                <div style={{ display: 'flex', gap: 8, marginTop: 16, flexWrap: 'wrap' }}>
                  {detail.genres.map((genre) => (
                    <span key={genre} className="pill">
                      {genre}
                    </span>
                  ))}
                </div>
              )}
            </div>

            <section className="card" style={{ padding: 24, marginBottom: 28 }}>
              <div style={{ display: 'grid', gridTemplateColumns: '1.4fr 220px', gap: 24 }}>
                <div>
                  <div
                    style={{
                      fontSize: 11,
                      textTransform: 'uppercase',
                      letterSpacing: '0.08em',
                      color: 'var(--text-mute)',
                      marginBottom: 8,
                    }}
                  >
                    Overview
                  </div>
                  <p style={{ margin: 0, fontSize: 15, lineHeight: 1.7, color: 'var(--text)', textWrap: 'pretty' }}>
                    {detail.overview || 'TMDB did not provide an overview for this title yet.'}
                  </p>
                </div>

                <div style={{ display: 'grid', gap: 10 }}>
                  <MetricCard label="TMDB" value={formatRating10(detail.rating10)} accent />
                  <MetricCard label="Community" value={formatCommunityScore(detail.communityScore100)} />
                  <MetricCard label="Votes" value={detail.voteCount?.toLocaleString() || '—'} />
                </div>
              </div>
            </section>

            {detail.mediaType === 'tv' && detail.seasons.length > 0 && (
              <section style={{ marginBottom: 32 }}>
                <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: 14 }}>
                  <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600 }}>Episodes</h2>
                  <div
                    style={{
                      display: 'flex',
                      gap: 4,
                      background: 'var(--bg-card)',
                      padding: 3,
                      borderRadius: 10,
                      border: '1px solid var(--border-soft)',
                      flexWrap: 'wrap',
                    }}
                  >
                    {detail.seasons.map((season) => (
                      <button
                        key={season.seasonNumber}
                        onClick={() => setSelectedSeason(season.seasonNumber)}
                        style={{
                          padding: '6px 14px',
                          fontSize: 12,
                          fontWeight: 600,
                          borderRadius: 7,
                          background:
                            selectedSeason === season.seasonNumber ? 'var(--bg-hover)' : 'transparent',
                          color: selectedSeason === season.seasonNumber ? 'var(--text)' : 'var(--text-dim)',
                        }}
                      >
                        {season.name || `Season ${season.seasonNumber}`}
                      </button>
                    ))}
                  </div>
                </div>

                <div className="card" style={{ overflow: 'hidden' }}>
                  {episodesQuery.isLoading && (
                    <div style={{ padding: 18, color: 'var(--text-dim)' }}>Loading season episodes…</div>
                  )}

                  {episodesQuery.isError && (
                    <div style={{ padding: 18, color: 'var(--text-dim)' }}>
                      Episodes are available in TMDB, but this season request failed.
                    </div>
                  )}

                  {(episodesQuery.data || []).map((episode, index, allEpisodes) => (
                    <div
                      key={episode.id}
                      style={{
                        display: 'grid',
                        gridTemplateColumns: '40px 92px 1fr 68px',
                        gap: 14,
                        alignItems: 'center',
                        padding: '14px 18px',
                        borderBottom: index < allEpisodes.length - 1 ? '1px solid var(--border-soft)' : 'none',
                      }}
                    >
                      <div style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-mute)', fontSize: 12 }}>
                        {String(episode.episodeNumber).padStart(2, '0')}
                      </div>
                      <div
                        style={{
                          width: 92,
                          height: 52,
                          borderRadius: 6,
                          overflow: 'hidden',
                          background: 'var(--bg-hover)',
                          ...(!episode.stillPath ? posterHatch(210) : {}),
                        }}
                      >
                        {episode.stillPath ? (
                          <img
                            src={tmdbImageUrl(episode.stillPath, 'w342') || undefined}
                            alt={episode.title}
                            style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
                          />
                        ) : null}
                      </div>
                      <div style={{ minWidth: 0 }}>
                        <div style={{ fontSize: 14, fontWeight: 600 }}>{episode.title}</div>
                        <div style={{ fontSize: 11, color: 'var(--text-dim)', marginTop: 4 }}>
                          {episode.airDate || 'TBA'}{episode.runtime ? ` · ${episode.runtime} min` : ''}
                        </div>
                      </div>
                      <div
                        style={{
                          textAlign: 'right',
                          fontFamily: 'var(--font-mono)',
                          fontWeight: 700,
                          color: 'var(--accent)',
                        }}
                      >
                        {formatRating10(episode.rating10)}
                      </div>
                    </div>
                  ))}
                </div>
              </section>
            )}

            {detail.cast.length > 0 && (
              <section style={{ marginBottom: 32 }}>
                <div className="section-head">
                  <h2>Cast</h2>
                </div>
                <div style={{ display: 'grid', gridTemplateColumns: 'repeat(3, 1fr)', gap: 12 }}>
                  {detail.cast.map((person, index) => (
                    <Link
                      key={`${person.id}-${person.name}`}
                      to={getPersonHref(person.id)}
                      className="card"
                      style={{
                        padding: 12,
                        display: 'flex',
                        gap: 10,
                        alignItems: 'center',
                        color: 'inherit',
                        textDecoration: 'none',
                      }}
                    >
                      <Avatar name={person.name} hue={(index * 38 + 24) % 360} size={42} />
                      <div style={{ minWidth: 0 }}>
                        <div style={{ fontSize: 13, fontWeight: 600 }}>{person.name}</div>
                        <div style={{ fontSize: 11, color: 'var(--text-dim)' }}>{person.character || 'Cast'}</div>
                      </div>
                    </Link>
                  ))}
                </div>
              </section>
            )}

            {detail.tags.length > 0 && (
              <section>
                <div className="section-head">
                  <h2>Tags</h2>
                </div>
                <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap' }}>
                  {detail.tags.map((tag) => (
                    <span key={tag} className="pill">
                      {tag}
                    </span>
                  ))}
                </div>
              </section>
            )}
          </main>
        </div>
      </div>
    </div>
  );
}

function MetricCard({ label, value, accent = false }: { label: string; value: string; accent?: boolean }) {
  return (
    <div className="card" style={{ padding: 16 }}>
      <div
        style={{
          fontSize: 10,
          color: 'var(--text-mute)',
          textTransform: 'uppercase',
          letterSpacing: '0.08em',
          marginBottom: 6,
        }}
      >
        {label}
      </div>
      <div
        style={{
          fontSize: 22,
          fontWeight: 700,
          fontFamily: 'var(--font-mono)',
          color: accent ? 'var(--accent)' : 'var(--text)',
        }}
      >
        {value}
      </div>
    </div>
  );
}

function InvalidState({ title }: { title: string }) {
  return (
    <div className="container" style={{ paddingTop: 40, paddingBottom: 80 }}>
      <CenteredState title={title} description="Try browsing the catalog again from the navigation bar." />
    </div>
  );
}

function CenteredState({ title, description }: { title: string; description: string }) {
  return (
    <div className="container" style={{ paddingTop: 40, paddingBottom: 80 }}>
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
        <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', lineHeight: 1.6 }}>{description}</p>
      </div>
    </div>
  );
}
