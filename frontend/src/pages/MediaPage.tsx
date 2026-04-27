import { useEffect, useMemo, useState } from 'react';
import { Link, useParams } from 'react-router-dom';
import { useMediaDetail, useMediaReviews, useSeasonEpisodes } from '../catalog/queryHooks';
import {
  formatCommunityScore,
  formatRating10,
  getPersonHref,
  isMediaType,
  tmdbImageUrl,
} from '../catalog/utils';
import { Avatar } from '../components/Avatar';
import { StarInput } from '../components/StarInput';
import { posterHatch } from '../utils';
import { useMe } from '../auth/queryHooks';
import {
  useEpisodeProgress,
  useLibraryItem,
  useLogMovieRewatch,
  useSeasonEntry,
  useSetEpisodeWatched,
  useSetRewatchEpisodeWatched,
  useSeasonRewatch,
  useStartSeasonRewatch,
  useToggleFavorite,
  useUpsertLibraryItem,
  useUpsertSeasonEntry,
} from '../library/queryHooks';
import { isEpisodeUnaired } from '../library/airDates';
import type { LibraryStatus } from '../library/api';
import type { MediaReview, MediaType } from '../types';

const STATUS_OPTIONS: Array<{ value: LibraryStatus; label: string }> = [
  { value: 'watching', label: 'Watching' },
  { value: 'completed', label: 'Completed' },
  { value: 'planning', label: 'Planning' },
  { value: 'paused', label: 'Paused' },
  { value: 'dropped', label: 'Dropped' },
];

