import { useState } from 'react';
import type { ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { buildUserHref } from '../routing/seoUrls';
import type { NavFn } from '../types';
import { ActivityCard } from '../components/ActivityCard';
import { Avatar } from '../components/Avatar';
import { FeedFilterMenu } from '../components/FeedFilterMenu';
import { LoadError } from '../components/LoadError';
import { useDebouncedValue } from '../components/useDebouncedValue';
import { AnnouncementBanner } from '../announcements/AnnouncementBanner';
import { useMe } from '../auth/queryHooks';
import { useFeedFilters } from '../feed/filters';
import { useInfiniteFeed } from '../feed/queryHooks';
import { useUserSearch } from '../users/queryHooks';
import type { UserSummary } from '../users/api';
import { Seo } from '../seo/Seo';
import { NOINDEX_ROBOTS } from '../seo/robots';

interface Props {
  onNav: NavFn;
}

export function SocialPage({ onNav }: Props) {
  const me = useMe();
  const [peopleQuery, setPeopleQuery] = useState('');
  const feedFilters = useFeedFilters();
  const trimmedPeopleQuery = peopleQuery.trim();
  const debouncedPeopleQuery = useDebouncedValue(trimmedPeopleQuery);
  const userSearch = useUserSearch(debouncedPeopleQuery);
  const feed = useInfiniteFeed('global', feedFilters.types);
  const people = userSearch.data ?? [];
  const posts = feed.data?.pages.flatMap((page) => page.content) ?? [];

  return (
    <main className="container page-shell" style={{ maxWidth: 860 }}>
      <Seo
        title="Community Feed | QuackTrack"
        description="See what QuackTrack members are watching, rating, reviewing, and discussing."
        canonicalPath="/social"
        robots={NOINDEX_ROBOTS}
        type="website"
      />
      <div style={{ marginBottom: 22 }}>
        <h1 style={{ margin: 0, fontSize: 22, fontWeight: 600, letterSpacing: '-0.02em' }}>Social</h1>
      </div>

      <AnnouncementBanner placement="social" />

      <section style={{ marginBottom: 28 }}>
        <div className="section-head">
          <h2>Find People</h2>
        </div>
        <div className="card" style={{ padding: 14 }}>
          <input
            value={peopleQuery}
            onChange={(event) => setPeopleQuery(event.currentTarget.value)}
            placeholder="Search people by username…"
            style={{
              width: '100%',
              height: 38,
              background: 'var(--bg-card)',
              color: 'var(--text)',
              border: '1px solid var(--border)',
              borderRadius: 6,
              outline: 'none',
              padding: '0 12px',
              fontSize: 13,
              fontFamily: 'inherit',
            }}
          />
          <PeopleSearchResults
            query={trimmedPeopleQuery}
            people={people}
            loading={userSearch.isLoading || trimmedPeopleQuery !== debouncedPeopleQuery}
            error={userSearch.isError}
          />
        </div>
      </section>

      {!me.isPending && !me.data && (
        <div
          className="card"
          style={{
            padding: 16,
            marginBottom: 22,
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            gap: 12,
            flexWrap: 'wrap',
            background: 'var(--bg-card)',
          }}
        >
          <div style={{ fontSize: 13, color: 'var(--text-dim)', lineHeight: 1.5 }}>
            Sign up to post updates, follow friends, and build your own list.
          </div>
          <div style={{ display: 'flex', gap: 8 }}>
            <button className="btn" onClick={() => onNav('login')}>
              Log in
            </button>
            <button className="btn btn-primary" onClick={() => onNav('signup')}>
              Sign up
            </button>
          </div>
        </div>
      )}

      <section>
        <div className="section-head">
          <h2>Posts</h2>
          <FeedFilterMenu
            selectedTypes={feedFilters.types}
            active={feedFilters.active}
            onToggle={feedFilters.toggle}
          />
        </div>
        {feed.isLoading ? (
          <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
            Loading posts…
          </div>
        ) : feed.isLoadingError ? (
          <LoadError message="Could not load posts." onRetry={() => void feed.refetch()} />
        ) : posts.length === 0 && feedFilters.active ? (
          <div className="card" style={{ padding: 24, textAlign: 'center' }}>
            <h3 style={{ margin: 0, fontSize: 16, fontWeight: 600, letterSpacing: '-0.02em' }}>
              No activity matches these filters
            </h3>
            <p
              style={{
                margin: '8px auto 16px',
                color: 'var(--text-dim)',
                lineHeight: 1.6,
                fontSize: 13,
                maxWidth: 360,
              }}
            >
              Enable more activity types to bring more of the feed back.
            </p>
            <button className="btn" type="button" onClick={feedFilters.reset}>
              Show everything
            </button>
          </div>
        ) : posts.length === 0 ? (
          <div className="card" style={{ padding: 24, color: 'var(--text-dim)', textAlign: 'center', fontSize: 13 }}>
            No posts yet
          </div>
        ) : (
          <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
            {posts.map((item) => (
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
        )}
      </section>
    </main>
  );
}

function PeopleSearchResults({
  query,
  people,
  loading,
  error,
}: {
  query: string;
  people: UserSummary[];
  loading: boolean;
  error: boolean;
}) {
  if (query.length < 2) {
    return null;
  }

  if (loading) {
    return <SearchState>Searching people…</SearchState>;
  }

  if (error) {
    return <SearchState>People search failed.</SearchState>;
  }

  if (people.length === 0) {
    return <SearchState>No people found</SearchState>;
  }

  return (
    <div style={{ display: 'flex', flexWrap: 'wrap', gap: 10, marginTop: 14 }}>
      {people.map((person) => (
        <Link
          key={person.id}
          to={buildUserHref(person.username)}
          aria-label={person.username}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 10,
            padding: '8px 10px',
            borderRadius: 6,
            background: 'var(--bg-card)',
            border: '1px solid var(--border-soft)',
            color: 'var(--text)',
          }}
        >
          <Avatar
            name={person.username}
            imageUrl={person.avatarUrl}
            size={34}
            style={{ borderRadius: 6, fontSize: 12, fontWeight: 700, cursor: 'inherit' }}
          />
          <span style={{ fontSize: 13, fontWeight: 600 }}>{person.username}</span>
        </Link>
      ))}
    </div>
  );
}

function SearchState({ children }: { children: ReactNode }) {
  return (
    <div style={{ marginTop: 12, color: 'var(--text-dim)', fontSize: 12.5 }}>
      {children}
    </div>
  );
}
