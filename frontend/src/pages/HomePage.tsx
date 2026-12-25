import { useDeferredValue, useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import type { NavFn } from '../types';
import { Avatar } from '../components/Avatar';
import { CatalogState } from '../components/CatalogState';
import { FeedFilterMenu } from '../components/FeedFilterMenu';
import { LoadError } from '../components/LoadError';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { ActivityCard } from '../components/ActivityCard';
import { OverlayIconButton } from '../components/OverlayIconButton';
import { PosterFrame } from '../components/PosterFrame';
import { useAutosizeTextarea } from '../components/useAutosizeTextarea';
import { useMediaQuery } from '../components/useMediaQuery';
import { AnnouncementBanner } from '../announcements/AnnouncementBanner';
import { useMe } from '../auth/queryHooks';
import type { FeedScope, FeedType } from '../feed/api';
import { useFeedFilters } from '../feed/filters';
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
import {
  isAiringHorizon,
  isAiringWithinHorizon,
  readStoredAiringHorizon,
  timeUntilAir,
  writeStoredAiringHorizon,
  type AiringHorizon,
} from '../library/airDates';
import { libraryEntryKey } from '../library/entryDisplay';
import { buildEntryHref } from '../routing/seoUrls';
import { JsonLd } from '../seo/JsonLdScript';
import { buildOrganizationJsonLd, buildWebsiteJsonLd } from '../seo/jsonLd';
import { Seo } from '../seo/Seo';
import { alertError } from '../utils';

interface Props {
  onNav: NavFn;
}

const MAX_LEN = 280;

type InProgressMode = 'watch' | 'rewatch';

interface ContinuationPrompt {
  entry: LibraryEntryDetail;
  seasonNumber: number;
}

interface InProgressItem {
  key: string;
  entry: LibraryEntryDetail;
  mode: InProgressMode;
}

export function HomePage({ onNav }: Props) {
  const me = useMe();
  const username = me.data?.username ?? '';
  const avatarUrl = me.data?.avatarUrl ?? null;
  const [feedTab, setFeedTab] = useState<FeedScope>('following');
  const feedFilters = useFeedFilters();

  return (
    <main className="container page-shell">
      <Seo
        title="QuackTrack | Track Movies, TV Shows & Discover What to Watch"
        description="Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place."
        canonicalPath="/"
        type="website"
      />
      <JsonLd items={[buildWebsiteJsonLd(), buildOrganizationJsonLd()]} />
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
                selectedTypes={feedFilters.types}
                active={feedFilters.active}
                onToggle={feedFilters.toggle}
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
                {(['following', 'global'] as FeedScope[]).map((t) => (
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
            filters={feedFilters.types}
            filtersActive={feedFilters.active}
            onResetFilters={feedFilters.reset}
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

function FeedList({
  tab,
  filters,
  filtersActive,
  onResetFilters,
  onNav,
}: {
  tab: FeedScope;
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

  if (feed.isLoadingError) {
    return <LoadError message="Couldn't load activity." onRetry={() => void feed.refetch()} />;
  }

  if (items.length === 0) {
    const following = tab === 'following';
    const title = filtersActive
      ? 'No activity matches these filters'
      : following
        ? 'No activity from people you follow'
        : 'No activity yet';
    const body = filtersActive
      ? 'Enable more activity types to bring more of the feed back.'
      : following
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
        {filtersActive ? (
          <button className="btn" type="button" onClick={onResetFilters}>
            Show everything
          </button>
        ) : (
          <button className="btn btn-primary" onClick={() => onNav('browse')}>
            Browse catalog
          </button>
        )}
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

function InProgressSection({ username, onNav }: { username: string; onNav: NavFn }) {
  const query = useUserLibrary(username || null, { inProgress: true });
  const touchControlsVisible = useMediaQuery('(max-width: 640px), (hover: none), (pointer: coarse)');
  const [continuationPrompts, setContinuationPrompts] = useState<Record<string, ContinuationPrompt>>({});
  const entries = query.data ?? [];
  const items = entries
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
  // A completed show leaves the in-progress list when its rewatch pass ends, so
  // its prompt keeps the card on screen.
  const listedKeys = new Set(entries.map(libraryEntryKey));
  for (const [key, { entry }] of Object.entries(continuationPrompts)) {
    if (!listedKeys.has(key)) {
      items.push({ key: `${key}-rewatch`, entry, mode: 'rewatch' });
    }
  }

  const setContinuationPrompt = (entry: LibraryEntryDetail, seasonNumber: number) => {
    setContinuationPrompts((prev) => ({
      ...prev,
      [libraryEntryKey(entry)]: { entry: { ...entry, activeRewatch: null }, seasonNumber },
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
      {query.isPending ? (
        <CatalogState label="Loading your shows and movies…" />
      ) : query.isLoadingError ? (
        <LoadError message="Couldn't load what you have in progress." onRetry={() => void query.refetch()} />
      ) : items.length === 0 ? (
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
              touchControlsVisible={touchControlsVisible}
              continuationSeasonNumber={
                item.mode === 'rewatch'
                  ? continuationPrompts[libraryEntryKey(item.entry)]?.seasonNumber ?? null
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
  const [horizon, setHorizon] = useState<AiringHorizon>(readStoredAiringHorizon);
  const items = (query.data ?? []).filter((item) => isAiringWithinHorizon(item.airDate, horizon));

  return (
    <section>
      <div className="section-head">
        <h2>Airing soon</h2>
        <select
          className="airing-horizon-select"
          aria-label="Airing soon range"
          value={horizon}
          onChange={(event) => {
            const next = event.currentTarget.value;
            if (!isAiringHorizon(next)) return;
            setHorizon(next);
            writeStoredAiringHorizon(next);
          }}
        >
          <option value="week">Week</option>
          <option value="month">Month</option>
          <option value="year">Year</option>
          <option value="all">All</option>
        </select>
      </div>
      {query.isLoadingError ? (
        <LoadError message="Couldn't load upcoming episodes." onRetry={() => void query.refetch()} />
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
          {query.isLoading
            ? 'Checking TMDB for upcoming episodes…'
            : query.data?.length
              ? 'Nothing airs in this range. Pick a longer one to see later episodes.'
              : 'Track shows to see upcoming episodes here.'}
        </div>
      ) : (
        <div className="card side-card-grid">
          {items.map((item) => (
            <AiringCard key={`${item.mediaType}-${item.tmdbId}-${item.seasonNumber}-${item.episodeNumber}`} item={item} />
          ))}
        </div>
      )}
    </section>
  );
}

function AiringCard({ item }: { item: AiringSoonItem }) {
  return (
    <Link
      to={buildEntryHref(item)}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block' }}
      title={item.title}
    >
      <PosterFrame path={item.posterPath} size="w185" title={item.title} mediaType={item.mediaType}>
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
      </PosterFrame>
    </Link>
  );
}

function StatusComposer({ username, avatarUrl }: { username: string; avatarUrl: string | null }) {
  const [draft, setDraft] = useState('');
  const deferredDraft = useDeferredValue(draft);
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
          placeholder="Write a post…"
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
              <MarkdownContent content={deferredDraft} />
            </div>
          </div>
        )}
      </div>
    </div>
  );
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
  touchControlsVisible,
  continuationSeasonNumber,
  onContinuationPrompt,
  onDismissContinuation,
}: {
  entry: LibraryEntryDetail;
  mode: InProgressMode;
  touchControlsVisible: boolean;
  continuationSeasonNumber: number | null;
  onContinuationPrompt: (seasonNumber: number) => void;
  onDismissContinuation: () => void;
}) {
  const [hovered, setHovered] = useState(false);
  const activeRewatch = mode === 'rewatch' ? entry.activeRewatch : null;
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId, entry.mediaVariant);
  const markRewatchNext = useSetRewatchEpisodeWatched(
    entry.mediaType,
    entry.tmdbId,
    activeRewatch?.seasonNumber ?? 0,
    entry.mediaVariant,
  );
  const startNextRewatch = useStartSeasonRewatch(
    entry.mediaType,
    entry.tmdbId,
    continuationSeasonNumber ?? 0,
    entry.mediaVariant,
  );
  const nextEpisode = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    entry.mediaType === 'tv' && !activeRewatch && (hovered || touchControlsVisible),
    entry.mediaVariant,
  );
  const lastWatched = nextEpisode.data?.lastWatched ?? null;
  const currentLabel = lastWatched
    ? `S${lastWatched.seasonNumber}E${lastWatched.episodeNumber}`
    : null;
  const rewatchLabel = activeRewatch
    ? `Rewatch S${activeRewatch.seasonNumber}E${activeRewatch.nextEpisodeNumber}`
    : null;
  const canAdvance = nextEpisode.data?.canAdvance === true;
  const checking = nextEpisode.isLoading;
  const nextRewatchEpisodeNumber = activeRewatch?.nextEpisodeNumber ?? null;
  const blocked = !activeRewatch && !checking && !canAdvance;
  const buttonDisabled = activeRewatch
    ? markRewatchNext.isPending
    : markNext.isPending || checking || blocked;
  const markButtonTitle = activeRewatch
    ? 'Mark next rewatch episode'
    : blocked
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
          onError: alertError('Could not mark the next rewatch episode'),
        },
      );
      return;
    }
    markNext.mutate(undefined, { onError: alertError('Could not mark the next episode') });
  };

  const onStartNextRewatch = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (continuationSeasonNumber == null) return;
    startNextRewatch.mutate(undefined, {
      onSuccess: onDismissContinuation,
      onError: alertError('Could not start the rewatch'),
    });
  };

  const onDismissNextRewatch = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    onDismissContinuation();
  };

  return (
    <Link
      to={buildEntryHref(entry)}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block' }}
      title={entry.title}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
    >
      <PosterFrame path={entry.posterPath} size="w185" title={entry.title} mediaType={entry.mediaType}>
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
                  <OverlayIconButton
                    icon="check"
                    theme="card"
                    size={22}
                    iconSize={11}
                    title={`Start S${continuationSeasonNumber} rewatch`}
                    label="Start next season rewatch"
                    disabled={startNextRewatch.isPending}
                    onClick={onStartNextRewatch}
                  />
                  <OverlayIconButton
                    icon="close"
                    theme="card"
                    size={22}
                    iconSize={11}
                    title="Not now"
                    label="Dismiss next season rewatch"
                    disabled={startNextRewatch.isPending}
                    accentHover={false}
                    onClick={onDismissNextRewatch}
                  />
                </div>
              ) : (
                <OverlayIconButton
                  icon="plus"
                  theme="card"
                  size={24}
                  iconSize={11}
                  title={markButtonTitle}
                  label={markButtonAriaLabel}
                  disabled={buttonDisabled}
                  disabledCursor={activeRewatch || blocked ? 'not-allowed' : 'wait'}
                  onClick={onMark}
                />
              )}
            </div>
          </div>
        )}
      </PosterFrame>
    </Link>
  );
}