function formatStartedDate(value: string | null | undefined): string {
  if (!value) return '—';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '—';
  return date.toLocaleDateString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

export function MediaPage() {
  const params = useParams();
  const mediaType = isMediaType(params.mediaType) ? params.mediaType : null;
  const tmdbId = params.tmdbId ? Number(params.tmdbId) : null;

  const me = useMe();
  const loggedIn = Boolean(me.data);

  const detailQuery = useMediaDetail(mediaType, tmdbId);
  const detail = detailQuery.data;
  const seasonOneNumber = detail?.seasons.find((season) => season.seasonNumber === 1)?.seasonNumber ?? null;

  const [selectedSeason, setSelectedSeason] = useState<number | null>(null);
  const [episodeMode, setEpisodeMode] = useState<'first' | 'rewatch'>('first');

  useEffect(() => {
    if (detail?.seasons?.length) {
      setSelectedSeason(detail.seasons[0].seasonNumber);
    } else {
      setSelectedSeason(null);
    }
  }, [detail?.id, detail?.seasons]);

  const episodesQuery = useSeasonEpisodes(mediaType, tmdbId, selectedSeason);
  const libraryQuery = useLibraryItem(mediaType, tmdbId);
  const libraryItem = libraryQuery.data;
  const upsertLibrary = useUpsertLibraryItem(mediaType as MediaType, tmdbId as number);
  const favoriteMutation = useToggleFavorite(mediaType as MediaType, tmdbId as number);
  const logMovieRewatch = useLogMovieRewatch(mediaType as MediaType, tmdbId as number);
  const progressQuery = useEpisodeProgress(mediaType, tmdbId, selectedSeason);
  const setEpisodeWatched = useSetEpisodeWatched(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
  );
  const rewatchQuery = useSeasonRewatch(mediaType, tmdbId, selectedSeason);
  const startRewatch = useStartSeasonRewatch(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
  );
  const setRewatchEpisodeWatched = useSetRewatchEpisodeWatched(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
  );
  const seasonEntryQuery = useSeasonEntry(mediaType, tmdbId, selectedSeason);
  const seasonOneEntryQuery = useSeasonEntry(mediaType, tmdbId, seasonOneNumber);
  const upsertSeason = useUpsertSeasonEntry(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
  );
  const reviewsQuery = useMediaReviews(mediaType, tmdbId);

  const watchedSet = useMemo(() => {
    const out = new Set<number>();
    (progressQuery.data?.episodes || []).forEach((e) => {
      if (e.watched) out.add(e.episodeNumber);
    });
    return out;
  }, [progressQuery.data]);

  const rewatchWatchedSet = useMemo(() => {
    const out = new Set<number>();
    (rewatchQuery.data?.episodes || []).forEach((e) => {
      if (e.watched) out.add(e.episodeNumber);
    });
    return out;
  }, [rewatchQuery.data]);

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

  const isTv = mediaType === 'tv';
  const episodes = episodesQuery.data || [];
  const seasonWatched = watchedSet.size;
  const seasonTotal = episodes.length;
  const now = new Date();
  const showCanBeCompleted = isTv
    ? detail.status === 'Ended' || detail.status === 'Canceled'
    : detail.status === 'Released';
  const hasUnairedEpisode = episodes.some((ep) => isEpisodeUnaired(ep.airDate, now));
  const seasonCanBeCompleted = !hasUnairedEpisode && episodes.length > 0;
  const seasonEntry = seasonEntryQuery.data;
  const seasonStatus = seasonEntry?.status ?? '';
  const seasonScore = seasonEntry?.score ?? 0;
  const seasonStartedAt = seasonEntry?.startedAt;
  const seasonRewatches = seasonEntry?.rewatches ?? 0;
  const seasonEntryFullyWatched =
    seasonEntry?.totalEpisodeCount != null &&
    seasonEntry.totalEpisodeCount > 0 &&
    seasonEntry.watchedEpisodeCount >= seasonEntry.totalEpisodeCount;
  const episodeListFullyWatched =
    seasonCanBeCompleted &&
    seasonTotal > 0 &&
    seasonWatched >= seasonTotal;
  const seasonReadyForRewatch = Boolean(
    seasonEntry?.isCompleted ||
    seasonEntry?.status === 'completed' ||
    seasonEntryFullyWatched ||
    episodeListFullyWatched,
  );
  const activeSeasonRewatch = rewatchQuery.data?.status === 'active';
  const rewatchSeasonCount = rewatchQuery.data?.seasonRewatches ?? seasonRewatches;
  const showStatus = libraryItem?.status ?? '';
  const showScore = libraryItem?.score ?? 0;
  const showStartedAt = libraryItem?.startedAt ?? seasonOneEntryQuery.data?.startedAt;
  const showCompletedAt = libraryItem?.completedAt;
  const showRewatches = libraryItem?.rewatches ?? 0;
  const isFavorite = libraryItem?.favorite ?? false;

  const handleShowStatusChange = (value: string) => {
    if (!value) return;
    upsertLibrary.mutate(
      { status: value as LibraryStatus },
      {
        onError: (err) => {
          const message = err instanceof Error ? err.message : 'Could not update status';
          window.alert(message);
        },
      },
    );
  };

  const handleShowScoreChange = (value: number) => {
    upsertLibrary.mutate({ score: value });
  };

  const handleLogMovieRewatch = () => {
    logMovieRewatch.mutate(undefined, {
      onError: (err) => {
        const message = err instanceof Error ? err.message : 'Could not log rewatch';
        window.alert(message);
      },
    });
  };

  const handleSeasonStatusChange = (value: string) => {
    if (!value || !isTv || selectedSeason === null) return;
    upsertSeason.mutate(
      { status: value as LibraryStatus },
      {
        onError: (err) => {
          const message = err instanceof Error ? err.message : 'Could not update season status';
          window.alert(message);
        },
      },
    );
  };

  const handleSeasonScoreChange = (value: number) => {
    if (!isTv || selectedSeason === null) return;
    upsertSeason.mutate({ score: value });
  };

  const handleShare = async () => {
    const shareData = {
      title: detail.title,
      url: window.location.href,
    };
    if (typeof navigator.share === 'function') {
      try {
        await navigator.share(shareData);
        return;
      } catch {
        // user cancelled or unsupported — fall through to clipboard
      }
    }
    try {
      await navigator.clipboard.writeText(window.location.href);
    } catch {
      // clipboard also failed — nothing to do
    }
  };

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

            <div style={{ marginTop: 16 }}>
              {loggedIn && (
                <div
                  style={{
                    display: 'flex',
                    background: 'var(--bg-card)',
                    border: '1px solid var(--border)',
                    borderRadius: 8,
                    padding: 4,
                  }}
                >
                  <select
                    value={showStatus}
                    onChange={(e) => handleShowStatusChange(e.target.value)}
                    style={{
                      flex: 1,
                      background: 'transparent',
                      border: 'none',
                      outline: 'none',
                      color: 'var(--text)',
                      fontFamily: 'inherit',
                      fontSize: 13,
                      fontWeight: 500,
                      padding: '6px 10px',
                      cursor: 'pointer',
                    }}
                  >
                    {!showStatus && <option value="">+ Add to list…</option>}
                    {STATUS_OPTIONS
                      .filter((opt) => isTv || opt.value !== 'watching')
                      .filter((opt) => opt.value !== 'completed' || showCanBeCompleted)
                      .map((opt) => (
                        <option key={opt.value} value={opt.value}>
                          {opt.label}
                        </option>
                      ))}
                  </select>
                </div>
              )}

              <div
                style={{
                  display: 'flex',
                  gap: 6,
                  marginTop: loggedIn ? 8 : 0,
                }}
              >
                {loggedIn && (
                  <button
                    className="btn"
                    onClick={() => favoriteMutation.mutate()}
                    style={{
                      flex: 1,
                      justifyContent: 'center',
                      color: isFavorite ? 'var(--accent)' : undefined,
                    }}
                  >
                    <svg width="12" height="12" viewBox="0 0 24 24" fill="currentColor">
                      <path d="M12 17.3l-6.2 3.7 1.7-7-5.5-4.8 7.2-.6L12 2l2.8 6.6 7.2.6-5.5 4.8 1.7 7z" />
                    </svg>
                    {isFavorite ? 'Favorited' : 'Favorite'}
                  </button>
                )}
                <button
                  className="btn"
                  onClick={handleShare}
                  style={loggedIn ? { padding: '9px 10px' } : { flex: 1, justifyContent: 'center' }}
                  aria-label="Share"
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8M16 6l-4-4-4 4M12 2v13" />
                  </svg>
                  {!loggedIn && <span style={{ marginLeft: 6 }}>Share</span>}
                </button>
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
            <div style={{ marginTop: 32, marginBottom: 28 }}>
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
                <div style={{ display: 'flex', gap: 8, marginTop: 20, flexWrap: 'wrap' }}>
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

            {loggedIn && (
              <section className="card" style={{ padding: 20, marginBottom: 28 }}>
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 24,
                    flexWrap: 'wrap',
                  }}
                >
                  <div>
                    <StatLabel>{isTv ? 'Show score' : 'Your score'}</StatLabel>
                    <StarInput value={showScore} onChange={handleShowScoreChange} />
                  </div>
                  <div>
                    <StatLabel>{isTv ? 'Started' : 'Watched at'}</StatLabel>
                    <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>
                      {formatStartedDate(isTv ? showStartedAt : showCompletedAt)}
                    </div>
                  </div>
                      <div>
                        <StatLabel>Total rewatches</StatLabel>
                        <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>{showRewatches}</div>
                      </div>
                      {!isTv && showStatus === 'completed' && (
                        <button
                          className="btn btn-primary"
                          onClick={handleLogMovieRewatch}
                          disabled={logMovieRewatch.isPending}
                          style={{ alignSelf: 'center' }}
                        >
                          Log rewatch
                        </button>
                      )}
                    </div>
                  </section>
                )}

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

                {loggedIn && (
                  <div
                    style={{
                      display: 'flex',
                      alignItems: 'center',
                      gap: 10,
                      marginBottom: 14,
                      flexWrap: 'wrap',
                    }}
                  >
                    <span
                      style={{
                        fontSize: 11,
                        textTransform: 'uppercase',
                        letterSpacing: '0.08em',
                        color: 'var(--text-mute)',
                      }}
                    >
                      Season status
                    </span>
                    <div
                      style={{
                        display: 'flex',
                        background: 'var(--bg-card)',
                        border: '1px solid var(--border)',
                        borderRadius: 8,
                        padding: 2,
                        minWidth: 180,
                      }}
                    >
                      <select
                        value={seasonStatus}
                        onChange={(e) => handleSeasonStatusChange(e.target.value)}
                        style={{
                          flex: 1,
                          background: 'transparent',
                          border: 'none',
                          outline: 'none',
                          color: 'var(--text)',
                          fontFamily: 'inherit',
                          fontSize: 13,
                          fontWeight: 500,
                          padding: '6px 10px',
                          cursor: 'pointer',
                        }}
                      >
                        {!seasonStatus && <option value="">+ Add this season…</option>}
                        {STATUS_OPTIONS
                          .filter((opt) => opt.value !== 'completed' || seasonCanBeCompleted)
                          .map((opt) => (
                            <option key={opt.value} value={opt.value}>
                              {opt.label}
                            </option>
                          ))}
                      </select>
                    </div>
                  </div>
                )}

                {loggedIn && (
                  <section className="card" style={{ padding: 20, marginBottom: 16 }}>
                    <div
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 24,
                        flexWrap: 'wrap',
                      }}
                    >
                      <div>
                        <StatLabel>Season progress</StatLabel>
                        <div
                          style={{
                            fontSize: 20,
                            fontWeight: 600,
                            fontFamily: 'var(--font-mono)',
                            letterSpacing: '-0.02em',
                          }}
                        >
                          {seasonWatched}{' '}
                          <span style={{ color: 'var(--text-mute)' }}>/ {seasonTotal || '—'}</span>
                        </div>
                        <div
                          style={{
                            width: 220,
                            height: 4,
                            background: 'var(--bg-hover)',
                            borderRadius: 2,
                            marginTop: 8,
                            overflow: 'hidden',
                          }}
                        >
                          <div
                            style={{
                              width: `${seasonTotal ? (seasonWatched / seasonTotal) * 100 : 0}%`,
                              height: '100%',
                              background: 'var(--accent)',
                            }}
                          />
                        </div>
                      </div>
                      <div>
                        <StatLabel>Season score</StatLabel>
                        <StarInput value={seasonScore} onChange={handleSeasonScoreChange} />
                      </div>
                      <div>
                        <StatLabel>Started</StatLabel>
                        <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>
                          {formatStartedDate(seasonStartedAt)}
                        </div>
                      </div>
                      <div>
                        <StatLabel>Rewatches</StatLabel>
                        <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>{rewatchSeasonCount}</div>
                      </div>
                    </div>
                  </section>
                )}

                {loggedIn && (
                  <div
                    role="tablist"
                    aria-label="Episode progress mode"
                    style={{
                      display: 'inline-flex',
                      gap: 4,
                      background: 'var(--bg-card)',
                      padding: 3,
                      borderRadius: 8,
                      border: '1px solid var(--border-soft)',
                      marginBottom: 12,
                    }}
                  >
                    {([
                      ['first', 'First watch'],
                      ['rewatch', 'Rewatch'],
                    ] as const).map(([value, label]) => (
                      <button
                        key={value}
                        role="tab"
                        aria-selected={episodeMode === value}
                        onClick={() => setEpisodeMode(value)}
                        style={{
                          padding: '6px 12px',
                          fontSize: 12,
                          fontWeight: 600,
                          borderRadius: 6,
                          background: episodeMode === value ? 'var(--bg-hover)' : 'transparent',
                          color: episodeMode === value ? 'var(--text)' : 'var(--text-dim)',
                        }}
                      >
                        {label}
                      </button>
                    ))}
                  </div>
                )}

                {loggedIn && episodeMode === 'rewatch' && (
                  <section className="card" style={{ padding: 16, marginBottom: 12 }}>
                    {seasonReadyForRewatch ? (
                      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16 }}>
                        <div>
                          <StatLabel>Rewatch pass</StatLabel>
                          <div style={{ fontSize: 14, fontWeight: 600 }}>
                            {activeSeasonRewatch ? 'Rewatching' : 'Ready to rewatch'}
                          </div>
                        </div>
                        {!activeSeasonRewatch && (
                          <button
                            className="btn btn-primary"
                            onClick={() => startRewatch.mutate()}
                            disabled={startRewatch.isPending}
                          >
                            Start rewatch
                          </button>
                        )}
                      </div>
                    ) : (
                      <div style={{ color: 'var(--text-dim)', fontSize: 13 }}>
                        Complete this season before starting a rewatch.
                      </div>
                    )}
                  </section>
                )}

                <div className="card" style={{ overflow: 'hidden' }}>
                  {episodesQuery.isLoading && (
                    <div style={{ padding: 18, color: 'var(--text-dim)' }}>Loading season episodes…</div>
                  )}

                  {episodesQuery.isError && (
                    <div style={{ padding: 18, color: 'var(--text-dim)' }}>
                      Episodes are available in TMDB, but this season request failed.
                    </div>
                  )}

                  {episodes.map((episode, index) => {
                    const rewatchMode = loggedIn && episodeMode === 'rewatch';
                    const watched = rewatchMode
                      ? rewatchWatchedSet.has(episode.episodeNumber)
                      : watchedSet.has(episode.episodeNumber);
                    const unaired = isEpisodeUnaired(episode.airDate, now);
                    const interactive = loggedIn && !unaired && (!rewatchMode || activeSeasonRewatch);
                    return (
                      <div
                        key={episode.id}
                        onClick={
                          interactive
                            ? () => {
                                if (rewatchMode) {
                                  setRewatchEpisodeWatched.mutate({
                                    episodeNumber: episode.episodeNumber,
                                    watched: !watched,
                                  });
                                  return;
                                }
                                setEpisodeWatched.mutate({
                                  episodeNumber: episode.episodeNumber,
                                  watched: !watched,
                                });
                              }
                            : undefined
                        }
                        onKeyDown={
                          interactive
                            ? (event) => {
                                if (event.key !== 'Enter' && event.key !== ' ') return;
                                event.preventDefault();
                                if (rewatchMode) {
                                  setRewatchEpisodeWatched.mutate({
                                    episodeNumber: episode.episodeNumber,
                                    watched: !watched,
                                  });
                                  return;
                                }
                                setEpisodeWatched.mutate({
                                  episodeNumber: episode.episodeNumber,
                                  watched: !watched,
                                });
                              }
                            : undefined
                        }
                        title={
                          unaired
                            ? 'This episode has not aired yet'
                            : rewatchMode && !activeSeasonRewatch
                              ? 'Start a rewatch pass first'
                              : undefined
                        }
                        style={{
                          display: 'flex',
                          alignItems: 'center',
                          gap: 14,
                          padding: '12px 16px',
                          borderBottom: index < episodes.length - 1 ? '1px solid var(--border-soft)' : 'none',
                          cursor: !interactive && loggedIn ? 'not-allowed' : interactive ? 'pointer' : 'default',
                          opacity: unaired ? 0.55 : loggedIn && !watched ? 0.92 : 1,
                        }}
                      >
                        {loggedIn && (
                          <button
                            type="button"
                            aria-label={
                              rewatchMode
                                ? `Mark episode ${episode.episodeNumber} rewatched`
                                : `Mark episode ${episode.episodeNumber} watched`
                            }
                            disabled={!interactive}
                            onClick={(event) => {
                              event.stopPropagation();
                              if (!interactive) return;
                              if (rewatchMode) {
                                setRewatchEpisodeWatched.mutate({
                                  episodeNumber: episode.episodeNumber,
                                  watched: !watched,
                                });
                                return;
                              }
                              setEpisodeWatched.mutate({
                                episodeNumber: episode.episodeNumber,
                                watched: !watched,
                              });
                            }}
                            style={{
                              width: 22,
                              height: 22,
                              borderRadius: 6,
                              border: `1.5px solid ${watched ? 'var(--accent)' : 'var(--border)'}`,
                              background: watched ? 'var(--accent)' : 'transparent',
                              display: 'inline-flex',
                              alignItems: 'center',
                              justifyContent: 'center',
                              flexShrink: 0,
                              cursor: interactive ? 'pointer' : 'not-allowed',
                              padding: 0,
                            }}
                          >
                            {watched && (
                              <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#1a1409" strokeWidth="3">
                                <path d="m5 12 5 5L20 7" />
                              </svg>
                            )}
                          </button>
                        )}
                        <div
                          style={{
                            fontFamily: 'var(--font-mono)',
                            fontSize: 12,
                            color: 'var(--text-mute)',
                            width: 36,
                          }}
                        >
                          {String(episode.episodeNumber).padStart(2, '0')}
                        </div>
                        <div
                          style={{
                            width: 92,
                            height: 52,
                            borderRadius: 6,
                            overflow: 'hidden',
                            background: 'var(--bg-hover)',
                            flexShrink: 0,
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
                        <div style={{ flex: 1, minWidth: 0 }}>
                          <div
                            style={{
                              fontSize: 14,
                              fontWeight: 600,
                              color: loggedIn && !watched ? 'var(--text-dim)' : 'var(--text)',
                            }}
                          >
                            {episode.title}
                          </div>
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
                            minWidth: 48,
                          }}
                        >
                          {formatRating10(episode.rating10)}
                        </div>
                      </div>
                    );
                  })}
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
              <section style={{ marginBottom: 32 }}>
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

            <CommunityReviewsSection
              reviews={reviewsQuery.data?.content || []}
              isLoading={reviewsQuery.isLoading}
              isError={reviewsQuery.isError}
            />
          </main>
        </div>
      </div>
    </div>
  );
}

