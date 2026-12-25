import { useEffect, useMemo, useRef, useState, useTransition } from 'react';
import { Link } from 'react-router-dom';
import type { NavFn } from '../types';
import { Skeleton } from '../components/Skeleton';
import { EmptyState } from '../components/EmptyState';
import { useMediaQuery } from '../components/useMediaQuery';
import {
  EMPTY_LIBRARY_ENTRIES,
  useInfiniteUserLibraryStatus,
  useMarkNextEpisode,
  useNextAiredEpisode,
  useUpsertLibraryItem,
  useUserLibraryCounts,
} from './queryHooks';
import type {
  LibraryEntryDetail,
  LibrarySeasonSummary,
  LibraryStatus,
  ProfileLibrarySortField,
  SortDirection,
} from './api';
import { isCatalogDateReleased } from './airDates';
import { formatRewatchCount, posterButtonKind } from './entryDisplay';
import {
  PosterGrid,
  PosterSkeletonGrid,
  RemoveFromPlanningButton,
  SectionTitleSkeleton,
} from './PosterGrid';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb } from '../routing/seoUrls';
import { posterHatch } from '../utils';

const SHORT_DATE_FORMAT = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

function formatShortDate(iso: string | null | undefined): string {
  if (!iso) return '—';
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '—' : SHORT_DATE_FORMAT.format(date);
}

export function ShowListSkeleton({ moviesOnly = false }: { moviesOnly?: boolean }) {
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
        <SectionTitleSkeleton width={130} />
        <PosterSkeletonGrid count={6} />
      </div>
    </div>
  );
}

type ShowListFilter = 'all' | LibraryStatus;
const PROFILE_LIBRARY_PAGE_SIZE = 50;

const LIST_STATUSES: Array<{ id: ShowListFilter; label: string }> = [
  { id: 'all', label: 'All' },
  { id: 'watching', label: 'Watching' },
  { id: 'completed', label: 'Completed' },
  { id: 'planning', label: 'Planning' },
  { id: 'paused', label: 'Paused' },
  { id: 'dropped', label: 'Dropped' },
];

const MOVIE_HIDDEN_STATUSES: ShowListFilter[] = ['watching'];

const GROUP_ORDER: LibraryStatus[] = ['watching', 'completed', 'planning', 'paused', 'dropped'];

type ShowListView = 'grid' | 'list';
type ShowListKind = 'shows' | 'movies';

interface ShowListSort {
  field: ProfileLibrarySortField;
  direction: SortDirection;
}

const DEFAULT_SHOW_LIST_SORT: ShowListSort = { field: 'default', direction: 'desc' };
const PROFILE_LIST_SORT_STORAGE_PREFIX = 'qt-profile-list-sort';

const SORT_FIELD_OPTIONS: Array<{ field: ProfileLibrarySortField; label: string }> = [
  { field: 'default', label: 'Default' },
  { field: 'release', label: 'Release Date' },
  { field: 'watched', label: 'Watched Date' },
  { field: 'rating', label: 'Rating' },
];

const SORT_DIRECTION_OPTIONS: Array<{ direction: SortDirection; label: string }> = [
  { direction: 'desc', label: 'Descending' },
  { direction: 'asc', label: 'Ascending' },
];

function isDefaultSort(sort: ShowListSort) {
  return sort.field === DEFAULT_SHOW_LIST_SORT.field && sort.direction === DEFAULT_SHOW_LIST_SORT.direction;
}

function profileListSortStorageKey(userId: string, listKind: ShowListKind) {
  return `${PROFILE_LIST_SORT_STORAGE_PREFIX}:${userId}:${listKind}`;
}

function isShowListSortField(value: unknown): value is ProfileLibrarySortField {
  return value === 'default' || value === 'release' || value === 'watched' || value === 'rating';
}

function isSortDirection(value: unknown): value is SortDirection {
  return value === 'asc' || value === 'desc';
}

