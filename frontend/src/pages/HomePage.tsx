import { useEffect, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import type { NavFn } from '../types';
import { Avatar } from '../components/Avatar';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { ActivityCard } from '../components/ActivityCard';
import { useAutosizeTextarea } from '../components/useAutosizeTextarea';
import { AnnouncementBanner } from '../announcements/AnnouncementBanner';
import { useMe } from '../auth/queryHooks';
import { ALL_FEED_TYPES, type FeedType } from '../feed/api';
import { useCreatePost, useInfiniteFeed } from '../feed/queryHooks';
import {
  useAiringSoon,
  useMarkNextEpisode,
  useNextAiredEpisode,
  useSetRewatchEpisodeWatched,
  useStartSeasonRewatch,
  useUserLibrary,
} from '../library/queryHooks';
import type { AiringSoonItem, LibraryEntryDetail } from '../library/api';
import { timeUntilAir } from '../library/airDates';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb } from '../routing/seoUrls';
import { Seo } from '../seo/Seo';
import { posterHatch } from '../utils';

interface Props {
  onNav: NavFn;
}

type FeedTab = 'following' | 'global';

const MAX_LEN = 280;

const FEED_FILTER_OPTIONS: Array<{ type: FeedType; label: string }> = [
  { type: 'status', label: 'Statuses' },
  { type: 'review', label: 'Reviews' },
  { type: 'post', label: 'Posts' },
];

type InProgressMode = 'watch' | 'rewatch';

interface InProgressItem {
  key: string;
  entry: LibraryEntryDetail;
  mode: InProgressMode;
}

export function HomePage({ onNav }: Props) {
  const me = useMe();
  const username = me.data?.username ?? '';
  const avatarUrl = me.data?.avatarUrl ?? null;
  const [feedTab, setFeedTab] = useState<FeedTab>('following');
  const [feedFilters, setFeedFilters] = useState<FeedType[]>([...ALL_FEED_TYPES]);
  const filtersActive = !isAllFeedTypesSelected(feedFilters);

  const toggleFeedFilter = (type: FeedType) => {
    setFeedFilters((current) => {
      const next = current.includes(type)
        ? current.filter((selected) => selected !== type)
        : ALL_FEED_TYPES.filter((candidate) => candidate === type || current.includes(candidate));
      return next;
    });
  };

  const resetFeedFilters = () => {
    setFeedFilters([...ALL_FEED_TYPES]);
  };

  return (
    <main className="container page-shell">
      <Seo
        title="QuackTrack | Track Movies, TV Shows & Discover What to Watch"
        description="Track movies and TV shows, discover what to watch next, and follow community reviews on QuackTrack."
        canonicalPath="/browse"
        type="website"
      />
      <div className="home-layout">
        <div>
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              marginBottom: 16,
            }}
          >
            <h1 style={{ fontSize: 22, fontWeight: 600, margin: 0, letterSpacing: '-0.02em' }}>
              Activity
            </h1>
            <div className="home-feed-controls">
              <FeedFilterMenu
                selectedTypes={feedFilters}
                active={filtersActive}
                onToggle={toggleFeedFilter}
              />
              <div
                style={{
                  display: 'flex',
                  background: 'var(--bg-card)',
                  padding: 3,
                  borderRadius: 8,
                  border: '1px solid var(--border-soft)',
                }}
              >
                {(['following', 'global'] as FeedTab[]).map((t) => (
                  <button
                    key={t}
                    type="button"
                    onClick={() => setFeedTab(t)}
                    style={{
                      padding: '6px 14px',
                      fontSize: 12,
                      fontWeight: 500,
                      borderRadius: 5,
                      textTransform: 'capitalize',
                      color: feedTab === t ? 'var(--text)' : 'var(--text-dim)',
                      background: feedTab === t ? 'var(--bg-hover)' : 'transparent',
                      border: 'none',
                      cursor: 'pointer',
                      fontFamily: 'inherit',
                    }}
                  >
                    {t}
                  </button>
                ))}
              </div>
            </div>
          </div>

          <div style={{ marginBottom: 20 }}>
            <StatusComposer username={username} avatarUrl={avatarUrl} />
          </div>

          <FeedList
            tab={feedTab}
            filters={feedFilters}
            filtersActive={filtersActive}
            onResetFilters={resetFeedFilters}
            onNav={onNav}
          />
        </div>

        <aside className="home-sidebar">
          <AnnouncementBanner placement="home" />
          <AiringSoonSection username={username} />
          <InProgressSection username={username} onNav={onNav} />
        </aside>
      </div>
    </main>
  );
}

