import { useEffect, useMemo, useState } from 'react';
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { useMediaDetail, useSeasonEpisodes, useSpecialsDetail } from '../catalog/queryHooks';
import { useWatchProviders } from '../catalog/watchProviders';
import { WatchRegionSelect } from '../catalog/WatchRegionSelect';
import {
  formatRating10,
  getPersonHref,
  isMediaType,
  mediaImageAlt,
  tmdbImageDimensions,
  tmdbImageUrl,
} from '../catalog/utils';
import { Avatar } from '../components/Avatar';
import { StarInput } from '../components/StarInput';
import { posterHatch } from '../utils';
import { useMe } from '../auth/queryHooks';
import {
  useEpisodeProgress,
  useFollowingStatuses,
  useLibraryItem,
  useLogMovieRewatch,
  useNextAiredEpisode,
  useSeasonEntry,
  useSetEpisodeWatched,
  useSetRewatchEpisodeWatched,
  useSeasonRewatch,
  useStartSeasonRewatch,
  useToggleFavorite,
  useUpsertLibraryItem,
  useUpsertSeasonEntry,
  useRemoveLibraryItem,
} from '../library/queryHooks';
import { isCatalogDateReleased, isEpisodeUnaired, isTvEndedStatus, seasonHasPremiered } from '../library/airDates';
import { ReviewSection } from '../reviews/ReviewSection';
import type { LibraryStatus } from '../library/api';
import type { MediaType, MediaVariant } from '../types';
import { isEndOfSeasonEpisode } from '../catalog/episodeTypes';
import { CollectionPickerDialog } from '../collections/CollectionPickerDialog';
import { ConfirmDialog } from '../moderation/ConfirmDialog';
import { ShareCopyToast, type ShareCopyToastNotice } from '../moderation/ShareCopyToast';
import { shareOrCopyUrl } from '../moderation/share';
import { buildMediaHref, buildMediaHrefFromTmdb, buildSpecialsHref, buildTvEpisodeHref, buildUserHref, parseIdSlug } from '../routing/seoUrls';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildMediaJsonLd, buildReviewJsonLd } from '../seo/jsonLd';
import { isPublicVisibility, reviewedMediaRobots } from '../seo/robots';
import { Seo } from '../seo/Seo';
import { mediaSeoTitle, plainTextSummary } from '../seo/utils';
import { useReviews } from '../reviews/queryHooks';

const STATUS_OPTIONS: Array<{ value: LibraryStatus; label: string }> = [
  { value: 'watching', label: 'Watching' },
  { value: 'completed', label: 'Completed' },
  { value: 'planning', label: 'Planning' },
  { value: 'paused', label: 'Paused' },
  { value: 'dropped', label: 'Dropped' },
];

const STATUS_LABEL_MAP: Record<LibraryStatus, string> = {
  watching: 'Watching',
  completed: 'Completed',
  planning: 'Planning',
  paused: 'Paused',
  dropped: 'Dropped',
};

type SeasonSelection = {
  key: string;
  seasonNumber: number;
};

function formatStartedDate(value: string | null | undefined): string {
  if (!value) return '-';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '-';
  return date.toLocaleDateString(undefined, {
    year: 'numeric',
    month: 'short',
    day: 'numeric',
  });
}

function formatDateInputValue(value: string | null | undefined): string {
  if (!value) return '';
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return '';
  const year = String(date.getFullYear()).padStart(4, '0');
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function dateInputValueToIso(value: string): string | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})$/.exec(value.trim());
  if (!match) return null;
  const [, rawYear, rawMonth, rawDay] = match;
  const year = Number(rawYear);
  const month = Number(rawMonth);
  const day = Number(rawDay);
  const date = new Date(year, month - 1, day);
  if (
    Number.isNaN(date.getTime()) ||
    date.getFullYear() !== year ||
    date.getMonth() !== month - 1 ||
    date.getDate() !== day
  ) {
    return null;
  }
  return date.toISOString();
}

interface MediaPageProps {
  mediaTypeOverride?: MediaType;
  mediaVariantOverride?: MediaVariant;
}

