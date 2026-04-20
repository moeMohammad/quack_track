import { useRef, useState } from 'react';
import type { NavFn } from '../types';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { useMe, useUpdateMe } from '../auth/queryHooks';

const BIO_MAX_LENGTH = 280;

type ProfileTab = 'overview' | 'shows' | 'movies' | 'stats' | 'social' | 'reviews';

interface Props {
  onNav: NavFn;
}

export function ProfilePage({ onNav }: Props) {
  const [tab, setTab] = useState<ProfileTab>('overview');
  const me = useMe();
  const user = me.data;
  const displayName = user?.username || '—';
  const avatarInitials = user?.username ? user.username.slice(0, 2).toUpperCase() : '··';

  const tabs: ProfileTab[] = ['overview', 'shows', 'movies', 'stats', 'social', 'reviews'];

  return (
    <div>
      <div
        style={{
          height: 220,
          position: 'relative',
          background: 'var(--bg-elev)',
          borderBottom: '1px solid var(--border-soft)',
          overflow: 'hidden',
        }}
      >
        {user?.bannerUrl && (
          <img
            src={user.bannerUrl}
            alt=""
            style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', objectFit: 'cover' }}
          />
        )}
      </div>

      <div className="container" style={{ marginTop: -72, position: 'relative', zIndex: 10 }}>
        <div style={{ display: 'flex', alignItems: 'flex-end', gap: 24, marginBottom: 32 }}>
          <div
            style={{
              width: 132,
              height: 132,
              borderRadius: '50%',
              border: '4px solid var(--bg)',
              background: 'var(--bg-elev)',
              overflow: 'hidden',
              flexShrink: 0,
            }}
          >
            {user?.avatarUrl ? (
              <img
                src={user.avatarUrl}
                alt={displayName}
                style={{ width: '100%', height: '100%', objectFit: 'cover' }}
              />
            ) : (
              <div
                style={{
                  width: '100%',
                  height: '100%',
                  background: 'oklch(55% 0.08 28)',
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  fontSize: 48,
                  fontWeight: 600,
                  color: '#fff',
                }}
              >
                {avatarInitials}
              </div>
            )}
          </div>
          <div style={{ flex: 1, paddingBottom: 8 }}>
            <h1 style={{ margin: 0, fontSize: 30, fontWeight: 700, letterSpacing: '-0.02em' }}>
              {displayName}
            </h1>
            {user && <EditableBio bio={user.bio} />}
          </div>
        </div>

        <div style={{ display: 'flex', gap: 4, borderBottom: '1px solid var(--border-soft)', marginBottom: 28 }}>
          {tabs.map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              style={{
                padding: '10px 18px',
                fontSize: 13,
                fontWeight: 500,
                textTransform: 'capitalize',
                color: tab === t ? 'var(--text)' : 'var(--text-dim)',
                borderBottom: `2px solid ${tab === t ? 'var(--accent)' : 'transparent'}`,
                marginBottom: -1,
              }}
            >
              {t}
            </button>
          ))}
        </div>

        {tab === 'overview' && <OverviewTab onNav={onNav} />}
        {tab === 'shows' && <ShowListTab onNav={onNav} />}
        {tab === 'movies' && <ShowListTab onNav={onNav} moviesOnly />}
        {tab === 'stats' && <StatsTab />}
        {tab === 'social' && <SocialTab />}
        {tab === 'reviews' && <ReviewsTab />}
      </div>
    </div>
  );
}

function OverviewTab({ onNav }: { onNav: NavFn }) {
  return <EmptyState label="Nothing in your overview yet" onNav={onNav} />;
}

export function ShowListTab({ onNav, moviesOnly = false }: { onNav: NavFn; moviesOnly?: boolean }) {
  return (
    <EmptyState
      label={moviesOnly ? "You haven't added any movies yet" : "You haven't added any shows yet"}
      onNav={onNav}
    />
  );
}

function StatsTab() {
  return (
    <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
      Stats will appear here once you start tracking shows and movies.
    </div>
  );
}