function normalizeShowListSort(value: unknown): ShowListSort | null {
  if (!value || typeof value !== 'object') return null;
  const candidate = value as Partial<ShowListSort>;
  if (!isShowListSortField(candidate.field) || !isSortDirection(candidate.direction)) return null;
  return { field: candidate.field, direction: candidate.direction };
}

function readStoredShowListSort(userId: string, listKind: ShowListKind): ShowListSort {
  if (typeof window === 'undefined') return DEFAULT_SHOW_LIST_SORT;
  try {
    const raw = window.localStorage.getItem(profileListSortStorageKey(userId, listKind));
    if (!raw) return DEFAULT_SHOW_LIST_SORT;
    return normalizeShowListSort(JSON.parse(raw)) ?? DEFAULT_SHOW_LIST_SORT;
  } catch {
    return DEFAULT_SHOW_LIST_SORT;
  }
}

function writeStoredShowListSort(userId: string, listKind: ShowListKind, sort: ShowListSort) {
  if (typeof window === 'undefined') return;
  try {
    const key = profileListSortStorageKey(userId, listKind);
    if (isDefaultSort(sort)) {
      window.localStorage.removeItem(key);
      return;
    }
    window.localStorage.setItem(key, JSON.stringify(sort));
  } catch {
    // localStorage can be unavailable in private or restricted browser contexts.
  }
}

