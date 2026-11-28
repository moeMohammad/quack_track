import { useRef, useState } from 'react';
import { useQueryClient, type InfiniteData } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import type { NavFn } from '../types';
import type { PagedResponse, MediaReview } from '../types';
import { MarkdownContent } from '../components/MarkdownContent';
import { Skeleton } from '../components/Skeleton';
import { UserRoleTag } from '../components/UserRoleTag';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { useMe } from '../auth/queryHooks';
import type { AuthUser } from '../auth/types';
import { useUserProfile } from '../users/queryHooks';
import type { FeedItem } from '../feed/api';
import { ShowListTab, ShowListSkeleton } from '../library/ShowListTab';
import { SectionTitleSkeleton } from '../library/PosterGrid';
import { buildUserHref } from '../routing/seoUrls';
import type { ProfileStats, UserProfile } from '../users/api';
import { OverviewTab, OverviewSkeleton } from '../profile/OverviewTab';
import { StatsTab, StatsTabSkeleton } from '../profile/StatsTab';
import { SocialTab, SocialListSkeleton, type SocialListTab } from '../profile/SocialTab';
import { ReviewsTab, ReviewsSkeleton } from '../profile/ReviewsTab';
import { EditableBio } from '../profile/EditableBio';
import { ProfileActions } from '../profile/ProfileActions';
import {
  completeProfileMediaUpload,
  createProfileMediaUpload,
  uploadProfileMediaBlob,
  type ProfileMediaSlot,
} from '../profile/api';
import { ProfileMediaEditor } from '../profile/ProfileMediaEditor';
import { CollectionsTab } from '../collections/CollectionsTab';
import { JsonLd } from '../seo/JsonLdScript';
import { buildBreadcrumbJsonLd, buildProfileJsonLd } from '../seo/jsonLd';
import { Seo } from '../seo/Seo';
import { profileRobots, reviewPageRobots } from '../seo/robots';
import { plainTextSummary, profileSeoTitle } from '../seo/utils';

const ACCEPTED_PROFILE_MEDIA_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);

export type ProfileTab = 'overview' | 'shows' | 'movies' | 'collections' | 'stats' | 'social' | 'reviews';

const PROFILE_TABS: ProfileTab[] = ['overview', 'shows', 'movies', 'collections', 'stats', 'social', 'reviews'];

const JOINED_FORMAT = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' });

function formatJoinedDate(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '—' : JOINED_FORMAT.format(date);
}

function profileSocialHref(profile: UserProfile, routedUsername: string | undefined, section: SocialListTab) {
  const base = routedUsername ? buildUserHref(profile.username) : '/profile';
  return `${base}/social?section=${section}`;
}

interface ProfileMediaEditorState {
  slot: ProfileMediaSlot;
  sourceUrl: string;
}

interface Props {
  onNav: NavFn;
  username?: string;
  tab?: ProfileTab;
}