function SocialTab() {
  return (
    <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
      Social feed (followers, friends' recent activity) lives here.
    </div>
  );
}

function ReviewsTab() {
  return (
    <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
      You haven't written any reviews yet.
    </div>
  );
}

function EditableBio({ bio }: { bio: string | null }) {
  const [isEditing, setIsEditing] = useState(false);
  const [draft, setDraft] = useState(bio ?? '');
  const textareaRef = useRef<HTMLTextAreaElement>(null);
  const updateMe = useUpdateMe();

  const startEdit = () => {
    setDraft(bio ?? '');
    updateMe.reset();
    setIsEditing(true);
  };

  const cancel = () => {
    setDraft(bio ?? '');
    updateMe.reset();
    setIsEditing(false);
  };

  const save = () => {
    updateMe.mutate(
      { bio: draft.trim() },
      { onSuccess: () => setIsEditing(false) }
    );
  };

  const overLimit = draft.length > BIO_MAX_LENGTH;
  const unchanged = draft.trim() === (bio ?? '').trim();

  if (!isEditing) {
    return (
      <div
        onClick={startEdit}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') {
            e.preventDefault();
            startEdit();
          }
        }}
        style={{
          margin: '4px 0 10px',
          padding: '4px 8px 4px 0',
          color: bio ? 'var(--text-dim)' : 'var(--text-mute)',
          fontSize: 14,
          maxWidth: 520,
          cursor: 'pointer',
          fontStyle: bio ? 'normal' : 'italic',
        }}
        title="Click to edit bio"
      >
        {bio ? <MarkdownContent content={bio} /> : 'Add a bio'}
      </div>
    );
  }

  return (
    <div style={{ margin: '4px 0 10px', maxWidth: 520, display: 'grid', gap: 8 }}>
      <MarkdownToolbar
        textareaRef={textareaRef}
        value={draft}
        onChange={setDraft}
        maxLength={BIO_MAX_LENGTH}
      />
      <textarea
        ref={textareaRef}
        value={draft}
        onChange={(e) => setDraft(e.target.value)}
        autoFocus
        rows={3}
        placeholder="Tell people a little about yourself..."
        onKeyDown={(e) => {
          if (e.key === 'Escape') {
            e.preventDefault();
            cancel();
          } else if ((e.metaKey || e.ctrlKey) && e.key === 'Enter' && !overLimit && !unchanged) {
            e.preventDefault();
            save();
          }
        }}
        style={{
          padding: '8px 10px',
          background: 'var(--bg-card)',
          border: `1px solid ${overLimit ? 'salmon' : 'var(--border)'}`,
          borderRadius: 8,
          color: 'var(--text)',
          fontSize: 14,
          fontFamily: 'inherit',
          outline: 'none',
          resize: 'vertical',
          minHeight: 72,
          lineHeight: 1.5,
        }}
      />
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 8 }}>
        <span style={{ fontSize: 12, color: overLimit ? 'salmon' : 'var(--text-mute)' }}>
          {draft.length} / {BIO_MAX_LENGTH}
        </span>
        <div style={{ display: 'flex', gap: 8 }}>
          <button
            type="button"
            className="btn btn-ghost"
            onClick={cancel}
            disabled={updateMe.isPending}
          >
            Cancel
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={save}
            disabled={overLimit || unchanged || updateMe.isPending}
          >
            {updateMe.isPending ? 'Saving…' : 'Save'}
          </button>
        </div>
      </div>
      {updateMe.isError && (
        <div style={{ fontSize: 12, color: 'salmon' }}>
          {updateMe.error instanceof Error ? updateMe.error.message : 'Failed to save'}
        </div>
      )}
    </div>
  );
}

function EmptyState({ label, onNav }: { label: string; onNav: NavFn }) {
  return (
    <div style={{ paddingBottom: 80 }}>
      <div
        className="card"
        style={{
          padding: 36,
          maxWidth: 540,
          margin: '0 auto',
          textAlign: 'center',
        }}
      >
        <div style={{ fontSize: 18, fontWeight: 600, marginBottom: 8, letterSpacing: '-0.01em' }}>
          {label}
        </div>
        <p style={{ margin: '0 0 20px', color: 'var(--text-dim)', fontSize: 13.5, lineHeight: 1.6 }}>
          Browse the catalog to pick something to add to your list.
        </p>
        <button className="btn btn-primary" onClick={() => onNav('browse')}>
          Browse catalog
        </button>
      </div>
    </div>
  );
}