function FeedFilterMenu({
  selectedTypes,
  active,
  onToggle,
}: {
  selectedTypes: readonly FeedType[];
  active: boolean;
  onToggle: (type: FeedType) => void;
}) {
  const [open, setOpen] = useState(false);
  const wrapperRef = useRef<HTMLDivElement>(null);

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
    <div className="feed-filter-wrap" ref={wrapperRef}>
      <button
        type="button"
        className="feed-filter-button"
        aria-label="Filter feed"
        aria-expanded={open}
        aria-haspopup="true"
        title="Filter feed"
        onClick={() => setOpen((current) => !current)}
      >
        <FilterIcon />
        {active && <span className="feed-filter-dot" aria-hidden="true" />}
      </button>
      {open && (
        <div className="feed-filter-popover" role="group" aria-label="Feed filters">
          {FEED_FILTER_OPTIONS.map((option) => (
            <label key={option.type} className="feed-filter-option">
              <input
                type="checkbox"
                checked={selectedTypes.includes(option.type)}
                onChange={() => onToggle(option.type)}
              />
              <span>{option.label}</span>
            </label>
          ))}
        </div>
      )}
    </div>
  );
}

function FeedList({
  tab,
  filters,
  filtersActive,
  onResetFilters,
  onNav,
}: {
  tab: FeedTab;
  filters: readonly FeedType[];
  filtersActive: boolean;
  onResetFilters: () => void;
  onNav: NavFn;
}) {
  const feed = useInfiniteFeed(tab, filters);
  const items = feed.data?.pages.flatMap((page) => page.content) ?? [];

  if (feed.isLoading) {
    return (
      <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center' }}>
        Loading activity…
      </div>
    );
  }

  if (items.length === 0) {
    if (filtersActive) {
      return (
        <div className="card" style={{ padding: 40, textAlign: 'center' }}>
          <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600, letterSpacing: '-0.02em' }}>
            No activity matches these filters
          </h2>
          <p
            style={{
              margin: '10px auto 20px',
              color: 'var(--text-dim)',
              lineHeight: 1.6,
              fontSize: 13.5,
              maxWidth: 420,
            }}
          >
            Enable more activity types to bring more of the feed back.
          </p>
          <button className="btn" type="button" onClick={onResetFilters}>
            Show everything
          </button>
        </div>
      );
    }
    const title = tab === 'following' ? 'No activity from people you follow' : 'No activity yet';
    const body =
      tab === 'following'
        ? 'Follow people to see their progress and reviews here, or add shows to start your own activity.'
        : 'Add shows and movies to your list to start tracking progress. Activity from you and others will show up here.';
    return (
      <div className="card" style={{ padding: 40, textAlign: 'center' }}>
        <h2 style={{ margin: 0, fontSize: 18, fontWeight: 600, letterSpacing: '-0.02em' }}>
          {title}
        </h2>
        <p
          style={{
            margin: '10px auto 20px',
            color: 'var(--text-dim)',
            lineHeight: 1.6,
            fontSize: 13.5,
            maxWidth: 420,
          }}
        >
          {body}
        </p>
        <button className="btn btn-primary" onClick={() => onNav('browse')}>
          Browse catalog
        </button>
      </div>
    );
  }

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      {items.map((item) => (
        <ActivityCard key={item.id} item={item} />
      ))}
      {feed.hasNextPage && (
        <button
          type="button"
          className="btn"
          onClick={() => void feed.fetchNextPage()}
          disabled={feed.isFetchingNextPage}
          style={{ alignSelf: 'center', marginTop: 8 }}
        >
          {feed.isFetchingNextPage ? 'Loading…' : 'Load more'}
        </button>
      )}
    </div>
  );
}

function isAllFeedTypesSelected(types: readonly FeedType[]) {
  return ALL_FEED_TYPES.every((type) => types.includes(type)) && types.length === ALL_FEED_TYPES.length;
}

function FilterIcon() {
  return (
    <svg
      width="16"
      height="16"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M3 5h18" />
      <path d="M6 12h12" />
      <path d="M10 19h4" />
    </svg>
  );
}