function StatLabel({ children }: { children: React.ReactNode }) {
  return (
    <div
      style={{
        fontSize: 11,
        textTransform: 'uppercase',
        letterSpacing: '0.08em',
        color: 'var(--text-mute)',
        marginBottom: 6,
      }}
    >
      {children}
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

function CommunityReviewsSection({
  reviews,
  isLoading,
  isError,
}: {
  reviews: MediaReview[];
  isLoading: boolean;
  isError: boolean;
}) {
  return (
    <section>
      <div className="section-head">
        <h2>Community reviews</h2>
      </div>
      {isLoading ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>Loading reviews…</div>
      ) : isError ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          Community reviews couldn't be loaded right now.
        </div>
      ) : reviews.length === 0 ? (
        <div className="card" style={{ padding: 18, color: 'var(--text-dim)' }}>
          No community reviews yet. Be the first to share your take.
        </div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
          {reviews.map((r) => (
            <div key={r.id} className="card" style={{ padding: 18 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10 }}>
                <Avatar name={r.username} imageUrl={r.avatarUrl} hue={(r.id * 47) % 360} size={32} />
                <div style={{ flex: 1 }}>
                  <div style={{ fontSize: 13, fontWeight: 600 }}>{r.username}</div>
                  <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>{r.timeAgo}</div>
                </div>
                <div
                  style={{
                    fontSize: 16,
                    fontWeight: 600,
                    color: 'var(--accent)',
                    fontFamily: 'var(--font-mono)',
                  }}
                >
                  {r.score10}/10
                </div>
              </div>
              <p style={{ margin: 0, fontSize: 13.5, lineHeight: 1.55, textWrap: 'pretty' }}>{r.body}</p>
              <div style={{ display: 'flex', gap: 16, marginTop: 12, fontSize: 12, color: 'var(--text-mute)' }}>
                <button style={{ display: 'inline-flex', alignItems: 'center', gap: 6, color: 'inherit' }}>
                  <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M20.84 4.61a5.5 5.5 0 0 0-7.78 0L12 5.67l-1.06-1.06a5.5 5.5 0 0 0-7.78 7.78l1.06 1.06L12 21.23l7.78-7.78 1.06-1.06a5.5 5.5 0 0 0 0-7.78z" />
                  </svg>
                  {r.likes}
                </button>
                <button style={{ color: 'inherit' }}>Reply</button>
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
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
