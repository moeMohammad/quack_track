import { useEffect } from 'react';
import { Link, useLocation, useNavigate, useParams } from 'react-router-dom';
import { useMe } from '../auth/queryHooks';
import { useEpisodeDetail, useMediaDetail } from '../catalog/queryHooks';
import { formatRating10, isMediaType, mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { isEndOfSeasonEpisode } from '../catalog/episodeTypes';
import { isEpisodeUnaired } from '../library/airDates';
import { useEpisodeProgress, useSetEpisodeWatched } from '../library/queryHooks';
import { ReviewSection } from '../reviews/ReviewSection';
import { useReviews } from '../reviews/queryHooks';
import type { MediaType, MediaVariant } from '../types';
import { posterHatch } from '../utils';
import { buildMediaHrefFromTmdb, buildSpecialsHref, buildTvEpisodeHref, parseIdSlug } from '../routing/seoUrls';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildEpisodeJsonLd } from '../seo/jsonLd';
import { isPublicVisibility, reviewedMediaRobots } from '../seo/robots';
import { Seo } from '../seo/Seo';

interface EpisodePageProps {
  mediaTypeOverride?: MediaType;
  mediaVariantOverride?: MediaVariant;
}

export function EpisodePage({ mediaTypeOverride, mediaVariantOverride = 'main' }: EpisodePageProps = {}) {
  const params = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const mediaType = mediaTypeOverride ?? (isMediaType(params.mediaType) ? params.mediaType : null);
  const mediaVariant: MediaVariant = mediaTypeOverride === 'tv' ? mediaVariantOverride : 'main';
  const parsedMediaSlug = parseIdSlug(params.mediaSlug ?? params.tmdbId);
  const tmdbId = parsedMediaSlug?.id ?? null;
  const seasonNumber = mediaVariant === 'specials' ? 0 : params.seasonNumber !== undefined ? Number(params.seasonNumber) : null;
  const parsedEpisodeSlug = parseIdSlug(params.episodeSlug ?? params.episodeNumber);
  const episodeNumber = parsedEpisodeSlug?.id ?? null;
  const validSeasonNumber =
    seasonNumber !== null && Number.isInteger(seasonNumber) && seasonNumber >= 0;
  const selectedSeasonNumber = validSeasonNumber ? seasonNumber : null;

  const mediaQuery = useMediaDetail(mediaType, tmdbId);
  const episodeQuery = useEpisodeDetail(mediaType, tmdbId, selectedSeasonNumber, episodeNumber);
  const episodeReviewsQuery = useReviews(
    mediaType === 'tv' && tmdbId && selectedSeasonNumber !== null && episodeNumber
      ? {
          mediaType: 'tv',
          mediaVariant,
          tmdbId,
          targetType: 'episode',
          seasonNumber: selectedSeasonNumber,
          episodeNumber,
        }
      : null,
    'top',
  );
  const me = useMe();
  const progressQuery = useEpisodeProgress(mediaType, tmdbId, selectedSeasonNumber, mediaVariant);
  const setEpisodeWatched = useSetEpisodeWatched(mediaType as MediaType, tmdbId as number, selectedSeasonNumber ?? 0, mediaVariant);
  const detail = mediaQuery.data;
  const episode = episodeQuery.data;
  const stillUrl = tmdbImageUrl(episode?.stillPath, 'w780');
  const stillDimensions = tmdbImageDimensions('w780', 'backdrop');

  useEffect(() => {
    if (!detail || !episode || mediaType !== 'tv' || !tmdbId || selectedSeasonNumber === null || !episodeNumber) {
      return;
    }
    const canonicalPath = buildTvEpisodeHref(tmdbId, detail.title, selectedSeasonNumber, episodeNumber, episode.title);
    const current = `${location.pathname}${location.search}${location.hash}`;
    const canonical = `${canonicalPath}${location.hash}`;
    if (current !== canonical) {
      navigate(canonical, { replace: true });
    }
  }, [detail, episode, episodeNumber, location.hash, location.pathname, location.search, mediaType, mediaVariant, navigate, selectedSeasonNumber, tmdbId]);

  if (mediaType !== 'tv' || !tmdbId || selectedSeasonNumber === null || !episodeNumber) {
    return <EpisodeState title="That episode page does not exist." robots="noindex,noarchive" />;
  }

  if (mediaQuery.isLoading || episodeQuery.isLoading) {
    return <EpisodeState title="Loading episode…" />;
  }

  if (mediaQuery.isError || episodeQuery.isError || !detail || !episode) {
    return <EpisodeState title="We could not load that episode." robots="noindex,noarchive" />;
  }

  const loggedIn = Boolean(me.data);
  const watched = Boolean(
    progressQuery.data?.episodes.some((entry) => entry.episodeNumber === episodeNumber && entry.watched),
  );
  const unaired = isEpisodeUnaired(episode.airDate);
  const progressDisabled = !loggedIn || unaired || progressQuery.isLoading || setEpisodeWatched.isPending;
  const canonicalPath = buildTvEpisodeHref(tmdbId, detail.title, selectedSeasonNumber, episodeNumber, episode.title);
  const seoImageUrl = stillUrl || tmdbImageUrl(detail.posterPath, 'w500');
  const showPath = mediaVariant === 'specials'
    ? buildSpecialsHref(tmdbId, detail.title)
    : buildMediaHrefFromTmdb('tv', tmdbId, detail.title);
  const publicEpisodeReviews = (episodeReviewsQuery.data?.content ?? []).filter(
    (review) => isPublicVisibility(review.visibility) && review.body.trim().length > 0,
  );
  const episodeRobots = reviewedMediaRobots(publicEpisodeReviews.length);

  return (
    <main className="container page-shell" style={{ maxWidth: 980 }}>
      <Seo
        title={`${episode.title} - ${detail.title} ${selectedSeasonNumber === 0 ? 'Specials' : `S${selectedSeasonNumber}`} E${episodeNumber} | QuackTrack`}
        description={episode.overview}
        canonicalPath={canonicalPath}
        imageUrl={seoImageUrl}
        robots={episodeRobots}
        type="article"
      />
      <JsonLd
        items={[
          buildEpisodeJsonLd({
            episodeTitle: episode.title,
            overview: episode.overview,
            seasonNumber: selectedSeasonNumber,
            episodeNumber,
            showTitle: detail.title,
            showPath,
            canonicalPath,
            imageUrl: seoImageUrl,
          }),
          buildBreadcrumbJsonLd([
            { name: 'Home', path: '/' },
            { name: mediaVariant === 'specials' ? `${detail.title}: Specials` : detail.title, path: showPath },
            { name: episode.title, path: canonicalPath },
          ]),
        ]}
      />
      <div style={{ marginBottom: 18, fontSize: 12, color: 'var(--text-mute)' }}>
        <Link
          to={mediaVariant === 'specials' ? buildSpecialsHref(tmdbId, detail.title) : buildMediaHrefFromTmdb('tv', tmdbId, detail.title)}
          style={{ color: 'var(--accent)', textDecoration: 'none', fontWeight: 700 }}
        >
          {detail.title}
        </Link>
        <span> / {mediaVariant === 'specials' ? 'Specials' : `Season ${selectedSeasonNumber}`} / Episode {episodeNumber}</span>
      </div>

      <div className="episode-layout">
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
                alt={mediaImageAlt(episode.title, 'tv', 'still')}
                width={stillDimensions.width}
                height={stillDimensions.height}
                loading="eager"
                fetchPriority="high"
                decoding="async"
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
            )}
          </div>
        </div>

        <div style={{ minWidth: 0 }}>
          <div style={{ display: 'flex', gap: 8, marginBottom: 12, flexWrap: 'wrap' }}>
            <span className="pill">S{selectedSeasonNumber}</span>
            <span className="pill">E{episodeNumber}</span>
            <span className="pill">{episode.airDate || 'TBA'}</span>
            {isEndOfSeasonEpisode(episode.episodeType) && <span className="pill pill-accent">End of season</span>}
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
              {loggedIn && setEpisodeWatched.error && (
                <div role="alert" style={{ marginTop: 6, fontSize: 12, color: '#f2a4a4' }}>
                  Could not save your progress: {setEpisodeWatched.error.message}
                </div>
              )}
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
        </div>
      </div>

      {!unaired && (
        <div style={{ marginTop: 34 }}>
          <ReviewSection
          mediaType="tv"
          tmdbId={tmdbId}
          mediaVariant={mediaVariant}
          targetType="episode"
            seasonNumber={selectedSeasonNumber}
            episodeNumber={episodeNumber}
            title="Episode review"
          />
        </div>
      )}
    </main>
  );
}

function EpisodeState({ title, robots }: { title: string; robots?: string }) {
  return (
    <main className="container page-shell">
      {robots && <Seo title={`${title} | QuackTrack`} robots={robots} />}
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
      </div>
    </main>
  );
}