export function MediaPage({ mediaTypeOverride, mediaVariantOverride = 'main' }: MediaPageProps = {}) {
  const params = useParams();
  const location = useLocation();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const mediaType = mediaTypeOverride ?? (isMediaType(params.mediaType) ? params.mediaType : null);
  const mediaVariant: MediaVariant = mediaTypeOverride === 'tv' ? mediaVariantOverride : 'main';
  const isTv = mediaType === 'tv';
  const isSpecialsPage = mediaVariant === 'specials';
  const parsedMediaSlug = parseIdSlug(params.mediaSlug ?? params.tmdbId);
  const tmdbId = parsedMediaSlug?.id ?? null;
  const seasonParam = searchParams.get('season');

  const me = useMe();
  const loggedIn = Boolean(me.data);
  const [collectionsOpen, setCollectionsOpen] = useState(false);
  const [shareNotice, setShareNotice] = useState<ShareCopyToastNotice | null>(null);
  const [clearConfirmOpen, setClearConfirmOpen] = useState(false);
  const [clearError, setClearError] = useState<string | null>(null);

  const mainDetailQuery = useMediaDetail(isSpecialsPage ? null : mediaType, tmdbId);
  const watchProvidersQuery = useWatchProviders(mediaType, tmdbId);
  const specialsDetailQuery = useSpecialsDetail(isSpecialsPage ? tmdbId : null);
  const detailQuery = isSpecialsPage ? specialsDetailQuery : mainDetailQuery;
  const detail = detailQuery.data;
  const mediaReviewsQuery = useReviews(
    mediaType && tmdbId
      ? {
          mediaType,
          mediaVariant,
          tmdbId,
          targetType: 'media',
          seasonNumber: null,
          episodeNumber: null,
        }
      : null,
    'top',
  );
  const seasonOneNumber = isSpecialsPage ? null : detail?.seasons?.find((season) => season.seasonNumber === 1)?.seasonNumber ?? null;
  const libraryQuery = useLibraryItem(mediaType, tmdbId, mediaVariant);
  const followingStatusesQuery = useFollowingStatuses(mediaType, tmdbId, mediaVariant);
  const libraryItem = libraryQuery.data;
  const showStatus = libraryItem?.status ?? '';

  const [manualSeasonSelection, setManualSeasonSelection] = useState<SeasonSelection | null>(null);
  const [autoSeasonSelection, setAutoSeasonSelection] = useState<SeasonSelection | null>(null);
  const [episodeMode, setEpisodeMode] = useState<'first' | 'rewatch'>('first');

  const seasonSelectionKey = detail ? `${mediaType}:${tmdbId}:${seasonParam ?? ''}:${detail.id}` : null;
  const hasExplicitSeasonParam = seasonParam !== null && seasonParam !== '';
  const explicitSelectedSeason = (() => {
    if (isSpecialsPage) {
      return 0;
    }
    if (detail?.seasons?.length) {
      const requestedSeason = hasExplicitSeasonParam ? Number(seasonParam) : NaN;
      const season = detail.seasons.find((entry) => entry.seasonNumber === requestedSeason);
      return season?.seasonNumber ?? null;
    }
    return null;
  })();
  const fallbackSelectedSeason = (() => {
    if (isSpecialsPage) {
      return 0;
    }
    if (!detail?.seasons?.length) {
      return null;
    }
    return detail.seasons.find((entry) => entry.seasonNumber === 1)?.seasonNumber ?? detail.seasons[0].seasonNumber;
  })();
  const shouldWaitForLibraryStatus =
    loggedIn && isTv && !isSpecialsPage && !hasExplicitSeasonParam && libraryQuery.isLoading;
  const shouldLoadContinuationSeason =
    loggedIn && isTv && !isSpecialsPage && !hasExplicitSeasonParam && showStatus === 'watching';
  const nextEpisodeQuery = useNextAiredEpisode(
    mediaType as MediaType,
    tmdbId as number,
    shouldLoadContinuationSeason,
    mediaVariant,
  );
  const continuationSelectedSeason = (() => {
    if (!detail?.seasons?.length) {
      return null;
    }
    const candidateSeason =
      nextEpisodeQuery.data?.nextEpisode?.seasonNumber ??
      nextEpisodeQuery.data?.lastWatched?.seasonNumber ??
      null;
    if (candidateSeason === null) {
      return null;
    }
    return detail.seasons.some((season) => season.seasonNumber === candidateSeason)
      ? candidateSeason
      : null;
  })();

  // Latch the continuation season once per media key during render so later
  // next-episode refetches don't move the selector under the user.
  if (
    shouldLoadContinuationSeason &&
    seasonSelectionKey !== null &&
    manualSeasonSelection?.key !== seasonSelectionKey &&
    autoSeasonSelection?.key !== seasonSelectionKey &&
    !nextEpisodeQuery.isLoading
  ) {
    const seasonNumber = continuationSelectedSeason ?? fallbackSelectedSeason;
    if (seasonNumber !== null) {
      setAutoSeasonSelection({ key: seasonSelectionKey, seasonNumber });
    }
  }

  const shouldWaitForContinuationSeason =
    shouldLoadContinuationSeason &&
    seasonSelectionKey !== null &&
    manualSeasonSelection?.key !== seasonSelectionKey &&
    autoSeasonSelection?.key !== seasonSelectionKey &&
    nextEpisodeQuery.data === undefined &&
    !nextEpisodeQuery.isError;
  const selectedSeason =
    seasonSelectionKey && manualSeasonSelection?.key === seasonSelectionKey
      ? manualSeasonSelection.seasonNumber
      : explicitSelectedSeason !== null
        ? explicitSelectedSeason
        : seasonSelectionKey && autoSeasonSelection?.key === seasonSelectionKey
          ? autoSeasonSelection.seasonNumber
          : shouldWaitForLibraryStatus || shouldWaitForContinuationSeason
            ? null
            : fallbackSelectedSeason;

  const episodesQuery = useSeasonEpisodes(mediaType, tmdbId, selectedSeason);
  const upsertLibrary = useUpsertLibraryItem(mediaType as MediaType, tmdbId as number, mediaVariant);
  const favoriteMutation = useToggleFavorite(mediaType as MediaType, tmdbId as number, mediaVariant);
  const clearLibraryMutation = useRemoveLibraryItem(mediaType as MediaType, tmdbId as number, mediaVariant);
  const logMovieRewatch = useLogMovieRewatch(mediaType as MediaType, tmdbId as number);
  const progressQuery = useEpisodeProgress(mediaType, tmdbId, selectedSeason, mediaVariant);
  const setEpisodeWatched = useSetEpisodeWatched(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
    mediaVariant,
  );
  const rewatchQuery = useSeasonRewatch(
    mediaType,
    tmdbId,
    episodeMode === 'rewatch' ? selectedSeason : null,
    mediaVariant,
  );
  const startRewatch = useStartSeasonRewatch(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
    mediaVariant,
  );
  const setRewatchEpisodeWatched = useSetRewatchEpisodeWatched(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
    mediaVariant,
  );
  const seasonEntryQuery = useSeasonEntry(mediaType, tmdbId, selectedSeason, mediaVariant);
  const seasonOneEntryQuery = useSeasonEntry(
    mediaType,
    tmdbId,
    !libraryItem?.startedAt ? seasonOneNumber : null,
  );
  const upsertSeason = useUpsertSeasonEntry(
    mediaType as MediaType,
    tmdbId as number,
    selectedSeason ?? 0,
    mediaVariant,
  );

  useEffect(() => {
    if (!detail || !mediaType || !tmdbId) {
      return;
    }
    const canonicalPath = buildMediaHrefFromTmdb(mediaType, tmdbId, detail.parentTitle ?? detail.title, mediaVariant);
    const current = `${location.pathname}${location.search}${location.hash}`;
    const canonical = `${canonicalPath}${location.search}${location.hash}`;
    if (current !== canonical) {
      navigate(canonical, { replace: true });
    }
  }, [detail, location.hash, location.pathname, location.search, mediaType, mediaVariant, navigate, tmdbId]);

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
  const backdropDimensions = tmdbImageDimensions('w780', 'backdrop');
  const posterDimensions = tmdbImageDimensions('w500', 'poster');
  const episodeStillDimensions = tmdbImageDimensions('w185', 'backdrop');

  if (!mediaType || !tmdbId) {
    return <InvalidState title="That media page doesn't exist." />;
  }

  if (detailQuery.isLoading) {
    return <CenteredState title="Loading title page…" description="Pulling the latest catalog details from TMDB." />;
  }

  if (detailQuery.isError || !detail || !detail.title) {
    return (
      <CenteredState
        title="We couldn't load that title."
        description="The TMDB detail request failed, so the page doesn't have enough data to render yet."
        robots="noindex,noarchive"
      />
    );
  }

  const canonicalPath = buildMediaHrefFromTmdb(mediaType, tmdbId, detail.parentTitle ?? detail.title, mediaVariant);
  const selectedSeasonDetail =
    isTv && selectedSeason !== null
      ? detail.seasons.find((season) => season.seasonNumber === selectedSeason) ?? null
      : null;
  const selectedSeasonMetricLabel = selectedSeasonDetail
    ? isSpecialsPage ? 'Specials' : `Season ${selectedSeasonDetail.seasonNumber}`
    : 'Season';

  const infoPairs: Array<[string, string]> = [
    ['Status', detail.status || 'Unknown'],
    ['Runtime', detail.runtime ? `${detail.runtime} min` : '—'],
    ['Seasons', detail.seasonCount ? String(detail.seasonCount) : '—'],
    ['Episodes', detail.episodeCount ? String(detail.episodeCount) : '—'],
    ['Studio', detail.networkOrStudio || '—'],
    ['Country', detail.country || '—'],
    ['Rated', detail.certification || '—'],
  ];

  const episodes = episodesQuery.data || [];
  const seasonWatched = watchedSet.size;
  const seasonTotal = episodes.length;
  const now = new Date();
  const mediaHasReleased = isCatalogDateReleased(detail.releaseDate, now);
  const showCanBeCompleted = isTv ? isTvEndedStatus(detail.status) : mediaHasReleased;
  const hasUnairedEpisode = episodes.some((ep) => isEpisodeUnaired(ep.airDate, now));
  const seasonCanBeCompleted = !hasUnairedEpisode && episodes.length > 0;
  const seasonEntry = seasonEntryQuery.data;
  const seasonStatus = seasonEntry?.status ?? '';
  const seasonScore = seasonEntry?.score ?? 0;
  const seasonStartedAt = seasonEntry?.startedAt;
  const seasonCompletedAt = seasonEntry?.completedAt;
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
  const seasonDateIsCompleted = Boolean(seasonEntry?.isCompleted || seasonEntry?.status === 'completed');
  const activeSeasonRewatch = rewatchQuery.data?.status === 'active';
  const rewatchSeasonCount = rewatchQuery.data?.seasonRewatches ?? seasonRewatches;
  const showScore = libraryItem?.score ?? 0;
  const showStartedAt = libraryItem?.startedAt ?? seasonOneEntryQuery.data?.startedAt;
  const showStartedDateEditable = Boolean(showStatus) && showStatus !== 'planning';
  const showStartedStatValue = showStatus === 'planning' ? null : showStartedAt;
  const showCompletedAt = libraryItem?.completedAt;
  const showRewatches = libraryItem?.rewatches ?? 0;
  const isFavorite = libraryItem?.favorite ?? false;
  const mediaUnavailableReason = mediaHasReleased
    ? null
    : isTv
      ? 'This show has not premiered yet.'
      : 'This movie has not been released yet.';
  const selectedSeasonPremiered = !isTv || selectedSeason === null
    ? true
    : seasonHasPremiered(selectedSeasonDetail, episodes, now);
  const seasonUnavailableReason = selectedSeasonPremiered
    ? null
    : isSpecialsPage
      ? 'These specials have not premiered yet.'
      : 'This season has not premiered yet.';
  const mediaRatingDisabledReason = isSpecialsPage ? seasonUnavailableReason : mediaUnavailableReason;
  const seasonRatingDisabledReason = seasonUnavailableReason;
  const episodeSaveError =
    (episodeMode === 'rewatch' ? setRewatchEpisodeWatched.error : setEpisodeWatched.error)?.message ?? null;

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
    if (mediaRatingDisabledReason) return;
    upsertLibrary.mutate(
      { score: value },
      {
        onError: (err) => {
          const message = err instanceof Error ? err.message : 'Could not save rating';
          window.alert(message);
        },
      },
    );
  };

  const handleShowStartedDateChange = (value: string) => {
    if (!showStartedDateEditable) return;
    const startedAt = dateInputValueToIso(value);
    if (!startedAt) return;
    upsertLibrary.mutate({ startedAt });
  };

  const handleShowCompletedDateChange = (value: string) => {
    if (showStatus !== 'completed') return;
    const completedAt = dateInputValueToIso(value);
    if (!completedAt) return;
    upsertLibrary.mutate({ completedAt });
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
    if (seasonRatingDisabledReason) return;
    upsertSeason.mutate(
      { score: value },
      {
        onError: (err) => {
          const message = err instanceof Error ? err.message : 'Could not save season rating';
          window.alert(message);
        },
      },
    );
  };

  const handleSeasonStartedDateChange = (value: string) => {
    if (!isTv || selectedSeason === null) return;
    const startedAt = dateInputValueToIso(value);
    if (!startedAt) return;
    upsertSeason.mutate({ startedAt });
  };

  const handleSeasonCompletedDateChange = (value: string) => {
    if (!isTv || selectedSeason === null || !seasonDateIsCompleted) return;
    const completedAt = dateInputValueToIso(value);
    if (!completedAt) return;
    upsertSeason.mutate({ completedAt });
  };

  const handleShare = async () => {
    if (!detail) return;
    const result = await shareOrCopyUrl(detail.title, `${canonicalPath}${location.search}${location.hash}`);
    setShareNotice((current) => (result === 'shared' ? null : { id: (current?.id ?? 0) + 1, result }));
  };

  const openClearConfirm = () => {
    setClearError(null);
    setClearConfirmOpen(true);
  };

  const closeClearConfirm = () => {
    if (clearLibraryMutation.isPending) return;
    setClearConfirmOpen(false);
    setClearError(null);
  };

  const confirmClear = () => {
    setClearError(null);
    clearLibraryMutation.mutate(undefined, {
      onSuccess: () => {
        setClearConfirmOpen(false);
      },
      onError: (err) => {
        setClearError(err instanceof Error ? err.message : 'Could not clear this title');
      },
    });
  };

  const clearConfirmMessage = `This will remove this ${isTv ? 'show' : 'movie'} from your list and delete all progress, including watched episodes, completed seasons, scores, dates, favorites, and rewatches.`;
  const seoTitle = isSpecialsPage
    ? `${detail.parentTitle ?? detail.title}: Specials - Reviews & Watchlist | QuackTrack`
    : mediaSeoTitle(detail.title, detail.releaseYear);
  const seoDescription = plainTextSummary(
    detail.overview,
    `Track ${detail.title} on QuackTrack. View cast, ratings, community reviews, and watchlist details.`,
  );
  const seoImageUrl = posterUrl ?? backdropUrl;
  const publicMediaReviews = (mediaReviewsQuery.data?.content ?? []).filter(
    (review) => isPublicVisibility(review.visibility) && review.body.trim().length > 0,
  );
  const mediaRobots = reviewedMediaRobots(publicMediaReviews.length);
  const mediaJsonLd = buildMediaJsonLd(detail, {
    canonicalPath,
    imageUrl: seoImageUrl,
    review: publicMediaReviews.length > 0 ? publicMediaReviews.slice(0, 6).map(buildReviewJsonLd) : undefined,
  });
  const breadcrumbJsonLd = buildBreadcrumbJsonLd([
    { name: 'Home', path: '/' },
    { name: 'Browse', path: '/browse' },
    { name: detail.title, path: canonicalPath },
  ]);

  return (
    <main>
      <Seo
        title={seoTitle}
        description={seoDescription}
        canonicalPath={canonicalPath}
        imageUrl={seoImageUrl}
        robots={mediaRobots}
      />
      <JsonLd items={[mediaJsonLd, breadcrumbJsonLd]} />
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
            alt={mediaImageAlt(detail.title, mediaType, 'backdrop')}
            width={backdropDimensions.width}
            height={backdropDimensions.height}
            loading="eager"
            fetchPriority="high"
            decoding="async"
            style={{
              position: 'absolute',
              inset: 0,
              width: '100%',
              height: '100%',
              objectFit: 'cover',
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
        <div className="media-detail-layout">
          <aside className="media-sidebar">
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
                    alt={mediaImageAlt(detail.title, mediaType)}
                    width={posterDimensions.width}
                    height={posterDimensions.height}
                    loading="eager"
                    fetchPriority={backdropUrl ? undefined : 'high'}
                    decoding="async"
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
                    aria-label="Library status"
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
                  display: 'grid',
                  gridTemplateColumns: loggedIn ? 'minmax(0, 1fr) 42px 42px' : '1fr',
                  gap: 6,
                  marginTop: loggedIn ? 8 : 0,
                }}
              >
                {loggedIn && (
                  <button
                    className="btn"
                    onClick={() => favoriteMutation.mutate()}
                    style={{
                      minWidth: 0,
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
                  onClick={() => void handleShare()}
                  style={
                    loggedIn
                      ? { padding: '9px 10px', width: 42, justifyContent: 'center' }
                      : { justifyContent: 'center' }
                  }
                  aria-label="Share"
                >
                  <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M4 12v8a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-8M16 6l-4-4-4 4M12 2v13" />
                  </svg>
                  {!loggedIn && <span style={{ marginLeft: 6 }}>Share</span>}
                </button>
                {loggedIn && (
                  <button
                    className="btn media-clear-button"
                    type="button"
                    onClick={openClearConfirm}
                    disabled={clearLibraryMutation.isPending}
                    aria-label="Clear"
                    title="Clear"
                    style={{
                      minWidth: 0,
                      width: 42,
                      justifyContent: 'center',
                      padding: '9px 10px',
                      color: 'var(--text-dim)',
                    }}
                  >
                    <ClearIcon />
                  </button>
                )}
                {loggedIn && (
                  <button
                    className="btn"
                    type="button"
                    onClick={() => setCollectionsOpen(true)}
                    style={{ gridColumn: '1 / -1', justifyContent: 'center', minWidth: 0 }}
                  >
                    <FolderIcon />
                    Collections
                  </button>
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
                    {formatRating10(detail.communityRating10)}
                  </span>
                </div>
                <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12 }}>
                  <span style={{ color: 'var(--text-mute)', fontSize: 12 }}>Votes</span>
                  <span style={{ fontWeight: 700, fontFamily: 'var(--font-mono)' }}>
                    {(detail.communityRatingCount ?? 0).toLocaleString()}
                  </span>
                </div>
              </div>
            </div>

            <div className="card media-watch-card" style={{ padding: 18, marginTop: 16, gridColumn: '1 / -1' }}>
              <div style={{ display: 'grid', gap: 10, fontSize: 12.5 }}>
                <div style={{ display: 'flex', justifyContent: 'space-between', gap: 12, alignItems: 'center' }}>
                  <span style={{ color: 'var(--text-mute)' }}>Your country</span>
                  <WatchRegionSelect
                    region={watchProvidersQuery.data?.region}
                    isLoading={watchProvidersQuery.isLoading}
                  />
                </div>
                <p style={{ margin: 0, fontSize: 11, color: 'var(--text-mute)', lineHeight: 1.45 }}>
                  Pick your country if streaming options look wrong. We remember your choice on this device.
                </p>
              </div>

              <div style={{ borderTop: '1px solid var(--border-soft)', marginTop: 16, paddingTop: 16 }}>
                <div style={{ color: 'var(--text-mute)', fontSize: 12, marginBottom: 10 }}>Where to watch</div>
                {watchProvidersQuery.isLoading ? (
                  <p style={{ margin: 0, fontSize: 12, color: 'var(--text-mute)' }}>Loading availability…</p>
                ) : watchProvidersQuery.isError ? (
                  <p style={{ margin: 0, fontSize: 12, color: 'var(--text-mute)' }}>
                    Streaming availability is unavailable right now.
                  </p>
                ) : (watchProvidersQuery.data?.flatrate?.length ?? 0) === 0 ? (
                  <p style={{ margin: 0, fontSize: 12, color: 'var(--text-mute)' }}>
                    Not available to stream in your region.
                  </p>
                ) : (
                  <div style={{ display: 'grid', gap: 8 }}>
                    {watchProvidersQuery.data?.flatrate?.map((provider) => {
                      const logoUrl = tmdbImageUrl(provider.logoPath, 'w45');
                      return (
                        <div
                          key={provider.providerId}
                          style={{ display: 'flex', alignItems: 'center', gap: 10, justifyContent: 'flex-start' }}
                        >
                          {logoUrl ? (
                            <img
                              src={logoUrl}
                              alt=""
                              width={28}
                              height={28}
                              loading="lazy"
                              decoding="async"
                              style={{ borderRadius: 6, objectFit: 'contain', background: 'var(--bg-soft)', flexShrink: 0 }}
                            />
                          ) : null}
                          <span style={{ fontWeight: 600, fontSize: 12.5 }}>{provider.name}</span>
                        </div>
                      );
                    })}
                  </div>
                )}
              </div>
            </div>

            {loggedIn && (followingStatusesQuery.data?.length ?? 0) > 0 && (
              <div className="card media-following-card" style={{ padding: 18, marginTop: 16, gridColumn: '1 / -1' }}>
                <div style={{ color: 'var(--text-mute)', fontSize: 12, marginBottom: 10 }}>Following</div>
                <div className="media-following-list">
                  {followingStatusesQuery.data!.map((person) => (
                    <Link
                      key={person.userId}
                      to={buildUserHref(person.username)}
                      className="media-following-row"
                    >
                      <Avatar name={person.username} imageUrl={person.avatarUrl} size={28} />
                      <span className="media-following-name">{person.username}</span>
                      <span className="media-following-status">
                        <span className={`media-following-status-dot status-${person.status}`} aria-hidden="true" />
                        <span>{STATUS_LABEL_MAP[person.status] ?? person.status}</span>
                      </span>
                    </Link>
                  ))}
                </div>
              </div>
            )}
          </aside>

          <div style={{ minWidth: 0 }}>
            <div style={{ marginTop: 32, marginBottom: 28 }}>
              <div style={{ display: 'flex', alignItems: 'center', gap: 10, marginBottom: 10, flexWrap: 'wrap' }}>
                <span className="pill pill-accent">{(detail.mediaType ?? mediaType).toUpperCase()}</span>
                <span className="pill">{detail.status || 'Catalog'}</span>
                <span style={{ fontSize: 12, color: 'var(--text-mute)', fontFamily: 'var(--font-mono)' }}>
                  {detail.releaseYear || 'TBA'}
                </span>
              </div>

              <h1 className="media-title">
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
              <div className="media-overview-grid">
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
                  {isTv && selectedSeasonDetail ? (
                    <>
                      <MetricCard
                        label={`${selectedSeasonMetricLabel} TMDB`}
                        value={formatRating10(selectedSeasonDetail.rating10)}
                        accent
                      />
                      <MetricCard
                        label={`${selectedSeasonMetricLabel} Community`}
                        value={formatRating10(selectedSeasonDetail.communityRating10)}
                      />
                      <MetricCard
                        label={`${selectedSeasonMetricLabel} Votes`}
                        value={(selectedSeasonDetail.communityRatingCount ?? 0).toLocaleString()}
                      />
                    </>
                  ) : (
                    <>
                      <MetricCard label="TMDB" value={formatRating10(detail.rating10)} accent />
                      <MetricCard label="Community" value={formatRating10(detail.communityRating10)} />
                      <MetricCard label="Votes" value={(detail.communityRatingCount ?? 0).toLocaleString()} />
                    </>
                  )}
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
                    <StarInput
                      value={showScore}
                      onChange={handleShowScoreChange}
                      disabled={Boolean(mediaRatingDisabledReason)}
                      title={mediaRatingDisabledReason ?? undefined}
                    />
                    {mediaRatingDisabledReason && (
                      <div style={{ marginTop: 6, color: 'var(--text-mute)', fontSize: 11 }}>
                        {mediaRatingDisabledReason}
                      </div>
                    )}
                    {!isTv && detail.nextMovie && (
                      <Link
                        to={buildMediaHref(detail.nextMovie)}
                        aria-label={`Next movie ${detail.nextMovie.title}`}
                        style={{
                          display: 'inline-flex',
                          alignItems: 'center',
                          gap: 8,
                          marginTop: 10,
                          maxWidth: '100%',
                          color: 'var(--text)',
                          textDecoration: 'none',
                          fontSize: 13,
                        }}
                      >
                        <span style={{ color: 'var(--text-mute)' }}>Next movie</span>
                        <span
                          style={{
                            color: 'var(--accent)',
                            fontWeight: 600,
                            minWidth: 0,
                            overflow: 'hidden',
                            textOverflow: 'ellipsis',
                            whiteSpace: 'nowrap',
                          }}
                        >
                          {detail.nextMovie.title}
                        </span>
                      </Link>
                    )}
                  </div>
                  {isTv ? (
                    <>
                      <EditableDateStat
                        label="Started"
                        value={showStartedStatValue}
                        editable={showStartedDateEditable}
                        inputLabel="Show started date"
                        onChange={handleShowStartedDateChange}
                      />
                      <EditableDateStat
                        label="Completed"
                        value={showCompletedAt}
                        editable={showStatus === 'completed'}
                        inputLabel="Show completed date"
                        onChange={handleShowCompletedDateChange}
                      />
                    </>
                  ) : (
                    <EditableDateStat
                      label="Watched at"
                      value={showCompletedAt}
                      editable={showStatus === 'completed'}
                      inputLabel="Movie watched date"
                      onChange={handleShowCompletedDateChange}
                    />
                  )}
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

            {!isSpecialsPage && isTv && detail.specials && (
              <section className="card" style={{ padding: 16, marginBottom: 28 }}>
                <Link
                  to={buildSpecialsHref(tmdbId, detail.title)}
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    gap: 14,
                    color: 'inherit',
                    textDecoration: 'none',
                  }}
                >
                  <div
                    style={{
                      width: 54,
                      height: 80,
                      borderRadius: 6,
                      overflow: 'hidden',
                      background: 'var(--bg-hover)',
                      flexShrink: 0,
                      ...(!detail.specials.posterPath ? posterHatch(210) : {}),
                    }}
                  >
                    {detail.specials.posterPath ? (
                      <img
                        src={tmdbImageUrl(detail.specials.posterPath, 'w185') || undefined}
                        alt={mediaImageAlt(`${detail.title}: Specials`, 'tv')}
                        width={185}
                        height={278}
                        loading="lazy"
                        decoding="async"
                        style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
                      />
                    ) : null}
                  </div>
                  <div style={{ minWidth: 0, flex: 1 }}>
                    <h2 style={{ margin: 0, fontSize: 18, fontWeight: 700 }}>
                      {detail.title}: Specials
                    </h2>
                    <div style={{ marginTop: 4, color: 'var(--text-dim)', fontSize: 13 }}>
                      {detail.specials.episodeCount.toLocaleString()} special episode{detail.specials.episodeCount === 1 ? '' : 's'}
                      {detail.specials.rating10 ? ` · ${formatRating10(detail.specials.rating10)} TMDB` : ''}
                    </div>
                  </div>
                  <span className="btn" style={{ pointerEvents: 'none' }}>Open</span>
                </Link>
              </section>
            )}

            {detail.mediaType === 'tv' && detail.seasons.length > 0 && (
              <section style={{ marginBottom: 32 }}>
                <div
                  style={{
                    display: 'flex',
                    alignItems: 'center',
                    justifyContent: 'space-between',
                    gap: 16,
                    marginBottom: 14,
                  }}
                >
                  <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600, flexShrink: 0 }}>
                    {isSpecialsPage ? 'Special episodes' : 'Episodes'}
                  </h2>
                  {!isSpecialsPage && (
                    <div
                      style={{
                        display: 'flex',
                        gap: 4,
                        background: 'var(--bg-card)',
                        padding: 3,
                        borderRadius: 10,
                        border: '1px solid var(--border-soft)',
                        flex: '1 1 auto',
                        flexWrap: 'nowrap',
                        minWidth: 0,
                        overflowX: 'auto',
                        scrollbarWidth: 'thin',
                      }}
                    >
                      {detail.seasons.map((season) => (
                      <button
                        key={season.seasonNumber}
                        onClick={() => {
                          if (seasonSelectionKey) {
                            setManualSeasonSelection({
                              key: seasonSelectionKey,
                              seasonNumber: season.seasonNumber,
                            });
                          }
                        }}
                        style={{
                          padding: '6px 14px',
                          fontSize: 12,
                          fontWeight: 600,
                          flexShrink: 0,
                          borderRadius: 7,
                          background:
                            selectedSeason === season.seasonNumber ? 'var(--bg-hover)' : 'transparent',
                          color: selectedSeason === season.seasonNumber ? 'var(--text)' : 'var(--text-dim)',
                          whiteSpace: 'nowrap',
                        }}
                      >
                        {season.name || `Season ${season.seasonNumber}`}
                      </button>
                      ))}
                    </div>
                  )}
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
                        <StarInput
                          value={seasonScore}
                          onChange={handleSeasonScoreChange}
                          disabled={Boolean(seasonRatingDisabledReason)}
                          title={seasonRatingDisabledReason ?? undefined}
                        />
                        {seasonRatingDisabledReason && (
                          <div style={{ marginTop: 6, color: 'var(--text-mute)', fontSize: 11 }}>
                            {seasonRatingDisabledReason}
                          </div>
                        )}
                      </div>
                      <EditableDateStat
                        label={seasonDateIsCompleted ? 'Completed' : 'Started'}
                        value={seasonDateIsCompleted ? seasonCompletedAt : seasonStartedAt}
                        editable={seasonDateIsCompleted ? true : Boolean(seasonStatus)}
                        inputLabel={seasonDateIsCompleted ? 'Season completed date' : 'Season started date'}
                        onChange={
                          seasonDateIsCompleted
                            ? handleSeasonCompletedDateChange
                            : handleSeasonStartedDateChange
                        }
                      />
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

                {loggedIn && episodeSaveError && (
                  <div role="alert" style={{ marginBottom: 12, fontSize: 12.5, color: '#f2a4a4' }}>
                    Could not save your episode progress, so the checkboxes were reverted: {episodeSaveError}
                  </div>
                )}

                <div className="card" style={{ overflow: 'hidden' }}>
                  {(episodesQuery.isLoading || selectedSeason === null) && (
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
                        title={
                          unaired
                            ? 'This episode has not aired yet'
                            : rewatchMode && !activeSeasonRewatch
                              ? 'Start a rewatch pass first'
                              : undefined
                        }
                        className="episode-row"
                        style={{
                          alignItems: 'center',
                          padding: '12px 16px',
                          borderBottom: index < episodes.length - 1 ? '1px solid var(--border-soft)' : 'none',
                          cursor: 'default',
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
                        <Link
                          to={buildTvEpisodeHref(
                            tmdbId,
                            detail.title,
                            selectedSeason as number,
                            episode.episodeNumber,
                            episode.title,
                          )}
                          style={{
                            width: 92,
                            height: 52,
                            borderRadius: 6,
                            overflow: 'hidden',
                            background: 'var(--bg-hover)',
                            flexShrink: 0,
                            display: 'block',
                            ...(!episode.stillPath ? posterHatch(210) : {}),
                          }}
                          aria-label={`Open ${episode.title}`}
                        >
                          {episode.stillPath ? (
                            <img
                              src={tmdbImageUrl(episode.stillPath, 'w185') || undefined}
                              alt={mediaImageAlt(episode.title, 'tv', 'still')}
                              width={episodeStillDimensions.width}
                              height={episodeStillDimensions.height}
                              loading="lazy"
                              decoding="async"
                              style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
                            />
                          ) : null}
                        </Link>
                        <div style={{ flex: 1, minWidth: 0 }}>
                          <Link
                            to={buildTvEpisodeHref(
                              tmdbId,
                              detail.title,
                              selectedSeason as number,
                              episode.episodeNumber,
                              episode.title,
                            )}
                            style={{
                              fontSize: 14,
                              fontWeight: 600,
                              color: loggedIn && !watched ? 'var(--text-dim)' : 'var(--text)',
                              textDecoration: 'none',
                            }}
                          >
                            {episode.title}
                          </Link>
                          <div
                            style={{
                              display: 'flex',
                              alignItems: 'center',
                              gap: 8,
                              flexWrap: 'wrap',
                              fontSize: 11,
                              color: 'var(--text-dim)',
                              marginTop: 4,
                            }}
                          >
                            <span>{episode.airDate || 'TBA'}{episode.runtime ? ` · ${episode.runtime} min` : ''}</span>
                            {isEndOfSeasonEpisode(episode.episodeType) && (
                              <span className="pill pill-accent" style={{ padding: '2px 8px', fontSize: 10 }}>
                                End of season
                              </span>
                            )}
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
                {selectedSeason !== null && (
                  <ReviewSection
                    mediaType="tv"
                    tmdbId={tmdbId}
                    mediaVariant={mediaVariant}
                    targetType={isSpecialsPage ? 'media' : 'season'}
                    seasonNumber={isSpecialsPage ? undefined : selectedSeason}
                    title={isSpecialsPage ? 'Specials reviews' : 'Season reviews'}
                    topSpacing={32}
                    reviewDisabledReason={seasonUnavailableReason}
                  />
                )}
              </section>
            )}

            {detail.cast.length > 0 && (
              <section style={{ marginBottom: 32 }}>
                <div className="section-head">
                  <h2>Cast</h2>
                </div>
                <div className="media-cast-grid">
                  {detail.cast.map((person, index) => (
                    <Link
                      key={`${person.id}-${person.name}`}
                      to={getPersonHref(person.id, person.name)}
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
                      <Avatar
                        name={person.name}
                        hue={(index * 38 + 24) % 360}
                        size={42}
                        imageUrl={tmdbImageUrl(person.profilePath, 'w92')}
                      />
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

            {!isSpecialsPage && (
              <ReviewSection
                mediaType={mediaType}
                tmdbId={tmdbId}
                mediaVariant={mediaVariant}
                targetType="media"
                title={isTv ? 'Show reviews' : 'Movie reviews'}
                reviewDisabledReason={mediaUnavailableReason}
              />
            )}
          </div>
        </div>
      </div>
      {loggedIn && (
            <CollectionPickerDialog
              open={collectionsOpen}
              mediaType={mediaType}
              mediaVariant={mediaVariant}
              tmdbId={tmdbId}
              title={detail.title}
              onClose={() => setCollectionsOpen(false)}
        />
      )}
      <ShareCopyToast notice={shareNotice} onDismiss={() => setShareNotice(null)} />
      {clearConfirmOpen && (
        <ConfirmDialog
          title="Clear from list"
          message={clearConfirmMessage}
          confirmLabel="Clear"
          pending={clearLibraryMutation.isPending}
          error={clearError}
          onCancel={closeClearConfirm}
          onConfirm={confirmClear}
        />
      )}
    </main>
  );
}

function ClearIcon() {
  return (
    <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
      <path d="M3 6h18" />
      <path d="M8 6V4h8v2" />
      <path d="M6 6l1 15h10l1-15" />
      <path d="M10 11v6M14 11v6" />
    </svg>
  );
}

function FolderIcon() {
  return (
    <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
      <path d="M3 7a2 2 0 0 1 2-2h5l2 2h7a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V7Z" />
    </svg>
  );
}

function EditableDateStat({
  label,
  value,
  editable,
  inputLabel,
  onChange,
}: {
  label: string;
  value: string | null | undefined;
  editable: boolean;
  inputLabel: string;
  onChange: (value: string) => void;
}) {
  // A date input reports a complete date after every digit typed, so keep a
  // draft and only save once the user has finished.
  const [draft, setDraft] = useState<string | null>(null);
  const savedValue = formatDateInputValue(value);
  const saveDraft = (input: HTMLInputElement) => {
    if (draft && draft !== savedValue && input.validity.valid) {
      onChange(draft);
    }
    setDraft(null);
  };
  return (
    <div>
      <StatLabel>{label}</StatLabel>
      {editable ? (
        <input
          aria-label={inputLabel}
          type="date"
          min="1900-01-01"
          value={draft ?? savedValue}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={(event) => saveDraft(event.currentTarget)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              saveDraft(event.currentTarget);
            }
          }}
          style={{
            width: 138,
            maxWidth: '100%',
            border: '1px solid var(--border-soft)',
            borderRadius: 6,
            background: 'var(--bg-card)',
            color: 'var(--text)',
            colorScheme: 'dark',
            fontFamily: 'var(--font-mono)',
            fontSize: 14,
            padding: '4px 6px',
          }}
        />
      ) : (
        <div style={{ fontFamily: 'var(--font-mono)', fontSize: 14 }}>
          {formatStartedDate(value)}
        </div>
      )}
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

function InvalidState({ title }: { title: string }) {
  return <CenteredState title={title} description="Try browsing the catalog again from the navigation bar." robots="noindex,noarchive" />;
}

function CenteredState({ title, description, robots }: { title: string; description: string; robots?: string }) {
  return (
    <main className="container page-shell">
      {robots && <Seo title={`${title} | QuackTrack`} robots={robots} />}
      <div className="card" style={{ padding: 28, maxWidth: 640, margin: '0 auto', textAlign: 'center' }}>
        <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>{title}</h1>
        <p style={{ margin: '10px 0 0', color: 'var(--text-dim)', lineHeight: 1.6 }}>{description}</p>
      </div>
    </main>
  );
}
