import { useState } from 'react';
import type { NavFn } from '../types';
import { useMe } from '../auth/queryHooks';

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
            {user?.bio && (
              <p
                style={{
                  margin: '4px 0 10px',
                  color: 'var(--text-dim)',
                  fontSize: 14,
                  maxWidth: 520,
                  textWrap: 'pretty',
                }}
              >
                {user.bio}
              </p>
            )}
            <div style={{ display: 'flex', gap: 14, fontSize: 12, color: 'var(--text-mute)' }}>
              {user?.email && <span>{user.email}</span>}
            </div>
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
