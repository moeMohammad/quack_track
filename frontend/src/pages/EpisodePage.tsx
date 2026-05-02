import { Link, useParams } from 'react-router-dom';
import { useMe } from '../auth/queryHooks';
import { useEpisodeDetail, useMediaDetail } from '../catalog/queryHooks';
import { formatRating10, isMediaType, tmdbImageUrl } from '../catalog/utils';
import { isEpisodeUnaired } from '../library/airDates';
import { useEpisodeProgress, useSetEpisodeWatched } from '../library/queryHooks';
import { ReviewSection } from '../reviews/ReviewSection';
import type { MediaType } from '../types';
import { posterHatch } from '../utils';

export function EpisodePage() {
  const params = useParams();
  const mediaType = isMediaType(params.mediaType) ? params.mediaType : null;
  const tmdbId = params.tmdbId ? Number(params.tmdbId) : null;
  const seasonNumber = params.seasonNumber ? Number(params.seasonNumber) : null;
  const episodeNumber = params.episodeNumber ? Number(params.episodeNumber) : null;

  const mediaQuery = useMediaDetail(mediaType, tmdbId);
  const episodeQuery = useEpisodeDetail(mediaType, tmdbId, seasonNumber, episodeNumber);
  const me = useMe();
  const progressQuery = useEpisodeProgress(mediaType, tmdbId, seasonNumber);
  const setEpisodeWatched = useSetEpisodeWatched(mediaType as MediaType, tmdbId as number, seasonNumber ?? 0);
  const detail = mediaQuery.data;
  const episode = episodeQuery.data;
  const stillUrl = tmdbImageUrl(episode?.stillPath, 'w780');

  if (mediaType !== 'tv' || !tmdbId || !seasonNumber || !episodeNumber) {
    return <EpisodeState title="That episode page does not exist." />;
  }

  if (mediaQuery.isLoading || episodeQuery.isLoading) {
    return <EpisodeState title="Loading episode…" />;
  }

  if (mediaQuery.isError || episodeQuery.isError || !detail || !episode) {
    return <EpisodeState title="We could not load that episode." />;
  }

  const loggedIn = Boolean(me.data);
  const watched = Boolean(
    progressQuery.data?.episodes.some((entry) => entry.episodeNumber === episodeNumber && entry.watched),
  );
  const unaired = isEpisodeUnaired(episode.airDate);
  const progressDisabled = !loggedIn || unaired || progressQuery.isLoading || setEpisodeWatched.isPending;

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80, maxWidth: 980 }}>
      <div style={{ marginBottom: 18, fontSize: 12, color: 'var(--text-mute)' }}>
        <Link to={`/media/tv/${tmdbId}`} style={{ color: 'var(--accent)', textDecoration: 'none', fontWeight: 700 }}>
          {detail.title}
        </Link>
        <span> / Season {seasonNumber} / Episode {episodeNumber}</span>
      </div>

      <div style={{ display: 'grid', gridTemplateColumns: '340px 1fr', gap: 28, alignItems: 'start' }}>
        <div
          className="card"
          style={{
            overflow: 'hidden',
            background: 'var(--bg-hover)',
            ...(!stillUrl ? posterHatch(210) : {}),
          }}
        >
          <div style={{ aspectRatio: '16 / 9' }}>
            {stillUrl && (
              <img
                src={stillUrl}
                alt={episode.title}
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
            )}
          </div>
        </div>

        <main style={{ minWidth: 0 }}>
          <div style={{ display: 'flex', gap: 8, marginBottom: 12, flexWrap: 'wrap' }}>
            <span className="pill">S{seasonNumber}</span>
            <span className="pill">E{episodeNumber}</span>
            <span className="pill">{episode.airDate || 'TBA'}</span>
          </div>
          <h1 style={{ margin: 0, fontSize: 34, letterSpacing: '-0.02em', lineHeight: 1.1 }}>
            {episode.title}
          </h1>
          <div style={{ display: 'flex', gap: 18, marginTop: 14, color: 'var(--text-dim)', fontSize: 13 }}>
            <span>{episode.runtime ? `${episode.runtime} min` : 'Runtime unknown'}</span>
            <span style={{ color: 'var(--accent)', fontFamily: 'var(--font-mono)', fontWeight: 700 }}>
              {formatRating10(episode.rating10)}
            </span>
          </div>
          <p style={{ margin: '20px 0 0', color: 'var(--text)', lineHeight: 1.7 }}>
            {episode.overview || 'TMDB did not provide an overview for this episode yet.'}
          </p>

          <div
            className="card"
            style={{
              marginTop: 22,
              padding: 14,
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              gap: 12,
              flexWrap: 'wrap',
            }}
          >
            <div>
              <div style={{ fontSize: 13, fontWeight: 700 }}>Episode progress</div>
              <div style={{ marginTop: 4, fontSize: 12, color: 'var(--text-dim)' }}>
                {unaired
                  ? 'This episode has not aired yet.'
                  : loggedIn
                    ? watched
                      ? 'Marked watched in your list.'
                      : 'Not watched yet.'
                    : 'Log in to track this episode.'}
              </div>
            </div>
            {loggedIn ? (
              <button
                type="button"
                className={watched || progressDisabled ? 'btn' : 'btn btn-primary'}
                aria-label={watched ? 'Mark episode unwatched' : 'Mark episode watched'}
                disabled={progressDisabled}
                onClick={() => {
                  if (progressDisabled) return;
                  setEpisodeWatched.mutate({ episodeNumber, watched: !watched });
                }}
                style={{
                  padding: '8px 12px',
                  fontSize: 12,
                  cursor: progressDisabled ? 'not-allowed' : 'pointer',
                  opacity: progressDisabled ? 0.58 : 1,
                }}
              >
                {watched ? 'Watched' : 'Mark watched'}
              </button>
            ) : (
              <Link to="/login" className="btn btn-primary" style={{ padding: '8px 12px', fontSize: 12 }}>
                Log in
              </Link>
            )}
          </div>
        </main>
      </div>

      {!unaired && (
        <div style={{ marginTop: 34 }}>
          <ReviewSection
            mediaType="tv"
            tmdbId={tmdbId}
            targetType="episode"
            seasonNumber={seasonNumber}
            episodeNumber={episodeNumber}
            title="Episode review"
          />
        </div>
      )}
    </div>
  );
}

function EpisodeState({ title }: { title: string }) {
  return (
    <div className="container" style={{ paddingTop: 40, paddingBottom: 80 }}>
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
      </div>
    </div>
  );
}
