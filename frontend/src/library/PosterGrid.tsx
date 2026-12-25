import { useState } from 'react';
import { Link } from 'react-router-dom';
import { Skeleton } from '../components/Skeleton';
import { useMediaQuery } from '../components/useMediaQuery';
import {
  useMarkNextEpisode,
  useNextAiredEpisode,
  useRemoveLibraryItem,
  useUpsertLibraryItem,
} from './queryHooks';
import type { LibraryEntryDetail } from './api';
import { isCatalogDateReleased } from './airDates';
import { completedSeasonRatioLabel, formatRewatchCount, posterButtonKind } from './entryDisplay';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb } from '../routing/seoUrls';
import { posterHatch } from '../utils';

export function SectionTitleSkeleton({ width = 180 }: { width?: number }) {
  return <Skeleton style={{ width, height: 22, marginBottom: 14 }} />;
}

export function PosterSkeletonGrid({ count = 6, compact = false }: { count?: number; compact?: boolean }) {
  return (
    <div className={compact ? 'poster-grid poster-grid-compact' : 'profile-list-skeleton-grid'}>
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

export function RemoveFromPlanningButton({
  entry,
  variant = 'list',
  compact = false,
}: {
  entry: LibraryEntryDetail;
  variant?: 'list' | 'poster';
  compact?: boolean;
}) {
  const remove = useRemoveLibraryItem(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const isPoster = variant === 'poster';
  const controlSize = isPoster ? (compact ? 34 : 26) : 22;
  const iconSize = isPoster ? (compact ? 14 : 12) : 10;
  const baseBackground = isPoster ? 'rgba(0,0,0,0.55)' : 'transparent';
  const baseBorder = isPoster ? 'rgba(255,255,255,0.35)' : 'var(--border)';
  const baseColor = isPoster ? '#fff' : 'var(--text-dim)';

  const onRemove = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    remove.mutate(undefined, {
      onError: (err) => {
        window.alert(err instanceof Error ? err.message : 'Could not remove from planning');
      },
    });
  };

  return (
    <button
      type="button"
      onClick={onRemove}
      disabled={remove.isPending}
      title="Remove from planning"
      aria-label={`Remove ${entry.title} from planning`}
      style={{
        width: controlSize,
        height: controlSize,
        borderRadius: isPoster ? 6 : 5,
        border: `1px solid ${baseBorder}`,
        background: baseBackground,
        color: baseColor,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        cursor: remove.isPending ? 'wait' : 'pointer',
        opacity: remove.isPending ? 0.55 : 1,
      }}
      onMouseEnter={(e) => {
        if (remove.isPending) return;
        e.currentTarget.style.background = '#ef4444';
        e.currentTarget.style.color = '#fff';
        e.currentTarget.style.borderColor = '#ef4444';
      }}
      onMouseLeave={(e) => {
        e.currentTarget.style.background = baseBackground;
        e.currentTarget.style.color = baseColor;
        e.currentTarget.style.borderColor = baseBorder;
      }}
    >
      <svg
        width={iconSize}
        height={iconSize}
        viewBox="0 0 24 24"
        fill="none"
        stroke="currentColor"
        strokeWidth="2.5"
        strokeLinecap="round"
        strokeLinejoin="round"
      >
        <path d="M3 6h18" />
        <path d="M8 6V4h8v2" />
        <path d="M19 6l-1 14H6L5 6" />
        <path d="M10 11v5" />
        <path d="M14 11v5" />
      </svg>
    </button>
  );
}

export function PosterGrid({
  entries,
  canMarkNext = false,
  compact = false,
}: {
  entries: LibraryEntryDetail[];
  canMarkNext?: boolean;
  compact?: boolean;
}) {
  const touchControlsVisible = useMediaQuery('(max-width: 640px), (hover: none), (pointer: coarse)');
  return (
    <div className={`poster-grid${compact ? ' poster-grid-compact' : ''}`}>
      {entries.map((entry) => (
        <LibraryPoster
          key={`${entry.mediaType}-${entry.tmdbId}`}
          entry={entry}
          canMarkNext={canMarkNext}
          touchControlsVisible={touchControlsVisible}
        />
      ))}
    </div>
  );
}

function LibraryPoster({
  entry,
  canMarkNext = false,
  touchControlsVisible = false,
}: {
  entry: LibraryEntryDetail;
  canMarkNext?: boolean;
  touchControlsVisible?: boolean;
}) {
  const posterUrl = tmdbImageUrl(entry.posterPath, 'w342');
  const posterDimensions = tmdbImageDimensions('w342', 'poster');
  const hue = entry.mediaType === 'movie' ? 24 : 210;
  const [hovered, setHovered] = useState(false);
  const compactTouchControls = touchControlsVisible;
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const upsert = useUpsertLibraryItem(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const kind = posterButtonKind(entry, canMarkNext);
  const showMarkButton = kind !== 'none';
  const showRemoveFromPlanning = canMarkNext && entry.status === 'planning';
  const isTvPlusButton = kind === 'tv-next';
  const isMovieCheckButton = kind === 'movie-complete';
  const showOverlay = showMarkButton || showRemoveFromPlanning;
  const seasonRatioLabel = completedSeasonRatioLabel(entry);

  const movieKnownReleased =
    isMovieCheckButton && Boolean(entry.releaseDate) && isCatalogDateReleased(entry.releaseDate);
  const nextAired = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    showMarkButton && !movieKnownReleased && (hovered || touchControlsVisible),
    entry.mediaVariant,
  );
  const lastWatched = nextAired.data?.lastWatched ?? null;
  const currentLabel = lastWatched
    ? `S${lastWatched.seasonNumber}E${lastWatched.episodeNumber}`
    : null;
  const canAdvance = movieKnownReleased ? true : nextAired.data?.canAdvance === true;
  const checking = movieKnownReleased ? false : nextAired.isLoading;
  const posterActionSize = compactTouchControls ? 34 : 26;
  const posterActionIconSize = compactTouchControls ? 14 : 12;

  const buttonDisabled = isTvPlusButton
    ? markNext.isPending || checking || (lastWatched != null && !canAdvance)
    : upsert.isPending || checking || !canAdvance;

  const onMark = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (isMovieCheckButton) {
      upsert.mutate(
        { status: 'completed' },
        {
          onError: (err) => {
            window.alert(err instanceof Error ? err.message : 'Could not mark completed');
          },
        },
      );
      return;
    }
    markNext.mutate();
  };

  return (
    <Link
      to={buildMediaHrefFromTmdb(entry.mediaType, entry.tmdbId, entry.parentTitle ?? entry.title, entry.mediaVariant)}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block' }}
      title={entry.title}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      <div
        style={{
          aspectRatio: '2 / 3',
          borderRadius: 6,
          overflow: 'hidden',
          background: 'var(--bg-hover)',
          position: 'relative',
          ...(posterUrl ? {} : posterHatch(hue)),
        }}
      >
        {posterUrl && (
          <img
            src={posterUrl}
            alt={mediaImageAlt(entry.title, entry.mediaType)}
            width={posterDimensions.width}
            height={posterDimensions.height}
            loading="lazy"
            decoding="async"
            style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
          />
        )}
        {showOverlay && (hovered || touchControlsVisible) && (
          <div
            style={{
              position: 'absolute',
              inset: 0,
              display: 'flex',
              flexDirection: 'column',
              justifyContent: 'flex-end',
              padding: 10,
              background:
                'linear-gradient(180deg, rgba(0,0,0,0) 40%, rgba(0,0,0,0.82) 100%)',
              color: '#fff',
            }}
          >
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: compactTouchControls ? 'flex-end' : 'space-between',
                gap: 6,
              }}
            >
              {!compactTouchControls && (
                <div
                  style={{
                    fontSize: 11,
                    fontFamily: 'var(--font-mono)',
                    fontWeight: 600,
                  }}
                >
                  {isMovieCheckButton
                    ? 'Planning'
                    : checking
                      ? '…'
                      : currentLabel ?? 'Not started'}
                </div>
              )}
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                {showMarkButton && (
                  <button
                    type="button"
                    onClick={onMark}
                    disabled={buttonDisabled}
                    title={
                      isMovieCheckButton
                        ? !canAdvance && !checking
                          ? 'Not released yet'
                          : 'Mark as completed'
                        : !canAdvance && !checking && lastWatched != null
                          ? 'No new episodes aired yet'
                          : 'Mark next episode'
                    }
                    aria-label={isMovieCheckButton ? 'Mark completed' : 'Mark next episode'}
                    style={{
                      width: posterActionSize,
                      height: posterActionSize,
                      borderRadius: 6,
                      border: '1px solid rgba(255,255,255,0.35)',
                      background: 'rgba(0,0,0,0.55)',
                      color: '#fff',
                      display: 'inline-flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      cursor: buttonDisabled
                        ? !canAdvance && !checking
                          ? 'not-allowed'
                          : 'wait'
                        : 'pointer',
                      opacity: buttonDisabled ? 0.5 : 1,
                    }}
                    onMouseEnter={(e) => {
                      if (buttonDisabled) return;
                      e.currentTarget.style.background = 'var(--accent)';
                      e.currentTarget.style.color = '#1a1409';
                      e.currentTarget.style.borderColor = 'var(--accent)';
                    }}
                    onMouseLeave={(e) => {
                      e.currentTarget.style.background = 'rgba(0,0,0,0.55)';
                      e.currentTarget.style.color = '#fff';
                      e.currentTarget.style.borderColor = 'rgba(255,255,255,0.35)';
                    }}
                  >
                    {isMovieCheckButton ? (
                      <svg width={posterActionIconSize} height={posterActionIconSize} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                        <path d="m5 12 5 5L20 7" />
                      </svg>
                    ) : (
                      <svg width={posterActionIconSize} height={posterActionIconSize} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                        <path d="M12 5v14M5 12h14" />
                      </svg>
                    )}
                  </button>
                )}
                {showRemoveFromPlanning && (
                  <RemoveFromPlanningButton entry={entry} variant="poster" compact={compactTouchControls} />
                )}
              </div>
            </div>
          </div>
        )}
      </div>
      <div
        style={{
          fontSize: 12,
          marginTop: 6,
          color: 'var(--text-dim)',
          whiteSpace: 'nowrap',
          overflow: 'hidden',
          textOverflow: 'ellipsis',
        }}
      >
        {entry.title}
      </div>
      {seasonRatioLabel && (
        <div
          style={{
            fontSize: 11,
            fontFamily: 'var(--font-mono)',
            color: 'var(--text-mute)',
            lineHeight: 1.2,
            marginTop: 2,
          }}
        >
          {seasonRatioLabel}
        </div>
      )}
      {entry.score != null && (
        <div
          style={{
            fontSize: 11,
            fontFamily: 'var(--font-mono)',
            color: 'var(--accent)',
            fontWeight: 600,
          }}
        >
          {entry.score.toFixed(1)}
        </div>
      )}
      {entry.rewatches > 0 && (
        <div
          style={{
            fontSize: 11,
            fontFamily: 'var(--font-mono)',
            color: 'var(--text-mute)',
            marginTop: 2,
          }}
        >
          {formatRewatchCount(entry.rewatches)}
        </div>
      )}
    </Link>
  );
}