export function ShowListTab({
  onNav,
  username,
  isSelf,
  selfUserId,
  moviesOnly = false,
}: {
  onNav: NavFn;
  username: string | null;
  isSelf: boolean;
  selfUserId?: string | null;
  moviesOnly?: boolean;
}) {
  const listKind: ShowListKind = moviesOnly ? 'movies' : 'shows';
  const mediaType = moviesOnly ? 'movie' : 'tv';
  const [filter, setFilter] = useState<ShowListFilter>('all');
  const [view, setView] = useState<ShowListView>('grid');
  const storedSort = useMemo(
    () => (isSelf && selfUserId ? readStoredShowListSort(selfUserId, listKind) : DEFAULT_SHOW_LIST_SORT),
    [isSelf, listKind, selfUserId],
  );
  const sortKey = `${isSelf && selfUserId ? selfUserId : 'anon'}:${listKind}`;
  const [sortOverride, setSortOverride] = useState<{ key: string; sort: ShowListSort } | null>(null);
  const sort = sortOverride?.key === sortKey ? sortOverride.sort : storedSort;
  const [filterPending, startFilterTransition] = useTransition();
  const phoneGridOnly = useMediaQuery('(max-width: 640px)');
  const effectiveView = phoneGridOnly ? 'grid' : view;
  const countsQuery = useUserLibraryCounts(username, mediaType);
  const counts = useMemo(() => {
    const data = countsQuery.data;
    const map = new Map<ShowListFilter, number>();
    map.set('all', data?.all ?? 0);
    for (const status of GROUP_ORDER) {
      map.set(status, data?.[status] ?? 0);
    }
    return map;
  }, [countsQuery.data]);
  const activeCount = counts.get(filter) ?? 0;
  const visibleStatuses = useMemo(() => {
    if (filter !== 'all') {
      return activeCount > 0 ? [filter] as LibraryStatus[] : [];
    }
    return GROUP_ORDER.filter((status) => (counts.get(status) ?? 0) > 0);
  }, [activeCount, counts, filter]);

  const changeFilter = (next: ShowListFilter) => {
    startFilterTransition(() => setFilter(next));
  };
  const changeSort = (next: ShowListSort) => {
    setSortOverride({ key: sortKey, sort: next });
    if (isSelf && selfUserId) {
      writeStoredShowListSort(selfUserId, listKind, next);
    }
  };

  if (countsQuery.isLoading) {
    return <ShowListSkeleton moviesOnly={moviesOnly} />;
  }

  if ((counts.get('all') ?? 0) === 0) {
    return (
      <EmptyState
        label={moviesOnly ? "No movies in your list yet" : "No shows in your list yet"}
        onNav={onNav}
      />
    );
  }

  return (
    <div className="profile-split-layout">
      <aside aria-label={moviesOnly ? 'Movie list filters' : 'Show list filters'}>
        <nav className="profile-side-nav" aria-label={moviesOnly ? 'Movie list filters' : 'Show list filters'}>
          <div>
            <div
              style={{
                fontSize: 10,
                textTransform: 'uppercase',
                letterSpacing: '0.08em',
                color: 'var(--text-mute)',
                marginBottom: 10,
              }}
            >
              Lists
            </div>
            <div className="profile-side-nav-list">
              {LIST_STATUSES
                .filter((s) => !moviesOnly || !MOVIE_HIDDEN_STATUSES.includes(s.id))
                .map((s) => (
                <button
                  key={s.id}
                  type="button"
                  onClick={() => changeFilter(s.id)}
                  aria-pressed={filter === s.id}
                  style={{
                    display: 'flex',
                    justifyContent: 'space-between',
                    alignItems: 'center',
                    padding: '8px 12px',
                    borderRadius: 6,
                    fontSize: 13,
                    background: filter === s.id ? 'var(--bg-hover)' : 'transparent',
                    color: filter === s.id ? 'var(--text)' : 'var(--text-dim)',
                    border: 'none',
                    cursor: 'pointer',
                    fontFamily: 'inherit',
                    textAlign: 'left',
                  }}
                >
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 8 }}>
                    {s.id !== 'all' && (
                      <span
                        className={`status-dot status-${s.id}`}
                        style={{ width: 6, height: 6, border: 'none', position: 'static' }}
                      />
                    )}
                    {s.label}
                  </span>
                  {!phoneGridOnly && (
                    <span style={{ fontSize: 11, fontFamily: 'var(--font-mono)', color: 'var(--text-mute)' }}>
                      {counts.get(s.id) ?? 0}
                    </span>
                  )}
                </button>
              ))}
            </div>
          </div>
        </nav>
      </aside>

      <div aria-busy={filterPending || countsQuery.isFetching}>
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            marginBottom: 18,
          }}
        >
          <div style={{ fontSize: 12, color: 'var(--text-dim)' }}>
            <span style={{ color: 'var(--text)', fontWeight: 600 }}>{activeCount}</span>{' '}
            {moviesOnly ? 'movies' : 'shows'}
          </div>
          <div className="profile-list-controls">
            <ShowListSortMenu sort={sort} onChange={changeSort} />
            {!phoneGridOnly && <ViewToggle view={view} onChange={setView} />}
          </div>
        </div>

        {visibleStatuses.map((status) => (
          <LibraryStatusSection
            key={status}
            username={username}
            mediaType={mediaType}
            status={status}
            count={counts.get(status) ?? 0}
            sort={sort}
            effectiveView={effectiveView}
            showsSeasons={!moviesOnly}
            canMarkNext={isSelf}
          />
        ))}
      </div>
    </div>
  );
}

