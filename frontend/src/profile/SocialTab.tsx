import { useState } from 'react';
import { Link, useSearchParams } from 'react-router-dom';
import { Skeleton } from '../components/Skeleton';
import { useUserFollowers, useUserFollowing } from '../users/queryHooks';
import type { UserSummary } from '../users/api';
import { buildUserHref } from '../routing/seoUrls';

export type SocialListTab = 'following' | 'followers';

function socialListTabFromParam(value: string | null): SocialListTab {
  return value === 'followers' ? 'followers' : 'following';
}

export function SocialListSkeleton() {
  return (
    <div className="profile-split-layout" aria-label="Loading social list" aria-busy="true">
      <aside>
        <div className="profile-side-nav">
          <Skeleton style={{ width: 48, height: 10, marginBottom: 10 }} />
          <div className="profile-side-nav-list">
            <Skeleton style={{ width: 90, height: 32 }} />
            <Skeleton style={{ width: 90, height: 32 }} />
          </div>
        </div>
      </aside>
      <div className="profile-social-skeleton-grid">
        <SocialPeopleSkeletonTiles />
      </div>
    </div>
  );
}

function SocialPeopleSkeleton() {
  return (
    <div className="profile-social-skeleton-grid" aria-label="Loading social list" aria-busy="true">
      <SocialPeopleSkeletonTiles />
    </div>
  );
}

function SocialPeopleSkeletonTiles() {
  return (
    <>
      {Array.from({ length: 6 }, (_, index) => (
        <Skeleton key={index} style={{ width: 100, height: 100 }} />
      ))}
    </>
  );
}

export function SocialTab({ username, isSelf }: { username: string | null; isSelf: boolean }) {
  const [searchParams, setSearchParams] = useSearchParams();
  const active = socialListTabFromParam(searchParams.get('section'));
  const following = useUserFollowing(active === 'following' ? username : null);
  const followers = useUserFollowers(active === 'followers' ? username : null);
  const activeQuery = active === 'following' ? following : followers;
  const people = activeQuery.data ?? [];
  const loading = activeQuery.isLoading;

  const setActive = (item: SocialListTab) => {
    const next = new URLSearchParams(searchParams);
    next.set('section', item);
    setSearchParams(next, { replace: true });
  };

  return (
    <div className="profile-split-layout">
      <aside>
        <div className="profile-side-nav">
          <div
            style={{
              fontSize: 10,
              textTransform: 'uppercase',
              letterSpacing: '0.08em',
              color: 'var(--text-mute)',
              marginBottom: 10,
            }}
          >
            Social
          </div>
          <div className="profile-side-nav-list">
            {(['following', 'followers'] as SocialListTab[]).map((item) => (
              <button
                key={item}
                type="button"
                aria-pressed={active === item}
                onClick={() => setActive(item)}
                style={{
                  padding: '8px 12px',
                  borderRadius: 6,
                  fontSize: 13,
                  textAlign: 'left',
                  textTransform: 'capitalize',
                  background: active === item ? 'var(--bg-hover)' : 'transparent',
                  color: active === item ? 'var(--text)' : 'var(--text-dim)',
                  border: 'none',
                  cursor: 'pointer',
                  fontFamily: 'inherit',
                }}
              >
                {item}
              </button>
            ))}
          </div>
        </div>
      </aside>

      <div>
        {loading ? (
          <SocialPeopleSkeleton />
        ) : people.length === 0 ? (
          <div style={{ color: 'var(--text-dim)', fontSize: 14 }}>
            {emptySocialMessage(active, username, isSelf)}
          </div>
        ) : (
          <div style={{ display: 'flex', flexWrap: 'wrap', gap: 16 }}>
            {people.map((person) => (
              <ProfileSocialTile key={person.id} user={person} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

function emptySocialMessage(tab: SocialListTab, username: string | null, isSelf: boolean) {
  if (tab === 'followers') {
    return 'No followers yet.';
  }
  if (isSelf) {
    return 'You are not following anyone yet.';
  }
  return `${username ?? 'This user'} is not following anyone yet.`;
}

function ProfileSocialTile({ user }: { user: UserSummary }) {
  const [hovered, setHovered] = useState(false);
  const initials = user.username.slice(0, 2).toUpperCase();

  return (
    <Link
      to={buildUserHref(user.username)}
      title={user.username}
      aria-label={user.username}
      onMouseEnter={() => setHovered(true)}
      onMouseLeave={() => setHovered(false)}
      onFocus={() => setHovered(true)}
      onBlur={() => setHovered(false)}
      style={{
        width: 100,
        height: 100,
        borderRadius: 6,
        overflow: 'hidden',
        position: 'relative',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: 'oklch(55% 0.08 28)',
        color: '#fff',
        fontWeight: 700,
        fontSize: 28,
      }}
    >
      {user.avatarUrl ? (
        <img
          src={user.avatarUrl}
          alt={`${user.username} Avatar`}
          width={100}
          height={100}
          loading="lazy"
          decoding="async"
          style={{ width: '100%', height: '100%', objectFit: 'cover' }}
        />
      ) : (
        initials
      )}
      {hovered && (
        <span
          style={{
            position: 'absolute',
            inset: 0,
            display: 'flex',
            alignItems: 'flex-end',
            justifyContent: 'center',
            padding: 8,
            background: 'linear-gradient(180deg, rgba(0,0,0,0.05) 0%, rgba(0,0,0,0.72) 100%)',
            color: '#fff',
            fontSize: 12,
            fontWeight: 600,
            textAlign: 'center',
          }}
        >
          {user.username}
        </span>
      )}
    </Link>
  );
}
