import { useRef, useState } from 'react';
import { Link } from 'react-router-dom';
import type { NavFn } from '../types';
import { Avatar } from '../components/Avatar';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { ActivityCard } from '../components/ActivityCard';
import { useMe } from '../auth/queryHooks';
import { useCreatePost, useFeed } from '../feed/queryHooks';
import {
  useAiringSoon,
  useMarkNextEpisode,
  useNextAiredEpisode,
  useUserLibrary,
} from '../library/queryHooks';
import type { AiringSoonItem, LibraryEntryDetail } from '../library/api';
import { timeUntilAir } from '../library/airDates';
import { tmdbImageUrl } from '../catalog/utils';
import { posterHatch } from '../utils';

interface Props {
  onNav: NavFn;
}

type FeedTab = 'following' | 'global';

const MAX_LEN = 280;

export function HomePage({ onNav }: Props) {
  const me = useMe();
  const username = me.data?.username ?? '';
  const avatarUrl = me.data?.avatarUrl ?? null;
  const [feedTab, setFeedTab] = useState<FeedTab>('following');

  return (
    <div className="container" style={{ paddingTop: 32, paddingBottom: 80 }}>
      <div
        style={{
          display: 'grid',
          gridTemplateColumns: '1fr 320px',
          gap: 32,
          alignItems: 'start',
        }}
      >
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

          <div style={{ marginBottom: 20 }}>
            <StatusComposer username={username} avatarUrl={avatarUrl} />
          </div>

          <FeedList tab={feedTab} onNav={onNav} />
        </div>

        <aside
          style={{
            display: 'flex',
            flexDirection: 'column',
            gap: 28,
            position: 'sticky',
            top: 76,
          }}
        >
          <AiringSoonSection username={username} />
          <InProgressSection username={username} onNav={onNav} />
        </aside>
      </div>
    </div>
  );
}

function FeedList({ tab, onNav }: { tab: FeedTab; onNav: NavFn }) {
  const feed = useFeed(tab);
  const items = feed.data?.content ?? [];

  if (feed.isLoading) {
    return (
      <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center' }}>
        Loading activity…
      </div>
    );
  }

  if (items.length === 0) {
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
    </div>
  );
}

function InProgressSection({ username, onNav }: { username: string; onNav: NavFn }) {
  const query = useUserLibrary(username || null, { status: 'watching' });
  const entries = (query.data ?? []).slice(0, 4);

  return (
    <section>
      <div className="section-head">
        <h2>In progress</h2>
      </div>
      {entries.length === 0 ? (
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
        <div
          className="card"
          style={{
            padding: 10,
            display: 'grid',
            gridTemplateColumns: '1fr 1fr',
            gap: 10,
          }}
        >
          {entries.map((entry) => (
            <InProgressCard key={`${entry.mediaType}-${entry.tmdbId}`} entry={entry} />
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
        <div
          className="card"
          style={{
            padding: 10,
            display: 'grid',
            gridTemplateColumns: '1fr 1fr',
            gap: 8,
          }}
        >
          {items.slice(0, 4).map((item) => (
            <AiringCard key={`${item.mediaType}-${item.tmdbId}-${item.seasonNumber}-${item.episodeNumber}`} item={item} />
          ))}
        </div>
      )}
    </section>
  );
}

function AiringCard({ item }: { item: AiringSoonItem }) {
  const posterUrl = tmdbImageUrl(item.posterPath, 'w342');
  const hue = 210;
  return (
    <Link
      to={`/media/${item.mediaType}/${item.tmdbId}`}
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
            alt={item.title}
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

function InProgressCard({ entry }: { entry: LibraryEntryDetail }) {
  const [hovered, setHovered] = useState(false);
  const posterUrl = tmdbImageUrl(entry.posterPath, 'w342');
  const hue = entry.mediaType === 'movie' ? 24 : 210;
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId);
  const nextEpisode = useNextAiredEpisode(
    entry.mediaType,
    entry.tmdbId,
    entry.mediaType === 'tv',
  );
  const lastWatched = nextEpisode.data?.lastWatched ?? null;
  const currentLabel = lastWatched
    ? `S${lastWatched.seasonNumber}E${lastWatched.episodeNumber}`
    : null;
  const canAdvance = nextEpisode.data?.canAdvance === true;
  const checking = nextEpisode.isLoading;
  const buttonDisabled =
    markNext.isPending || checking || (lastWatched != null && !canAdvance);

  const onMark = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    markNext.mutate();
  };

  return (
    <Link
      to={`/media/${entry.mediaType}/${entry.tmdbId}`}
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
            alt={entry.title}
            style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
          />
        )}
        {hovered && (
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
                {checking ? '…' : currentLabel ?? 'Not started'}
              </div>
              <button
                type="button"
                onClick={onMark}
                disabled={buttonDisabled}
                title={
                  !canAdvance && !checking && lastWatched != null
                    ? 'No new episodes aired yet'
                    : 'Mark next episode'
                }
                aria-label="Mark next episode"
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
                    ? !canAdvance && !checking && lastWatched != null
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
            </div>
          </div>
        )}
      </div>
    </Link>
  );
}