function LibraryStatusSection({
  username,
  mediaType,
  status,
  count,
  sort,
  effectiveView,
  showsSeasons,
  canMarkNext,
}: {
  username: string | null;
  mediaType: 'movie' | 'tv';
  status: LibraryStatus;
  count: number;
  sort: ShowListSort;
  effectiveView: ShowListView;
  showsSeasons: boolean;
  canMarkNext: boolean;
}) {
  const query = useInfiniteUserLibraryStatus(username, {
    mediaType,
    status,
    size: PROFILE_LIBRARY_PAGE_SIZE,
    sort: sort.field,
    direction: sort.direction,
  });
  const entries = query.data?.pages.flatMap((page) => page.content) ?? EMPTY_LIBRARY_ENTRIES;

  if (count === 0) {
    return null;
  }

  return (
    <section style={{ marginBottom: 36 }}>
      <h3
        style={{
          fontSize: 13,
          fontWeight: 500,
          letterSpacing: '0.06em',
          textTransform: 'uppercase',
          color: 'var(--text-dim)',
          margin: '0 0 14px',
          display: 'flex',
          alignItems: 'center',
          gap: 8,
        }}
      >
        <span
          className={`status-dot status-${status}`}
          style={{ width: 8, height: 8, border: 'none', position: 'static' }}
        />
        {status}
        <span
          style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-mute)', fontSize: 11 }}
        >
          {count}
        </span>
      </h3>
      {query.isLoading ? (
        effectiveView === 'grid' ? (
          <PosterSkeletonGrid count={Math.min(Math.max(count, 3), 6)} />
        ) : (
          <LibraryListSkeleton showsSeasons={showsSeasons} />
        )
      ) : effectiveView === 'grid' ? (
        <PosterGrid entries={entries} canMarkNext={canMarkNext} />
      ) : (
        <LibraryListView
          entries={entries}
          showsSeasons={showsSeasons}
          canMarkNext={canMarkNext}
        />
      )}
      {query.hasNextPage && (
        <div className="profile-list-load-more">
          <button
            type="button"
            className="btn"
            aria-label={`Load more ${status}`}
            onClick={() => void query.fetchNextPage()}
            disabled={query.isFetchingNextPage}
          >
            {query.isFetchingNextPage ? 'Loading…' : 'Load more'}
          </button>
        </div>
      )}
    </section>
  );
}