export function ProfilePage({ onNav, username, tab: tabProp }: Props) {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const tab: ProfileTab = tabProp && PROFILE_TABS.includes(tabProp) ? tabProp : 'overview';
  const setTab = (next: ProfileTab) => {
    const base = username ? buildUserHref(username) : '/profile';
    navigate(next === 'overview' ? base : `${base}/${next}`);
  };
  const me = useMe();
  const viewerUsername = me.data?.username ?? null;
  const targetUsername = username ?? viewerUsername;
  const profileQuery = useUserProfile(targetUsername);
  const profile = profileQuery.data;
  const showingExternalProfile = Boolean(username);
  const user = showingExternalProfile ? profile ?? null : profile ?? me.data ?? null;
  const isAuthenticated = Boolean(me.data);
  const isSelf = profile?.isSelf ?? (!username || username.toLowerCase() === viewerUsername?.toLowerCase());
  const profileIdentityLoading = showingExternalProfile && !profile && profileQuery.isLoading;
  const profileStatsLoading = !profile && (me.isLoading || profileQuery.isLoading);
  const profileContentLoading = !profile && (profileQuery.isLoading || (!targetUsername && me.isLoading));
  const profileContentKey = targetUsername?.toLowerCase() ?? 'none';
  const displayName = user?.username || '—';
  const avatarInitials = user?.username ? user.username.slice(0, 2).toUpperCase() : '··';
  const avatarInputRef = useRef<HTMLInputElement>(null);
  const bannerInputRef = useRef<HTMLInputElement>(null);
  const [editor, setEditor] = useState<ProfileMediaEditorState | null>(null);
  const [mediaError, setMediaError] = useState<string | null>(null);
  const [savingMedia, setSavingMedia] = useState(false);

  const closeEditor = () => {
    if (editor) {
      URL.revokeObjectURL(editor.sourceUrl);
    }
    setEditor(null);
    setMediaError(null);
  };

  const openEditor = (slot: ProfileMediaSlot, file: File | null) => {
    if (!file) {
      return;
    }
    if (!ACCEPTED_PROFILE_MEDIA_TYPES.has(file.type)) {
      setMediaError('Choose a JPG, PNG, or WebP image.');
      return;
    }
    if (editor) {
      URL.revokeObjectURL(editor.sourceUrl);
    }
    setMediaError(null);
    setEditor({
      slot,
      sourceUrl: URL.createObjectURL(file),
    });
  };

  const onAvatarFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    openEditor('avatar', event.currentTarget.files?.[0] ?? null);
    event.currentTarget.value = '';
  };

  const onBannerFileChange = (event: React.ChangeEvent<HTMLInputElement>) => {
    openEditor('banner', event.currentTarget.files?.[0] ?? null);
    event.currentTarget.value = '';
  };

  const saveProfileMedia = async (slot: ProfileMediaSlot, blob: Blob) => {
    setSavingMedia(true);
    setMediaError(null);
    try {
      const upload = await createProfileMediaUpload({
        slot,
        contentType: blob.type || 'image/webp',
        fileSize: blob.size,
      });
      await uploadProfileMediaBlob(upload.uploadUrl, blob, upload.uploadHeaders);
      const updatedUser = await completeProfileMediaUpload({
        slot,
        objectKey: upload.objectKey,
      });

      queryClient.setQueryData(['auth', 'me'], updatedUser);
      queryClient.setQueriesData<UserProfile>(
        { queryKey: ['user-profile'] },
        (current) =>
          current && current.id === updatedUser.id
            ? {
                ...current,
                avatarUrl: updatedUser.avatarUrl,
                bannerUrl: updatedUser.bannerUrl,
              }
            : current,
      );

      if (slot === 'avatar') {
        queryClient.setQueriesData<PagedResponse<FeedItem> | InfiniteData<PagedResponse<FeedItem>>>(
          { queryKey: ['feed'] },
          (current) => updateFeedAvatarCache(current, updatedUser),
        );
        queryClient.setQueriesData<PagedResponse<MediaReview>>(
          { queryKey: ['reviews'] },
          (current) =>
            current
              ? {
                  ...current,
                  content: current.content.map((review) =>
                    review.author.username.toLowerCase() === updatedUser.username.toLowerCase()
                      ? {
                          ...review,
                          author: {
                            ...review.author,
                            avatarUrl: updatedUser.avatarUrl,
                          },
                        }
                      : review,
                  ),
                }
              : current,
        );
        queryClient.setQueriesData<PagedResponse<MediaReview>>(
          { queryKey: ['user-reviews'] },
          (current) =>
            current
              ? {
                  ...current,
                  content: current.content.map((review) =>
                    review.author.username.toLowerCase() === updatedUser.username.toLowerCase()
                      ? {
                          ...review,
                          author: {
                            ...review.author,
                            avatarUrl: updatedUser.avatarUrl,
                          },
                        }
                      : review,
                  ),
                }
              : current,
        );
      }

      closeEditor();
    } catch (error) {
      setMediaError(error instanceof Error ? error.message : 'Could not update profile image');
    } finally {
      setSavingMedia(false);
    }
  };

  const avatarContent = (
    <>
      {user?.avatarUrl ? (
        <img
          className="profile-avatar-media"
          src={user.avatarUrl}
          alt={`${displayName} Avatar`}
          width={132}
          height={132}
        />
      ) : (
        <div
          className="profile-avatar-initials"
        >
          {avatarInitials}
        </div>
      )}
      {user?.emailVerified && <VerifiedBadge />}
    </>
  );

  const profileTitle = tab === 'reviews' ? `${displayName}'s Reviews | QuackTrack` : profileSeoTitle(displayName);
  const loggedTitles = profile ? profile.stats.totalMovies + profile.stats.totalShows : 0;
  const profileDescription = plainTextSummary(
    user?.bio,
    tab === 'reviews' && profile
      ? `${displayName} has written ${profile.stats.reviewsWritten} movie and TV reviews on QuackTrack.`
      : `${displayName} tracks ${loggedTitles} movies and TV shows on QuackTrack.`,
  );
  const reviewPageParam = Number.parseInt(searchParams.get('page') ?? '1', 10);
  const reviewPageNumber = Number.isFinite(reviewPageParam) ? Math.max(1, reviewPageParam) : 1;
  const robots = profile ? reviewPageRobots(tab === 'reviews' ? reviewPageNumber : 1, profileRobots(profile)) : undefined;
  const profileBasePath = username && user ? buildUserHref(user.username) : '/profile';
  const canonicalPath = username && user && tab === 'reviews' ? `${profileBasePath}/reviews` : profileBasePath;
  const profileTabContent = profileContentLoading ? (
    <ProfileTabLoadingSkeleton key={`loading:${tab}:${profileContentKey}`} tab={tab} />
  ) : tab === 'overview' ? (
    <OverviewTab key={`overview:${profileContentKey}`} onNav={onNav} username={targetUsername} isSelf={isSelf} />
  ) : tab === 'shows' ? (
    <ShowListTab
      key={`shows:${profileContentKey}`}
      onNav={onNav}
      username={targetUsername}
      isSelf={isSelf}
      selfUserId={isSelf ? profile?.id ?? null : null}
    />
  ) : tab === 'movies' ? (
    <ShowListTab
      key={`movies:${profileContentKey}`}
      onNav={onNav}
      username={targetUsername}
      isSelf={isSelf}
      selfUserId={isSelf ? profile?.id ?? null : null}
      moviesOnly
    />
  ) : tab === 'collections' ? (
    <CollectionsTab key={`collections:${profileContentKey}`} onNav={onNav} username={targetUsername} isSelf={isSelf} />
  ) : tab === 'stats' ? (
    <StatsTab key={`stats:${profileContentKey}`} onNav={onNav} username={targetUsername} />
  ) : tab === 'social' ? (
    <SocialTab key={`social:${profileContentKey}`} username={targetUsername} isSelf={isSelf} />
  ) : (
    <ReviewsTab key={`reviews:${profileContentKey}`} username={targetUsername} />
  );

  if (showingExternalProfile && !profileIdentityLoading && (profileQuery.isError || !profile)) {
    return (
      <main className="container page-shell" style={{ textAlign: 'center', padding: '60px 20px' }}>
        <Seo
          title="Profile Not Found | QuackTrack"
          description="The requested user profile does not exist on QuackTrack."
          robots="noindex,noarchive"
        />
        <div className="card" style={{ padding: 40, maxWidth: 540, margin: '0 auto' }}>
          <h1 style={{ margin: 0, fontSize: 28, letterSpacing: '-0.02em' }}>User Not Found</h1>
          <p style={{ margin: '12px 0 0', color: 'var(--text-dim)', lineHeight: 1.6 }}>
            The profile for &ldquo;{targetUsername}&rdquo; doesn't exist or is unavailable.
          </p>
        </div>
      </main>
    );
  }

  return (
    <main>
      {user && (
        <>
          <Seo
            title={profileTitle}
            description={profileDescription}
            canonicalPath={canonicalPath}
            imageUrl={user.avatarUrl}
            robots={robots}
          />
          {username && (
            <JsonLd
              items={[
                buildProfileJsonLd({
                  username: user.username,
                  title: profileTitle,
                  canonicalPath,
                  profilePath: profileBasePath,
                  avatarUrl: user.avatarUrl,
                }),
                buildBreadcrumbJsonLd(
                  tab === 'reviews'
                    ? [
                        { name: 'Home', path: '/' },
                        { name: user.username, path: profileBasePath },
                        { name: 'Reviews', path: canonicalPath },
                      ]
                    : [
                        { name: 'Home', path: '/' },
                        { name: user.username, path: profileBasePath },
                      ],
                ),
              ]}
            />
          )}
        </>
      )}
      <div
        style={{
          height: 220,
          position: 'relative',
          background: 'var(--bg-elev)',
          borderBottom: '1px solid var(--border-soft)',
          overflow: 'hidden',
        }}
      >
        {profileIdentityLoading ? (
          <Skeleton className="profile-banner-skeleton" />
        ) : !user?.bannerUrl ? (
          <div
            style={{
              position: 'absolute',
              inset: 0,
              background:
                'linear-gradient(135deg, oklch(28% 0.03 240) 0%, oklch(34% 0.05 75) 100%)',
            }}
          />
        ) : null}
        {user?.bannerUrl && (
          <img
            src={user.bannerUrl}
            alt={`${displayName} Banner`}
            width={1600}
            height={450}
            style={{ position: 'absolute', inset: 0, width: '100%', height: '100%', objectFit: 'cover' }}
          />
        )}
        {isSelf && (
          <>
            <input
              ref={bannerInputRef}
              aria-label="Choose banner image"
              type="file"
              accept="image/jpeg,image/png,image/webp"
              onChange={onBannerFileChange}
              style={{ display: 'none' }}
            />
            <button
              type="button"
              className="btn btn-ghost"
              aria-label="Change banner image"
              title="Change banner image"
              onClick={() => bannerInputRef.current?.click()}
              style={{
                position: 'absolute',
                top: 16,
                right: 16,
                zIndex: 2,
                width: 32,
                height: 32,
                padding: 0,
                background: 'transparent',
                border: 'none',
                color: '#fff',
                filter: 'drop-shadow(0 1px 4px rgba(0,0,0,0.75))',
              }}
            >
              <PencilIcon />
            </button>
          </>
        )}
      </div>

      <div className="container" style={{ marginTop: -72, position: 'relative', zIndex: 10 }}>
        {profileIdentityLoading ? (
          <ProfileHeaderSkeleton />
        ) : (
          <div className="profile-header">
            {isSelf && (
              <input
                ref={avatarInputRef}
                aria-label="Choose avatar image"
                type="file"
                accept="image/jpeg,image/png,image/webp"
                onChange={onAvatarFileChange}
                style={{ display: 'none' }}
              />
            )}
            {isSelf ? (
              <button
                type="button"
                className="profile-avatar profile-avatar-editable"
                aria-label="Change avatar image"
                onClick={() => avatarInputRef.current?.click()}
              >
                {avatarContent}
              </button>
            ) : (
              <div className="profile-avatar">{avatarContent}</div>
            )}
            <div style={{ flex: 1, paddingBottom: 8 }}>
              <div className="profile-title-row">
                <h1 style={{ margin: 0, fontSize: 30, fontWeight: 700, letterSpacing: 0 }}>
                  {displayName}
                </h1>
                <UserRoleTag role={user?.role} />
              </div>
              {user && (isSelf ? <EditableBio bio={user.bio} /> : <ReadOnlyBio bio={user.bio} />)}
              {isSelf && mediaError && !editor && (
                <div style={{ margin: '0 0 10px', fontSize: 12, color: 'salmon' }}>
                  {mediaError}
                </div>
              )}
              {profile && (
                <div className="profile-meta">
                  <span>Joined {formatJoinedDate(profile.createdAt)}</span>
                  <span>·</span>
                  <Link className="profile-meta-link" to={profileSocialHref(profile, username, 'following')}>
                    <strong style={{ color: 'var(--text)', fontVariantNumeric: 'tabular-nums' }}>
                      {profile.followingCount.toLocaleString()}
                    </strong>{' '}
                    following
                  </Link>
                  <Link className="profile-meta-link" to={profileSocialHref(profile, username, 'followers')}>
                    <strong style={{ color: 'var(--text)', fontVariantNumeric: 'tabular-nums' }}>
                      {profile.followersCount.toLocaleString()}
                    </strong>{' '}
                    {profile.followersCount === 1 ? 'follower' : 'followers'}
                  </Link>
                </div>
              )}
            </div>
            {profile && !isSelf && isAuthenticated && (
              <ProfileActions userId={profile.id} username={profile.username} isFollowing={profile.isFollowing} />
            )}
          </div>
        )}

        <StatsBar stats={profile?.stats ?? null} loading={profileStatsLoading} />

        <div className="profile-tabs scroll-tabs">
          {PROFILE_TABS.map((t) => (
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

        {profileTabContent}
      </div>

      {editor && (
        <ProfileMediaEditor
          slot={editor.slot}
          sourceUrl={editor.sourceUrl}
          saving={savingMedia}
          error={mediaError}
          onCancel={closeEditor}
          onSave={saveProfileMedia}
        />
      )}
    </main>
  );
}

function updateFeedAvatarCache(
  current: PagedResponse<FeedItem> | InfiniteData<PagedResponse<FeedItem>> | undefined,
  updatedUser: AuthUser,
) {
  if (!current) {
    return current;
  }

  if ('pages' in current) {
    return {
      ...current,
      pages: current.pages.map((page) => updateFeedAvatarPage(page, updatedUser)),
    };
  }

  return updateFeedAvatarPage(current, updatedUser);
}

function updateFeedAvatarPage(page: PagedResponse<FeedItem>, updatedUser: AuthUser): PagedResponse<FeedItem> {
  return {
    ...page,
    content: page.content.map((item) =>
      item.actor.id === updatedUser.id
        ? {
            ...item,
            actor: {
              ...item.actor,
              avatarUrl: updatedUser.avatarUrl,
            },
          }
        : item,
    ),
  };
}

function PencilIcon() {
  return (
    <svg
      width="19"
      height="19"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.1"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="m15.2 5.2 3.6 3.6" />
      <path d="m4 20 4.1-1 9.8-9.8a2.5 2.5 0 1 0-3.5-3.5L4.6 15.5 4 20Z" />
    </svg>
  );
}

function ReadOnlyBio({ bio }: { bio: string | null }) {
  if (!bio) {
    return null;
  }
  return (
    <div
      style={{
        margin: '4px 0 10px',
        color: 'var(--text-dim)',
        fontSize: 14,
        maxWidth: 520,
      }}
    >
      <MarkdownContent content={bio} />
    </div>
  );
}

function ProfileHeaderSkeleton() {
  return (
    <div className="profile-header" aria-label="Loading profile" aria-busy="true">
      <Skeleton className="skeleton-circle" style={{ width: 132, height: 132, border: '4px solid var(--bg)' }} />
      <div className="profile-header-skeleton-copy">
        <Skeleton style={{ width: 180, height: 34 }} />
        <Skeleton style={{ width: '80%', maxWidth: 420, height: 16 }} />
        <Skeleton style={{ width: '64%', maxWidth: 300, height: 13 }} />
      </div>
    </div>
  );
}

function ProfileTabLoadingSkeleton({ tab }: { tab: ProfileTab }) {
  if (tab === 'shows' || tab === 'movies') {
    return <ShowListSkeleton moviesOnly={tab === 'movies'} />;
  }
  if (tab === 'stats') {
    return <StatsTabSkeleton />;
  }
  if (tab === 'social') {
    return <SocialListSkeleton />;
  }
  if (tab === 'reviews') {
    return <ReviewsSkeleton />;
  }
  if (tab === 'collections') {
    return <CollectionsSkeleton />;
  }
  return <OverviewSkeleton />;
}

function CollectionsSkeleton() {
  return (
    <div style={{ paddingBottom: 80 }} aria-label="Loading collections" aria-busy="true">
      <div className="section-head">
        <SectionTitleSkeleton width={130} />
      </div>
      <div className="collection-folder-grid">
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="card" style={{ padding: 18 }}>
            <Skeleton style={{ width: '100%', height: 80, marginBottom: 14 }} />
            <Skeleton style={{ width: '70%', height: 16, marginBottom: 10 }} />
            <Skeleton style={{ width: '46%', height: 12 }} />
          </div>
        ))}
      </div>
    </div>
  );
}

