import { useState } from 'react';
import { Link } from 'react-router-dom';
import { PosterFrame } from '../components/PosterFrame';
import { useMediaQuery } from '../components/useMediaQuery';
import { useRemoveLibraryItem } from './queryHooks';
import type { LibraryEntryDetail } from './api';
import { completedSeasonRatioLabel, formatRewatchCount, libraryEntryKey } from './entryDisplay';
import { QuickMarkButton } from './QuickMarkButton';
import { useQuickMark } from './useQuickMark';
import { buildEntryHref } from '../routing/seoUrls';
import { alertError } from '../utils';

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
    remove.mutate(undefined, { onError: alertError('Could not remove from planning') });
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
          key={libraryEntryKey(entry)}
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
  const [hovered, setHovered] = useState(false);
  const mark = useQuickMark(entry, canMarkNext, hovered || touchControlsVisible);
  const showMarkButton = mark.kind !== 'none';
  const showRemoveFromPlanning = canMarkNext && entry.status === 'planning';
  const showOverlay = showMarkButton || showRemoveFromPlanning;
  const seasonRatioLabel = completedSeasonRatioLabel(entry);

  const currentLabel = mark.lastWatched
    ? `S${mark.lastWatched.seasonNumber}E${mark.lastWatched.episodeNumber}`
    : null;

  return (
    <Link
      to={buildEntryHref(entry)}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block' }}
      title={entry.title}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      <PosterFrame path={entry.posterPath} size="w342" title={entry.title} mediaType={entry.mediaType}>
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
                justifyContent: touchControlsVisible ? 'flex-end' : 'space-between',
                gap: 6,
              }}
            >
              {!touchControlsVisible && (
                <div
                  style={{
                    fontSize: 11,
                    fontFamily: 'var(--font-mono)',
                    fontWeight: 600,
                  }}
                >
                  {mark.kind === 'movie-complete'
                    ? 'Planning'
                    : mark.checking
                      ? '…'
                      : currentLabel ?? 'Not started'}
                </div>
              )}
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                {showMarkButton && (
                  <QuickMarkButton mark={mark} variant="poster" compact={touchControlsVisible} />
                )}
                {showRemoveFromPlanning && (
                  <RemoveFromPlanningButton entry={entry} variant="poster" compact={touchControlsVisible} />
                )}
              </div>
            </div>
          </div>
        )}
      </PosterFrame>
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