function InProgressSection({ username, onNav }: { username: string; onNav: NavFn }) {
  const query = useUserLibrary(username || null);
  const [continuationPrompts, setContinuationPrompts] = useState<Record<string, number>>({});
  const items = (query.data ?? [])
    .flatMap((entry): InProgressItem[] => {
      const key = libraryEntryKey(entry);
      const out: InProgressItem[] = [];
      if (
        entry.status === 'watching' &&
        (entry.mediaType !== 'tv' || entry.hasUnwatchedAiredEpisode === true)
      ) {
        out.push({ key: `${key}-watch`, entry, mode: 'watch' });
      }
      if (entry.activeRewatch?.nextEpisodeNumber != null || continuationPrompts[key] != null) {
        out.push({ key: `${key}-rewatch`, entry, mode: 'rewatch' });
      }
      return out;
    });

  const setContinuationPrompt = (entry: LibraryEntryDetail, seasonNumber: number) => {
    setContinuationPrompts((prev) => ({
      ...prev,
      [libraryEntryKey(entry)]: seasonNumber,
    }));
  };

  const clearContinuationPrompt = (entry: LibraryEntryDetail) => {
    setContinuationPrompts((prev) => {
      const key = libraryEntryKey(entry);
      if (prev[key] == null) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  return (
    <section>
      <div className="section-head">
        <h2>In progress</h2>
      </div>
      {items.length === 0 ? (
        <div
          className="card"
          style={{
            padding: 20,
            color: 'var(--text-dim)',
            fontSize: 12.5,
            lineHeight: 1.6,
            textAlign: 'center',
          }}
        >
          Nothing in progress yet.{' '}
          <button
            type="button"
            onClick={() => onNav('browse')}
            style={{
              padding: 0,
              background: 'transparent',
              border: 'none',
              color: 'var(--accent)',
              fontSize: 'inherit',
              fontFamily: 'inherit',
              cursor: 'pointer',
              fontWeight: 500,
            }}
          >
            Browse
          </button>{' '}
          the catalog to start watching.
        </div>
      ) : (
        <div className="card side-card-grid">
          {items.map((item) => (
            <InProgressCard
              key={item.key}
              entry={item.entry}
              mode={item.mode}
              continuationSeasonNumber={
                item.mode === 'rewatch'
                  ? continuationPrompts[libraryEntryKey(item.entry)] ?? null
                  : null
              }
              onContinuationPrompt={(seasonNumber) => setContinuationPrompt(item.entry, seasonNumber)}
              onDismissContinuation={() => clearContinuationPrompt(item.entry)}
            />
          ))}
        </div>
      )}
    </section>
  );
}

function AiringSoonSection({ username }: { username: string }) {
  const query = useAiringSoon(Boolean(username));
  const items = query.data ?? [];

  return (
    <section>
      <div className="section-head">
        <h2>Airing soon</h2>
      </div>
      {query.isLoading && items.length === 0 ? (
        <div
          className="card"
          style={{
            padding: 20,
            textAlign: 'center',
            color: 'var(--text-dim)',
            fontSize: 12.5,
          }}
        >
          Checking TMDB for upcoming episodes…
        </div>
      ) : items.length === 0 ? (
        <div
          className="card"
          style={{
            padding: 20,
            textAlign: 'center',
            color: 'var(--text-dim)',
            fontSize: 12.5,
            lineHeight: 1.5,
          }}
        >
          Track shows to see upcoming episodes here.
        </div>
      ) : (
        <div className="card side-card-grid airing-card-grid">
          {items.map((item) => (
            <AiringCard key={`${item.mediaType}-${item.tmdbId}-${item.seasonNumber}-${item.episodeNumber}`} item={item} />
          ))}
        </div>
      )}
    </section>
  );
}

function AiringCard({ item }: { item: AiringSoonItem }) {
  const posterUrl = tmdbImageUrl(item.posterPath, 'w342');
  const posterDimensions = tmdbImageDimensions('w342', 'poster');
  const hue = 210;
  return (
    <Link
      to={buildMediaHrefFromTmdb(item.mediaType, item.tmdbId, item.parentTitle ?? item.title, item.mediaVariant)}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block' }}
      title={item.title}
    >
      <div
        style={{
          aspectRatio: '2 / 3',
          borderRadius: 6,
          overflow: 'hidden',
          position: 'relative',
          background: 'var(--bg-hover)',
          ...(posterUrl ? {} : posterHatch(hue)),
        }}
      >
        {posterUrl && (
          <img
            src={posterUrl}
            alt={mediaImageAlt(item.title, item.mediaType)}
            width={posterDimensions.width}
            height={posterDimensions.height}
            loading="lazy"
            decoding="async"
            style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
          />
        )}
        <div
          style={{
            position: 'absolute',
            bottom: 0,
            left: 0,
            right: 0,
            padding: '14px 8px 6px',
            background: 'linear-gradient(180deg, rgba(0,0,0,0) 0%, rgba(0,0,0,0.75) 60%)',
            color: '#fff',
          }}
        >
          <div style={{ fontSize: 11, fontWeight: 600 }}>
            S{item.seasonNumber} E{item.episodeNumber}
          </div>
          <div style={{ fontSize: 10, opacity: 0.8, fontFamily: 'var(--font-mono)', marginTop: 2 }}>
            {timeUntilAir(item.airDate)}
          </div>
        </div>
      </div>
    </Link>
  );
}

function StatusComposer({ username, avatarUrl }: { username: string; avatarUrl: string | null }) {
  const [draft, setDraft] = useState('');
  const [error, setError] = useState<string | null>(null);
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const createPost = useCreatePost();
  useAutosizeTextarea(textareaRef, draft);

  const handlePost = async () => {
    if (!draft.trim()) return;
    setError(null);
    try {
      await createPost.mutateAsync(draft);
      setDraft('');
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Could not post right now.');
    }
  };

  return (
    <div
      className="card"
      style={{ padding: 14, display: 'flex', gap: 12, alignItems: 'flex-start' }}
    >
      <Avatar name={username || '??'} imageUrl={avatarUrl} hue={28} size={36} />
      <div style={{ flex: 1, minWidth: 0 }}>
        <textarea
          ref={textareaRef}
          value={draft}
          onChange={(e) => {
            if (error) setError(null);
            setDraft(e.target.value.slice(0, MAX_LEN));
          }}
          placeholder="Write a status…"
          style={{
            width: '100%',
            minHeight: 40,
            resize: 'none',
            overflowY: 'hidden',
            background: 'transparent',
            border: 'none',
            outline: 'none',
            color: 'var(--text)',
            fontFamily: 'inherit',
            fontSize: 14,
            lineHeight: 1.5,
          }}
        />
        <div
          style={{
            display: 'flex',
            justifyContent: 'space-between',
            alignItems: 'center',
            marginTop: 8,
            gap: 8,
          }}
        >
          <MarkdownToolbar
            textareaRef={textareaRef}
            value={draft}
            onChange={setDraft}
            maxLength={MAX_LEN}
          />
          {draft && (
            <div style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
              <div style={{ fontSize: 11, color: 'var(--text-mute)' }}>
                {MAX_LEN - draft.length} left
              </div>
              <button
                type="button"
                className="btn btn-primary"
                style={{ padding: '6px 14px' }}
                disabled={createPost.isPending || !draft.trim()}
                onClick={handlePost}
              >
                {createPost.isPending ? 'Posting…' : 'Post'}
              </button>
            </div>
          )}
        </div>
        {error && (
          <div
            role="alert"
            style={{
              marginTop: 10,
              fontSize: 12,
              color: '#f2a4a4',
            }}
          >
            {error}
          </div>
        )}
        {draft.trim() && (
          <div style={{ marginTop: 16 }}>
            <div
              style={{
                fontSize: 12,
                color: 'var(--text-dim)',
                marginBottom: 8,
                fontWeight: 500,
              }}
            >
              Preview:
            </div>
            <div
              style={{
                padding: 14,
                background: 'var(--bg-card)',
                border: '1px solid var(--border-soft)',
                borderRadius: 10,
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: 10,
                  marginBottom: 10,
                }}
              >
                <Avatar name={username || '??'} imageUrl={avatarUrl} hue={28} size={32} />
                <div
                  style={{
                    color: 'var(--accent)',
                    fontWeight: 600,
                    fontSize: 14,
                  }}
                >
                  {username || 'You'}
                </div>
              </div>
              <MarkdownContent content={draft} />
            </div>
          </div>
        )}
      </div>
    </div>
  );
}

function libraryEntryKey(entry: Pick<LibraryEntryDetail, 'mediaType' | 'tmdbId'>) {
  return `${entry.mediaType}-${entry.tmdbId}`;
}

function nextRewatchableSeasonNumber(entry: LibraryEntryDetail, currentSeasonNumber: number) {
  const nextSeason = entry.seasons
    .filter((season) => (
      season.seasonNumber > currentSeasonNumber &&
      (season.completed || season.status === 'completed')
    ))
    .map((season) => season.seasonNumber)
    .sort((a, b) => a - b)[0];
  return nextSeason ?? null;
}

function InProgressCard({
  entry,
  mode,
  continuationSeasonNumber,
  onContinuationPrompt,
  onDismissContinuation,
}: {
  entry: LibraryEntryDetail;
  mode: InProgressMode;
  continuationSeasonNumber: number | null;
  onContinuationPrompt: (seasonNumber: number) => void;
  onDismissContinuation: () => void;
}) {
  const [hovered, setHovered] = useState(false);
  const touchControlsVisible = useMediaQuery('(max-width: 640px), (hover: none), (pointer: coarse)');
  const posterUrl = tmdbImageUrl(entry.posterPath, 'w342');
  const posterDimensions = tmdbImageDimensions('w342', 'poster');
  const hue = entry.mediaType === 'movie' ? 24 : 210;
  const activeRewatch = mode === 'rewatch' ? entry.activeRewatch : null;
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId);
  const markRewatchNext = useSetRewatchEpisodeWatched(
    entry.mediaType,
    entry.tmdbId,
    activeRewatch?.seasonNumber ?? 0,
  );
  const startNextRewatch = useStartSeasonRewatch(
    entry.mediaType,
    entry.tmdbId,
    continuationSeasonNumber ?? 0,
  );
  const nextEpisode = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    entry.mediaType === 'tv' && !activeRewatch,
  );
  const lastWatched = nextEpisode.data?.lastWatched ?? null;
  const currentLabel = lastWatched
    ? `S${lastWatched.seasonNumber}E${lastWatched.episodeNumber}`
    : null;
  const rewatchLabel = activeRewatch
    ? activeRewatch.nextEpisodeNumber
      ? `Rewatch S${activeRewatch.seasonNumber}E${activeRewatch.nextEpisodeNumber}`
      : `Rewatch S${activeRewatch.seasonNumber}`
    : null;
  const canAdvance = nextEpisode.data?.canAdvance === true;
  const checking = nextEpisode.isLoading;
  const nextRewatchEpisodeNumber = activeRewatch?.nextEpisodeNumber ?? null;
  const hasNextRewatchEpisode = nextRewatchEpisodeNumber != null;
  const buttonDisabled =
    activeRewatch
      ? markRewatchNext.isPending || !hasNextRewatchEpisode
      : markNext.isPending || checking || (lastWatched != null && !canAdvance);
  const markButtonTitle = activeRewatch
    ? hasNextRewatchEpisode
      ? 'Mark next rewatch episode'
      : 'No rewatch episodes left'
    : !canAdvance && !checking && lastWatched != null
      ? 'No new episodes aired yet'
      : 'Mark next episode';
  const markButtonAriaLabel = activeRewatch
    ? 'Mark next rewatch episode'
    : 'Mark next episode';
  const showContinuationPrompt = continuationSeasonNumber != null;
  const overlayLabel = showContinuationPrompt
    ? `Start S${continuationSeasonNumber} rewatch?`
    : rewatchLabel ?? (checking ? '…' : currentLabel ?? 'Not started');

  const onMark = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (activeRewatch) {
      if (nextRewatchEpisodeNumber == null) return;
      markRewatchNext.mutate(
        {
          episodeNumber: nextRewatchEpisodeNumber,
          watched: true,
        },
        {
          onSuccess: (data) => {
            if (!data.passCompleted) return;
            const nextSeason = nextRewatchableSeasonNumber(entry, activeRewatch.seasonNumber);
            if (nextSeason != null) {
              onContinuationPrompt(nextSeason);
            }
          },
        },
      );
      return;
    }
    markNext.mutate();
  };

  const onStartNextRewatch = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (continuationSeasonNumber == null) return;
    startNextRewatch.mutate(undefined, {
      onSuccess: onDismissContinuation,
    });
  };

  const onDismissNextRewatch = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    onDismissContinuation();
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
          position: 'relative',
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
            style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
          />
        )}
        {activeRewatch && (
          <div
            style={{
              position: 'absolute',
              top: 8,
              left: 8,
              padding: '3px 6px',
              borderRadius: 5,
              background: 'rgba(0,0,0,0.65)',
              color: '#fff',
              fontSize: 10,
              fontWeight: 700,
              fontFamily: 'var(--font-mono)',
            }}
          >
            {activeRewatch.watchedEpisodeCount}
            {activeRewatch.totalEpisodeCount != null ? `/${activeRewatch.totalEpisodeCount}` : ''}
          </div>
        )}
        {(hovered || showContinuationPrompt || touchControlsVisible) && (
          <div
            style={{
              position: 'absolute',
              inset: 0,
              display: 'flex',
              flexDirection: 'column',
              justifyContent: 'flex-end',
              padding: 8,
              background:
                'linear-gradient(180deg, rgba(0,0,0,0) 40%, rgba(0,0,0,0.82) 100%)',
              color: '#fff',
            }}
          >
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'space-between',
                gap: 6,
              }}
            >
              <div
                style={{
                  fontSize: 10,
                  fontFamily: 'var(--font-mono)',
                  fontWeight: 600,
                }}
              >
                {overlayLabel}
              </div>
              {showContinuationPrompt ? (
                <div style={{ display: 'inline-flex', alignItems: 'center', gap: 4 }}>
                  <button
                    type="button"
                    onClick={onStartNextRewatch}
                    disabled={startNextRewatch.isPending}
                    title={`Start S${continuationSeasonNumber} rewatch`}
                    aria-label="Start next season rewatch"
                    style={{
                      width: 22,
                      height: 22,
                      borderRadius: 5,
                      border: '1px solid rgba(255,255,255,0.35)',
                      background: 'rgba(0,0,0,0.55)',
                      color: '#fff',
                      display: 'inline-flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      cursor: startNextRewatch.isPending ? 'wait' : 'pointer',
                      opacity: startNextRewatch.isPending ? 0.5 : 1,
                      padding: 0,
                    }}
                    onMouseEnter={(e) => {
                      if (startNextRewatch.isPending) return;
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
                    <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                      <path d="m5 12 5 5L20 7" />
                    </svg>
                  </button>
                  <button
                    type="button"
                    onClick={onDismissNextRewatch}
                    disabled={startNextRewatch.isPending}
                    title="Not now"
                    aria-label="Dismiss next season rewatch"
                    style={{
                      width: 22,
                      height: 22,
                      borderRadius: 5,
                      border: '1px solid rgba(255,255,255,0.35)',
                      background: 'rgba(0,0,0,0.55)',
                      color: '#fff',
                      display: 'inline-flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      cursor: startNextRewatch.isPending ? 'wait' : 'pointer',
                      opacity: startNextRewatch.isPending ? 0.5 : 1,
                      padding: 0,
                    }}
                    onMouseEnter={(e) => {
                      if (startNextRewatch.isPending) return;
                      e.currentTarget.style.background = 'rgba(255,255,255,0.18)';
                    }}
                    onMouseLeave={(e) => {
                      e.currentTarget.style.background = 'rgba(0,0,0,0.55)';
                    }}
                  >
                    <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                      <path d="M18 6 6 18M6 6l12 12" />
                    </svg>
                  </button>
                </div>
              ) : (
                <button
                  type="button"
                  onClick={onMark}
                  disabled={buttonDisabled}
                  title={markButtonTitle}
                  aria-label={markButtonAriaLabel}
                  style={{
                    width: 24,
                    height: 24,
                    borderRadius: 5,
                    border: '1px solid rgba(255,255,255,0.35)',
                    background: 'rgba(0,0,0,0.55)',
                    color: '#fff',
                    display: 'inline-flex',
                    alignItems: 'center',
                    justifyContent: 'center',
                    cursor: buttonDisabled
                      ? activeRewatch || (!canAdvance && !checking && lastWatched != null)
                        ? 'not-allowed'
                        : 'wait'
                      : 'pointer',
                    opacity: buttonDisabled ? 0.5 : 1,
                    padding: 0,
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
                  <svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                    <path d="M12 5v14M5 12h14" />
                  </svg>
                </button>
              )}
            </div>
          </div>
        )}
      </div>
    </Link>
  );
}

function useMediaQuery(query: string) {
  const [matches, setMatches] = useState(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return false;
    return window.matchMedia(query).matches;
  });

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return;

    const mediaQuery = window.matchMedia(query);
    const update = () => setMatches(mediaQuery.matches);
    update();

    if (typeof mediaQuery.addEventListener === 'function') {
      mediaQuery.addEventListener('change', update);
      return () => mediaQuery.removeEventListener('change', update);
    }

    mediaQuery.addListener(update);
    return () => mediaQuery.removeListener(update);
  }, [query]);

  return matches;
}