interface Stat {
  label: string;
  val: string | number;
  mono?: boolean;
  accent?: boolean;
}

function StatsBar({ stats: data, loading = false }: { stats: ProfileStats | null; loading?: boolean }) {
  if (loading || !data) {
    return (
      <div className="card profile-stats-grid" aria-label="Loading profile stats" aria-busy="true">
        {Array.from({ length: 5 }, (_, index) => (
          <div
            key={index}
            style={{
              padding: '18px 20px',
              borderLeft: index === 0 ? 'none' : '1px solid var(--border-soft)',
            }}
          >
            <Skeleton style={{ width: '68%', height: 10, marginBottom: 10 }} />
            <Skeleton style={{ width: index === 4 ? 38 : 58, height: 26 }} />
          </div>
        ))}
      </div>
    );
  }

  const mean = data?.meanScore;
  const stats: Stat[] = [
    { label: 'Total Shows', val: data?.totalShows ?? 0 },
    {
      label: 'Episodes Watched',
      val: (data?.episodesWatched ?? 0).toLocaleString(),
      mono: true,
    },
    { label: 'Total Movies', val: data?.totalMovies ?? 0 },
    { label: 'Days Watched', val: (data?.daysWatched ?? 0).toFixed(1), mono: true },
    {
      label: 'Mean Score',
      val: mean == null ? '—' : mean.toFixed(1),
      mono: true,
      accent: true,
    },
  ];

  return (
    <div
      className="card profile-stats-grid"
    >
      {stats.map((s, i) => (
        <div
          key={s.label}
          style={{
            padding: '18px 20px',
            borderLeft: i === 0 ? 'none' : '1px solid var(--border-soft)',
          }}
        >
          <div
            style={{
              fontSize: 10,
              color: 'var(--text-mute)',
              textTransform: 'uppercase',
              letterSpacing: '0.08em',
              marginBottom: 6,
            }}
          >
            {s.label}
          </div>
          <div
            style={{
              fontSize: 22,
              fontWeight: 600,
              fontFamily: s.mono ? 'var(--font-mono)' : 'inherit',
              color: s.accent ? 'var(--accent)' : 'var(--text)',
              letterSpacing: 0,
            }}
          >
            {s.val}
          </div>
        </div>
      ))}
    </div>
  );
}