function ShowListSortMenu({
  sort,
  onChange,
}: {
  sort: ShowListSort;
  onChange: (next: ShowListSort) => void;
}) {
  const [open, setOpen] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);
  const active = !isDefaultSort(sort);

  useEffect(() => {
    if (!open) return undefined;

    const handlePointerDown = (event: PointerEvent) => {
      if (wrapperRef.current?.contains(event.target as Node)) return;
      setOpen(false);
    };
    const handleKeyDown = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') {
        setOpen(false);
      }
    };

    document.addEventListener('pointerdown', handlePointerDown);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('pointerdown', handlePointerDown);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [open]);

  return (
    <div className="profile-list-sort-wrap" ref={wrapperRef}>
      <button
        type="button"
        className="profile-list-sort-button"
        aria-label="Sort profile list"
        aria-expanded={open}
        aria-haspopup="true"
        title="Sort profile list"
        onClick={() => setOpen((current) => !current)}
      >
        <SortIcon />
        {active && <span className="profile-list-sort-dot" aria-hidden="true" />}
      </button>
      {open && (
        <div className="profile-list-sort-popover" role="group" aria-label="Profile list sorting">
          <div className="profile-list-sort-section" role="radiogroup" aria-label="Sort by">
            <div className="profile-list-sort-label">Sort by</div>
            {SORT_FIELD_OPTIONS.map((option) => (
              <label key={option.field} className="profile-list-sort-option">
                <input
                  type="radio"
                  name="profile-list-sort-field"
                  checked={sort.field === option.field}
                  onChange={() => onChange({ ...sort, field: option.field })}
                />
                <span>{option.label}</span>
              </label>
            ))}
          </div>
          <div className="profile-list-sort-section" role="radiogroup" aria-label="Direction">
            <div className="profile-list-sort-label">Direction</div>
            {SORT_DIRECTION_OPTIONS.map((option) => (
              <label key={option.direction} className="profile-list-sort-option">
                <input
                  type="radio"
                  name="profile-list-sort-direction"
                  checked={sort.direction === option.direction}
                  onChange={() => onChange({ ...sort, direction: option.direction })}
                />
                <span>{option.label}</span>
              </label>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}

function SortIcon() {
  return (
    <svg
      width="15"
      height="15"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M8 3v18" />
      <path d="m4 7 4-4 4 4" />
      <path d="M16 21V3" />
      <path d="m20 17-4 4-4-4" />
    </svg>
  );
}

function ViewToggle({
  view,
  onChange,
}: {
  view: ShowListView;
  onChange: (next: ShowListView) => void;
}) {
  return (
    <div
      style={{
        display: 'flex',
        background: 'var(--bg-card)',
        borderRadius: 6,
        padding: 2,
        border: '1px solid var(--border-soft)',
      }}
    >
      {(['grid', 'list'] as ShowListView[]).map((v) => (
        <button
          key={v}
          type="button"
          onClick={() => onChange(v)}
          aria-label={v === 'grid' ? 'Grid view' : 'List view'}
          style={{
            padding: '5px 10px',
            borderRadius: 4,
            background: view === v ? 'var(--bg-hover)' : 'transparent',
            color: view === v ? 'var(--text)' : 'var(--text-dim)',
            border: 'none',
            cursor: 'pointer',
            fontFamily: 'inherit',
            display: 'inline-flex',
            alignItems: 'center',
          }}
        >
          {v === 'grid' ? (
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <rect x="3" y="3" width="7" height="7" />
              <rect x="14" y="3" width="7" height="7" />
              <rect x="3" y="14" width="7" height="7" />
              <rect x="14" y="14" width="7" height="7" />
            </svg>
          ) : (
            <svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
              <line x1="8" y1="6" x2="21" y2="6" />
              <line x1="8" y1="12" x2="21" y2="12" />
              <line x1="8" y1="18" x2="21" y2="18" />
              <line x1="3" y1="6" x2="3.01" y2="6" />
              <line x1="3" y1="12" x2="3.01" y2="12" />
              <line x1="3" y1="18" x2="3.01" y2="18" />
            </svg>
          )}
        </button>
      ))}
    </div>
  );
}

function LibraryListSkeleton({ showsSeasons }: { showsSeasons: boolean }) {
  const columns = showsSeasons ? 5 : 6;
  return (
    <div className="card table-scroll" aria-hidden="true">
      <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
        <thead>
          <tr style={{ borderBottom: '1px solid var(--border-soft)' }}>
            {Array.from({ length: columns }, (_, index) => (
              <HeaderCell key={index}>
                <Skeleton style={{ width: index === 0 ? 48 : 62, height: 10 }} />
              </HeaderCell>
            ))}
          </tr>
        </thead>
        <tbody>
          {Array.from({ length: 5 }, (_, row) => (
            <tr key={row} style={{ borderBottom: '1px solid var(--border-soft)' }}>
              {Array.from({ length: columns }, (_, column) => (
                <td key={column} style={{ padding: '10px 14px' }}>
                  <Skeleton style={{ width: column === 0 ? 180 : 70, height: column === 0 ? 36 : 14 }} />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function LibraryListView({
  entries,
  showsSeasons,
  canMarkNext,
}: {
  entries: LibraryEntryDetail[];
  showsSeasons: boolean;
  canMarkNext: boolean;
}) {
  return (
    <div className="card table-scroll">
      <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 13 }}>
        <thead>
          <tr style={{ borderBottom: '1px solid var(--border-soft)' }}>
            <HeaderCell>Title</HeaderCell>
            <HeaderCell>Score</HeaderCell>
            <HeaderCell>{showsSeasons ? 'Progress' : 'Status'}</HeaderCell>
            {!showsSeasons && <HeaderCell>Watched at</HeaderCell>}
            <HeaderCell>Rewatches</HeaderCell>
            <HeaderCell>Year</HeaderCell>
          </tr>
        </thead>
        <tbody>
          {entries.map((entry) => (
            <LibraryListRow
              key={`${entry.mediaType}-${entry.tmdbId}`}
              entry={entry}
              showsSeasons={showsSeasons}
              canMarkNext={canMarkNext}
            />
          ))}
        </tbody>
      </table>
    </div>
  );
}

function HeaderCell({ children }: { children: React.ReactNode }) {
  return (
    <th
      style={{
        textAlign: 'left',
        padding: '10px 14px',
        fontSize: 11,
        fontWeight: 500,
        color: 'var(--text-mute)',
        textTransform: 'uppercase',
        letterSpacing: '0.08em',
      }}
    >
      {children}
    </th>
  );
}

function LibraryListRow({
  entry,
  showsSeasons,
  canMarkNext,
}: {
  entry: LibraryEntryDetail;
  showsSeasons: boolean;
  canMarkNext: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const hasSeasons = showsSeasons && entry.seasons.length > 0;
  const totalEpisodes = entry.seasons.reduce(
    (sum, s) => sum + (s.totalEpisodeCount ?? 0),
    0,
  );
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const upsert = useUpsertLibraryItem(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const kind = posterButtonKind(entry, canMarkNext);
  const showMarkButton = kind !== 'none';
  const showRemoveFromPlanning = canMarkNext && entry.status === 'planning';
  const isTvPlusButton = kind === 'tv-next';
  const isMovieCheckButton = kind === 'movie-complete';

  const movieKnownReleased =
    isMovieCheckButton && Boolean(entry.releaseDate) && isCatalogDateReleased(entry.releaseDate);
  const nextAired = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    showMarkButton && !movieKnownReleased,
    entry.mediaVariant,
  );
  const canAdvance = movieKnownReleased ? true : nextAired.data?.canAdvance === true;
  const lastWatched = nextAired.data?.lastWatched ?? null;
  const checking = movieKnownReleased ? false : nextAired.isLoading;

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
    <>
      <tr
        onClick={() => hasSeasons && setExpanded((v) => !v)}
        style={{
          cursor: hasSeasons ? 'pointer' : 'default',
          borderBottom: '1px solid var(--border-soft)',
        }}
      >
        <td style={{ padding: '10px 14px', display: 'flex', alignItems: 'center', gap: 10 }}>
          <PosterThumb entry={entry} />
          <Link
            to={buildMediaHrefFromTmdb(entry.mediaType, entry.tmdbId, entry.parentTitle ?? entry.title, entry.mediaVariant)}
            style={{ fontWeight: 500, color: 'inherit', textDecoration: 'none' }}
            onClick={(e) => e.stopPropagation()}
          >
            {entry.title}
          </Link>
          {hasSeasons && (
            <span
              aria-hidden
              style={{
                marginLeft: 'auto',
                fontSize: 10,
                color: 'var(--text-mute)',
                fontFamily: 'var(--font-mono)',
              }}
            >
              {expanded ? '▾' : '▸'}
            </span>
          )}
        </td>
        <td
          style={{
            padding: '10px 14px',
            color: entry.score != null ? 'var(--accent)' : 'var(--text-mute)',
            fontFamily: 'var(--font-mono)',
            fontWeight: 600,
          }}
        >
          {entry.score != null ? entry.score.toFixed(1) : '—'}
        </td>
        <td
          style={{
            padding: '10px 14px',
            fontFamily: 'var(--font-mono)',
            color: 'var(--text-dim)',
          }}
        >
          <div style={{ display: 'inline-flex', alignItems: 'center', gap: 10 }}>
            <span>
              {showsSeasons
                ? `${entry.watchedEpisodeCount}${totalEpisodes > 0 ? `/${totalEpisodes}` : ''}`
                : entry.status ?? '—'}
            </span>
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
                  width: 22,
                  height: 22,
                  borderRadius: 5,
                  border: '1px solid var(--border)',
                  background: 'transparent',
                  color: 'var(--text-dim)',
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  cursor: buttonDisabled
                    ? !canAdvance && !checking
                      ? 'not-allowed'
                      : 'wait'
                    : 'pointer',
                  opacity: buttonDisabled ? 0.45 : 1,
                }}
                onMouseEnter={(e) => {
                  if (buttonDisabled) return;
                  e.currentTarget.style.background = 'var(--accent)';
                  e.currentTarget.style.color = '#1a1409';
                  e.currentTarget.style.borderColor = 'var(--accent)';
                }}
                onMouseLeave={(e) => {
                  e.currentTarget.style.background = 'transparent';
                  e.currentTarget.style.color = 'var(--text-dim)';
                  e.currentTarget.style.borderColor = 'var(--border)';
                }}
              >
                {isMovieCheckButton ? (
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                    <path d="m5 12 5 5L20 7" />
                  </svg>
                ) : (
                  <svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                    <path d="M12 5v14M5 12h14" />
                  </svg>
                )}
              </button>
            )}
            {showRemoveFromPlanning && <RemoveFromPlanningButton entry={entry} />}
          </div>
        </td>
        {!showsSeasons && (
          <td style={{ padding: '10px 14px', color: 'var(--text-dim)', fontFamily: 'var(--font-mono)' }}>
            {formatShortDate(entry.completedAt)}
          </td>
        )}
        <td style={{ padding: '10px 14px', color: 'var(--text-dim)', fontFamily: 'var(--font-mono)' }}>
          {entry.rewatches > 0 ? formatRewatchCount(entry.rewatches) : '—'}
        </td>
        <td style={{ padding: '10px 14px', color: 'var(--text-dim)', fontFamily: 'var(--font-mono)' }}>
          {entry.releaseYear ?? '—'}
        </td>
      </tr>
      {hasSeasons && expanded && (
        <tr>
          <td colSpan={showsSeasons ? 5 : 6} style={{ padding: 0, background: 'var(--bg-card)' }}>
            <SeasonBreakdown seasons={entry.seasons} />
          </td>
        </tr>
      )}
    </>
  );
}

function SeasonBreakdown({ seasons }: { seasons: LibrarySeasonSummary[] }) {
  return (
    <div style={{ padding: '12px 16px 16px 60px' }}>
      <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 12 }}>
        <thead>
          <tr style={{ color: 'var(--text-mute)' }}>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Season</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Started</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Finished</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Status</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Score</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Episodes</th>
            <th style={{ textAlign: 'left', padding: '6px 10px', fontWeight: 500 }}>Rewatches</th>
          </tr>
        </thead>
        <tbody>
          {seasons.map((s) => (
            <tr key={s.seasonNumber}>
              <td style={{ padding: '6px 10px', fontFamily: 'var(--font-mono)' }}>S{s.seasonNumber}</td>
              <td style={{ padding: '6px 10px', fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
                {formatShortDate(s.startedAt)}
              </td>
              <td style={{ padding: '6px 10px', fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
                {s.completed ? formatShortDate(s.completedAt) : '—'}
              </td>
              <td style={{ padding: '6px 10px' }}>
                {s.status ? (
                  <span style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
                    <span
                      className={`status-dot status-${s.status}`}
                      style={{ width: 6, height: 6, border: 'none', position: 'static' }}
                    />
                    <span style={{ textTransform: 'capitalize' }}>{s.status}</span>
                  </span>
                ) : (
                  <span style={{ color: 'var(--text-mute)' }}>—</span>
                )}
              </td>
              <td
                style={{
                  padding: '6px 10px',
                  fontFamily: 'var(--font-mono)',
                  color: s.score != null ? 'var(--accent)' : 'var(--text-mute)',
                  fontWeight: 600,
                }}
              >
                {s.score != null ? s.score.toFixed(1) : '—'}
              </td>
              <td style={{ padding: '6px 10px', fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
                {s.watchedEpisodeCount}
                {s.totalEpisodeCount != null ? `/${s.totalEpisodeCount}` : ''}
              </td>
              <td style={{ padding: '6px 10px', fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
                {s.rewatches}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PosterThumb({ entry }: { entry: LibraryEntryDetail }) {
  const posterUrl = tmdbImageUrl(entry.posterPath, 'w92');
  const posterDimensions = tmdbImageDimensions('w92', 'poster');
  const hue = entry.mediaType === 'movie' ? 24 : 210;
  return (
    <div
      style={{
        width: 30,
        height: 44,
        borderRadius: 3,
        overflow: 'hidden',
        flexShrink: 0,
        background: 'var(--bg-hover)',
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
    </div>
  );
}
