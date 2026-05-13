import { useEffect, useMemo, useRef, useState, useTransition } from 'react';
import { useQueryClient, type InfiniteData } from '@tanstack/react-query';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import type { NavFn } from '../types';
import type { PagedResponse, MediaReview } from '../types';
import { MarkdownContent } from '../components/MarkdownContent';
import { MarkdownToolbar } from '../components/MarkdownToolbar';
import { Skeleton } from '../components/Skeleton';
import { UserRoleTag } from '../components/UserRoleTag';
import { VerifiedBadge } from '../components/VerifiedBadge';
import { useMe, useUpdateMe } from '../auth/queryHooks';
import type { AuthUser } from '../auth/types';
import { ReasonDialog } from '../moderation/ReasonDialog';
import { useCreateReport } from '../moderation/queryHooks';
import {
  useFollowUser,
  useUnfollowUser,
  useUserFollowers,
  useUserFollowing,
  useUserProfile,
} from '../users/queryHooks';
import type { FeedItem } from '../feed/api';
import {
  useMarkNextEpisode,
  useNextAiredEpisode,
  useRemoveLibraryItem,
  useInfiniteUserLibraryStatus,
  useUpsertLibraryItem,
  useUserLibrary,
  useUserLibraryCounts,
} from '../library/queryHooks';
import type {
  LibraryEntryDetail,
  LibrarySeasonSummary,
  LibraryStatus,
  ProfileLibrarySortField,
  SortDirection,
} from '../library/api';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb, buildUserHref } from '../routing/seoUrls';
import { ReviewCard } from '../reviews/ReviewSection';
import { useUserReviews } from '../reviews/queryHooks';
import { posterHatch } from '../utils';
import type { ProfileStats, UserProfile, UserSummary } from '../users/api';
import {
  completeProfileMediaUpload,
  createProfileMediaUpload,
  uploadProfileMediaBlob,
  type ProfileMediaSlot,
} from '../profile/api';
import { ProfileMediaEditor } from '../profile/ProfileMediaEditor';
import { CollectionsTab } from '../collections/CollectionsTab';
import { Seo } from '../seo/Seo';
import { profileRobots, reviewPageRobots } from '../seo/robots';
import { plainTextSummary, profileSeoTitle } from '../seo/utils';

const BIO_MAX_LENGTH = 280;
const ACCEPTED_PROFILE_MEDIA_TYPES = new Set(['image/jpeg', 'image/png', 'image/webp']);
const EMPTY_LIBRARY_ENTRIES: LibraryEntryDetail[] = [];

export type ProfileTab = 'overview' | 'shows' | 'movies' | 'collections' | 'stats' | 'social' | 'reviews';
type SocialListTab = 'following' | 'followers';

const PROFILE_TABS: ProfileTab[] = ['overview', 'shows', 'movies', 'collections', 'stats', 'social', 'reviews'];

const JOINED_FORMAT = new Intl.DateTimeFormat(undefined, { month: 'long', year: 'numeric' });
const SHORT_DATE_FORMAT = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

function formatJoinedDate(iso: string): string {
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '—' : JOINED_FORMAT.format(date);
}

function formatShortDate(iso: string | null | undefined): string {
  if (!iso) return '—';
  const date = new Date(iso);
  return Number.isNaN(date.getTime()) ? '—' : SHORT_DATE_FORMAT.format(date);
}

function socialListTabFromParam(value: string | null): SocialListTab {
  return value === 'followers' ? 'followers' : 'following';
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
  const canonicalPath = username && tab !== 'overview' ? `${profileBasePath}/${tab}` : profileBasePath;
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

  return (
    <main>
      {user && (
        <Seo
          title={profileTitle}
          description={profileDescription}
          canonicalPath={canonicalPath}
          imageUrl={user.avatarUrl}
          robots={robots}
        />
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

function ProfileActions({ userId, username, isFollowing }: { userId: string; username: string; isFollowing: boolean }) {
  const navigate = useNavigate();
  const me = useMe();
  const follow = useFollowUser(username);
  const unfollow = useUnfollowUser(username);
  const createReport = useCreateReport();
  const [reportDialogOpen, setReportDialogOpen] = useState(false);
  const pending = follow.isPending || unfollow.isPending;

  const openReportDialog = () => {
    if (!me.data) {
      navigate('/login');
      return;
    }
    createReport.reset();
    setReportDialogOpen(true);
  };

  const submitReport = (reason: string) => {
    createReport.mutate(
      { targetType: 'user', targetId: userId, reason },
      { onSuccess: () => setReportDialogOpen(false) },
    );
  };

  return (
    <>
      <div style={{ display: 'flex', gap: 8, paddingBottom: 8, flexWrap: 'wrap' }}>
        <button
          className={isFollowing ? 'btn' : 'btn btn-primary'}
          onClick={() => (isFollowing ? unfollow.mutate() : follow.mutate())}
          disabled={pending}
        >
          {isFollowing ? 'Following' : 'Follow'}
        </button>
        <button
          type="button"
          className="btn"
          onClick={openReportDialog}
          disabled={createReport.isPending}
        >
          Report
        </button>
      </div>
      {reportDialogOpen && (
        <ReasonDialog
          title="Report user"
          submitLabel="Submit report"
          pending={createReport.isPending}
          error={createReport.error?.message ?? null}
          onCancel={() => setReportDialogOpen(false)}
          onSubmit={submitReport}
        />
      )}
    </>
  );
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

function SectionTitleSkeleton({ width = 180 }: { width?: number }) {
  return <Skeleton style={{ width, height: 22, marginBottom: 14 }} />;
}

function PosterSkeletonGrid({ count = 6, compact = false }: { count?: number; compact?: boolean }) {
  return (
    <div className={compact ? 'poster-grid poster-grid-compact' : 'profile-list-skeleton-grid'}>
      {Array.from({ length: count }, (_, index) => (
        <div key={index}>
          <Skeleton style={{ aspectRatio: '2 / 3', width: '100%' }} />
          <Skeleton style={{ width: '82%', height: 12, marginTop: 8 }} />
          <Skeleton style={{ width: '46%', height: 10, marginTop: 6 }} />
        </div>
      ))}
    </div>
  );
}

function OverviewSkeleton() {
  return (
    <div className="profile-overview-layout profile-tab-skeleton" aria-label="Loading overview" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        <section>
          <SectionTitleSkeleton width={160} />
          <PosterSkeletonGrid count={8} compact />
        </section>
        <section>
          <SectionTitleSkeleton width={190} />
          <PosterSkeletonGrid count={8} compact />
        </section>
      </div>
    </div>
  );
}

function ShowListSkeleton({ moviesOnly = false }: { moviesOnly?: boolean }) {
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

function StatsTabSkeleton() {
  return (
    <div className="profile-stats-layout" aria-label="Loading stats" aria-busy="true">
      {Array.from({ length: 3 }, (_, index) => (
        <section key={index} style={index === 2 ? { gridColumn: '1 / -1' } : undefined}>
          <SectionTitleSkeleton width={index === 2 ? 180 : 160} />
          <div className="card" style={{ padding: 24 }}>
            <div className="profile-skeleton-section">
              {Array.from({ length: index === 2 ? 5 : 6 }, (_, row) => (
                <Skeleton key={row} style={{ width: `${92 - row * 8}%`, height: index === 2 ? 18 : 13 }} />
              ))}
            </div>
          </div>
        </section>
      ))}
    </div>
  );
}

function SocialListSkeleton() {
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

function ReviewsSkeleton() {
  return (
    <div className="profile-tab-skeleton" aria-label="Loading reviews" aria-busy="true">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 12 }}>
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="card" style={{ padding: 18 }}>
            <Skeleton style={{ width: '42%', height: 18, marginBottom: 14 }} />
            <Skeleton style={{ width: '94%', height: 12, marginBottom: 8 }} />
            <Skeleton style={{ width: '78%', height: 12 }} />
          </div>
        ))}
      </div>
    </div>
  );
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

function OverviewTab({
  onNav,
  username,
  isSelf,
}: {
  onNav: NavFn;
  username: string | null;
  isSelf: boolean;
}) {
  const query = useUserLibrary(username);
  const entries = query.data ?? EMPTY_LIBRARY_ENTRIES;
  const favoriteShows = entries.filter((e) => e.favorite && e.mediaType === 'tv');
  const favoriteMovies = entries.filter((e) => e.favorite && e.mediaType === 'movie');
  const activeRewatches = entries.filter((e) => e.activeRewatch).slice(0, 6);
  const watching = entries.filter((e) => e.status === 'watching' && !e.activeRewatch).slice(0, 6);
  const recentlyCompleted = entries
    .filter((e) => e.status === 'completed')
    .slice(0, 6);

  if (query.isLoading) {
    return <OverviewSkeleton />;
  }

  if (entries.length === 0) {
    return <EmptyState label="Nothing in your overview yet" onNav={onNav} />;
  }

  return (
    <div className="profile-overview-layout">
      <div style={{ display: 'flex', flexDirection: 'column', gap: 32 }}>
        {favoriteShows.length > 0 && (
          <section>
            <div className="section-head"><h2>Favorite Shows</h2></div>
            <PosterGrid entries={favoriteShows} compact />
          </section>
        )}
        {favoriteMovies.length > 0 && (
          <section>
            <div className="section-head"><h2>Favorite Movies</h2></div>
            <PosterGrid entries={favoriteMovies} compact />
          </section>
        )}
        {watching.length > 0 && (
          <section>
            <div className="section-head"><h2>Currently watching</h2></div>
            <PosterGrid entries={watching} canMarkNext={isSelf} compact />
          </section>
        )}
        {activeRewatches.length > 0 && (
          <section>
            <div className="section-head"><h2>Rewatching</h2></div>
            <PosterGrid entries={activeRewatches} compact />
          </section>
        )}
        {recentlyCompleted.length > 0 && (
          <section>
            <div className="section-head"><h2>Recently completed</h2></div>
            <PosterGrid entries={recentlyCompleted} compact />
          </section>
        )}
      </div>
    </div>
  );
}

interface GenreSlice {
  name: string;
  count: number;
  pct: number;
}

function buildGenreBreakdown(entries: LibraryEntryDetail[]): GenreSlice[] {
  const counts = new Map<string, number>();
  for (const e of entries) {
    for (const g of e.genres) {
      counts.set(g, (counts.get(g) ?? 0) + 1);
    }
  }
  if (counts.size === 0) return [];
  const total = Array.from(counts.values()).reduce((a, b) => a + b, 0);
  return Array.from(counts.entries())
    .map(([name, count]) => ({ name, count, pct: (count / total) * 100 }))
    .sort((a, b) => b.count - a.count)
    .slice(0, 8);
}

function GenreBreakdownChart({ genres }: { genres: GenreSlice[] }) {
  const max = Math.max(1, ...genres.map((g) => g.pct));
  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      {genres.map((g, i) => (
        <div key={g.name}>
          <div
            style={{
              display: 'flex',
              justifyContent: 'space-between',
              fontSize: 12,
              marginBottom: 4,
            }}
          >
            <span>{g.name}</span>
            <span style={{ fontFamily: 'var(--font-mono)', color: 'var(--text-dim)' }}>
              {g.count}
            </span>
          </div>
          <div
            style={{
              height: 6,
              background: 'var(--bg-hover)',
              borderRadius: 3,
              overflow: 'hidden',
            }}
          >
            <div
              style={{
                width: `${(g.pct / max) * 100}%`,
                height: '100%',
                background: `oklch(${60 + i * 3}% 0.12 ${40 + i * 30})`,
                borderRadius: 3,
              }}
            />
          </div>
        </div>
      ))}
    </div>
  );
}

function buildScoreDistribution(entries: LibraryEntryDetail[]): number[] {
  const buckets = new Array(10).fill(0) as number[];
  for (const e of entries) {
    if (e.score == null) continue;
    const idx = Math.max(0, Math.min(9, Math.ceil(e.score) - 1));
    buckets[idx] = (buckets[idx] ?? 0) + 1;
  }
  return buckets;
}

function formatRatingCount(count: number) {
  return `${count} ${count === 1 ? 'rating' : 'ratings'}`;
}

function formatRewatchCount(count: number) {
  return `${count} ${count === 1 ? 'rewatch' : 'rewatches'}`;
}

function completedSeasonRatioLabel(entry: LibraryEntryDetail) {
  if (entry.mediaType !== 'tv' || entry.status === 'completed') return null;

  const seasons = entry.seasons.filter((season) => season.seasonNumber > 0);
  if (seasons.length === 0) return null;

  const completed = seasons.filter((season) => season.completed || season.status === 'completed').length;
  if (completed === 0) return null;
  const seasonCount = entry.airedSeasonCount ?? entry.seasonCount ?? seasons.length;
  if (seasonCount <= 0) return null;

  return `${completed}/${seasonCount} ${seasonCount === 1 ? 'season' : 'seasons'}`;
}

function ScoreDistributionChart({ buckets }: { buckets: number[] }) {
  const [hoveredBucket, setHoveredBucket] = useState<number | null>(null);
  const max = Math.max(1, ...buckets);
  return (
    <div>
      <div style={{ display: 'flex', alignItems: 'flex-end', gap: 6, height: 120 }}>
        {buckets.map((v, i) => {
          const countLabel = formatRatingCount(v);
          const tooltipAlign =
            i === 0 ? { left: 0, transform: 'none' }
            : i === buckets.length - 1 ? { right: 0, transform: 'none' }
            : { left: '50%', transform: 'translateX(-50%)' };
          return (
          <div
            key={i}
            style={{
              position: 'relative',
              flex: 1,
              height: '100%',
              display: 'flex',
              flexDirection: 'column',
              alignItems: 'center',
              justifyContent: 'flex-end',
              gap: 6,
            }}
          >
            {v > 0 && hoveredBucket === i && (
              <div
                style={{
                  position: 'absolute',
                  top: 0,
                  ...tooltipAlign,
                  padding: '4px 8px',
                  borderRadius: 6,
                  background: 'var(--bg)',
                  border: '1px solid var(--border)',
                  color: 'var(--text)',
                  fontSize: 11,
                  lineHeight: 1.2,
                  fontFamily: 'var(--font-mono)',
                  whiteSpace: 'nowrap',
                  pointerEvents: 'none',
                  zIndex: 2,
                }}
              >
                {countLabel}
              </div>
            )}
            <div
              role="img"
              aria-label={`Score ${i + 1}: ${countLabel}`}
              tabIndex={v > 0 ? 0 : -1}
              onMouseEnter={() => setHoveredBucket(i)}
              onMouseLeave={() => setHoveredBucket(null)}
              onFocus={() => setHoveredBucket(i)}
              onBlur={() => setHoveredBucket(null)}
              style={{
                position: 'relative',
                width: '100%',
                height: `${(v / max) * 100}%`,
                background: i >= 7 ? 'var(--accent)' : `oklch(55% 0.04 ${200 + i * 5})`,
                borderRadius: '3px 3px 0 0',
                minHeight: v > 0 ? 4 : 0,
                outline: 'none',
              }}
            />
          </div>
          );
        })}
      </div>
      <div style={{ display: 'flex', gap: 6, marginTop: 6 }}>
        {buckets.map((_, i) => (
          <div
            key={i}
            style={{
              flex: 1,
              textAlign: 'center',
              fontSize: 10,
              color: 'var(--text-mute)',
              fontFamily: 'var(--font-mono)',
            }}
          >
            {i + 1}
          </div>
        ))}
      </div>
    </div>
  );
}

type ShowListFilter = 'all' | LibraryStatus;
const PROFILE_LIBRARY_PAGE_SIZE = 50;

type PosterButtonKind = 'tv-next' | 'movie-complete' | 'none';

function posterButtonKind(
  entry: LibraryEntryDetail,
  allowed: boolean,
): PosterButtonKind {
  if (!allowed) return 'none';
  if (entry.mediaType === 'tv') {
    if (entry.status === 'watching' || entry.status === 'planning') return 'tv-next';
    return 'none';
  }
  // movie
  if (entry.status === 'planning') return 'movie-complete';
  return 'none';
}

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
  const [sort, setSort] = useState<ShowListSort>(() =>
    isSelf && selfUserId ? readStoredShowListSort(selfUserId, listKind) : DEFAULT_SHOW_LIST_SORT,
  );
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
    setSort(next);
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
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId);
  const upsert = useUpsertLibraryItem(entry.mediaType, entry.tmdbId);
  const kind = posterButtonKind(entry, canMarkNext);
  const showMarkButton = kind !== 'none';
  const showRemoveFromPlanning = canMarkNext && entry.status === 'planning';
  const isTvPlusButton = kind === 'tv-next';
  const isMovieCheckButton = kind === 'movie-complete';

  const nextAired = useNextAiredEpisode(entry.mediaType, entry.tmdbId, showMarkButton);
  const canAdvance = nextAired.data?.canAdvance === true;
  const lastWatched = nextAired.data?.lastWatched ?? null;
  const checking = nextAired.isLoading;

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

function RemoveFromPlanningButton({
  entry,
  variant = 'list',
  compact = false,
}: {
  entry: LibraryEntryDetail;
  variant?: 'list' | 'poster';
  compact?: boolean;
}) {
  const remove = useRemoveLibraryItem(entry.mediaType, entry.tmdbId);
  const isPoster = variant === 'poster';
  const controlSize = isPoster ? (compact ? 34 : 26) : 22;
  const iconSize = isPoster ? (compact ? 14 : 12) : 10;
  const baseBackground = isPoster ? 'rgba(0,0,0,0.55)' : 'transparent';
  const baseBorder = isPoster ? 'rgba(255,255,255,0.35)' : 'var(--border)';
  const baseColor = isPoster ? '#fff' : 'var(--text-dim)';

  const onRemove = (e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    remove.mutate(undefined, {
      onError: (err) => {
        window.alert(err instanceof Error ? err.message : 'Could not remove from planning');
      },
    });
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
          style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
        />
      )}
    </div>
  );
}

function PosterGrid({
  entries,
  canMarkNext = false,
  compact = false,
}: {
  entries: LibraryEntryDetail[];
  canMarkNext?: boolean;
  compact?: boolean;
}) {
  return (
    <div className={`poster-grid${compact ? ' poster-grid-compact' : ''}`}>
      {entries.map((entry) => (
        <LibraryPoster
          key={`${entry.mediaType}-${entry.tmdbId}`}
          entry={entry}
          canMarkNext={canMarkNext}
        />
      ))}
    </div>
  );
}

function LibraryPoster({
  entry,
  canMarkNext = false,
}: {
  entry: LibraryEntryDetail;
  canMarkNext?: boolean;
}) {
  const posterUrl = tmdbImageUrl(entry.posterPath, 'w342');
  const posterDimensions = tmdbImageDimensions('w342', 'poster');
  const hue = entry.mediaType === 'movie' ? 24 : 210;
  const [hovered, setHovered] = useState(false);
  const touchControlsVisible = useMediaQuery('(max-width: 640px), (hover: none), (pointer: coarse)');
  const compactTouchControls = touchControlsVisible;
  const markNext = useMarkNextEpisode(entry.mediaType, entry.tmdbId);
  const upsert = useUpsertLibraryItem(entry.mediaType, entry.tmdbId);
  const kind = posterButtonKind(entry, canMarkNext);
  const showMarkButton = kind !== 'none';
  const showRemoveFromPlanning = canMarkNext && entry.status === 'planning';
  const isTvPlusButton = kind === 'tv-next';
  const isMovieCheckButton = kind === 'movie-complete';
  const showOverlay = showMarkButton || showRemoveFromPlanning;
  const seasonRatioLabel = completedSeasonRatioLabel(entry);

  const nextAired = useNextAiredEpisode(entry.mediaType, entry.tmdbId, showMarkButton);
  const lastWatched = nextAired.data?.lastWatched ?? null;
  const currentLabel = lastWatched
    ? `S${lastWatched.seasonNumber}E${lastWatched.episodeNumber}`
    : null;
  const canAdvance = nextAired.data?.canAdvance === true;
  const checking = nextAired.isLoading;
  const posterActionSize = compactTouchControls ? 34 : 26;
  const posterActionIconSize = compactTouchControls ? 14 : 12;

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
          background: 'var(--bg-hover)',
          position: 'relative',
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
                justifyContent: compactTouchControls ? 'flex-end' : 'space-between',
                gap: 6,
              }}
            >
              {!compactTouchControls && (
                <div
                  style={{
                    fontSize: 11,
                    fontFamily: 'var(--font-mono)',
                    fontWeight: 600,
                  }}
                >
                  {isMovieCheckButton
                    ? 'Planning'
                    : checking
                      ? '…'
                      : currentLabel ?? 'Not started'}
                </div>
              )}
              <div style={{ display: 'inline-flex', alignItems: 'center', gap: 6 }}>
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
                      width: posterActionSize,
                      height: posterActionSize,
                      borderRadius: 6,
                      border: '1px solid rgba(255,255,255,0.35)',
                      background: 'rgba(0,0,0,0.55)',
                      color: '#fff',
                      display: 'inline-flex',
                      alignItems: 'center',
                      justifyContent: 'center',
                      cursor: buttonDisabled
                        ? !canAdvance && !checking
                          ? 'not-allowed'
                          : 'wait'
                        : 'pointer',
                      opacity: buttonDisabled ? 0.5 : 1,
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
                    {isMovieCheckButton ? (
                      <svg width={posterActionIconSize} height={posterActionIconSize} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                        <path d="m5 12 5 5L20 7" />
                      </svg>
                    ) : (
                      <svg width={posterActionIconSize} height={posterActionIconSize} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
                        <path d="M12 5v14M5 12h14" />
                      </svg>
                    )}
                  </button>
                )}
                {showRemoveFromPlanning && (
                  <RemoveFromPlanningButton entry={entry} variant="poster" compact={compactTouchControls} />
                )}
              </div>
            </div>
          </div>
        )}
      </div>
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


function StatsTab({ onNav, username }: { onNav: NavFn; username: string | null }) {
  const query = useUserLibrary(username);
  const entries = query.data ?? EMPTY_LIBRARY_ENTRIES;

  const scoreDistribution = useMemo(() => buildScoreDistribution(entries), [entries]);
  const genreBreakdown = useMemo(() => buildGenreBreakdown(entries), [entries]);
  const heatmap = useMemo(() => buildActivityHeatmap(entries), [entries]);

  if (query.isLoading) {
    return <StatsTabSkeleton />;
  }

  if (entries.length === 0) {
    return <EmptyState label="No stats to show yet" onNav={onNav} />;
  }

  return (
    <div className="profile-stats-layout">
      <section>
        <div className="section-head"><h2>Genres watched</h2></div>
        <div className="card" style={{ padding: 24 }}>
          {genreBreakdown.length > 0 ? (
            <GenreBreakdownChart genres={genreBreakdown} />
          ) : (
            <EmptyPanel>No genre data yet.</EmptyPanel>
          )}
        </div>
      </section>
      <section>
        <div className="section-head"><h2>Score distribution</h2></div>
        <div className="card" style={{ padding: 24 }}>
          {scoreDistribution.some((v) => v > 0) ? (
            <ScoreDistributionChart buckets={scoreDistribution} />
          ) : (
            <EmptyPanel>Rate titles to see your score distribution.</EmptyPanel>
          )}
        </div>
      </section>
      <section style={{ gridColumn: '1 / -1' }}>
        <div className="section-head"><h2>Watching activity</h2></div>
        <ActivityHeatmap days={heatmap.days} endDate={heatmap.endDate} />
      </section>
    </div>
  );
}

function EmptyPanel({ children }: { children: React.ReactNode }) {
  return (
    <div style={{ color: 'var(--text-mute)', fontSize: 13, padding: '12px 0' }}>
      {children}
    </div>
  );
}

const HEATMAP_WEEKS = 17;
const HEATMAP_DAYS = HEATMAP_WEEKS * 7;

interface ActivityHeatmapData {
  days: number[];
  endDate: Date;
}

function startOfDay(d: Date): Date {
  return new Date(d.getFullYear(), d.getMonth(), d.getDate());
}

function buildActivityHeatmap(entries: LibraryEntryDetail[]): ActivityHeatmapData {
  const end = startOfDay(new Date());
  const start = new Date(end);
  start.setDate(start.getDate() - (HEATMAP_DAYS - 1));
  const days = new Array(HEATMAP_DAYS).fill(0) as number[];

  const bump = (iso: string | null) => {
    if (!iso) return;
    const date = new Date(iso);
    if (Number.isNaN(date.getTime())) return;
    const day = startOfDay(date);
    const diff = Math.floor((day.getTime() - start.getTime()) / 86_400_000);
    if (diff < 0 || diff >= HEATMAP_DAYS) return;
    days[diff] = (days[diff] ?? 0) + 1;
  };

  for (const e of entries) {
    bump(e.completedAt);
    if (e.startedAt && e.startedAt !== e.completedAt) {
      bump(e.startedAt);
    }
  }

  return { days, endDate: end };
}

function ActivityHeatmap({ days, endDate }: ActivityHeatmapData) {
  const max = Math.max(1, ...days);
  const level = (count: number) => {
    if (count <= 0) return 0;
    const ratio = count / max;
    if (ratio > 0.75) return 4;
    if (ratio > 0.5) return 3;
    if (ratio > 0.25) return 2;
    return 1;
  };
  const colorFor = (lvl: number) => {
    if (lvl === 0) return 'var(--bg-hover)';
    return `oklch(${45 + lvl * 8}% ${0.05 + lvl * 0.04} 60)`;
  };

  const start = new Date(endDate);
  start.setDate(start.getDate() - (HEATMAP_DAYS - 1));

  const formatDay = (offset: number) => {
    const d = new Date(start);
    d.setDate(d.getDate() + offset);
    return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  };

  const startLabel = start.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });
  const endLabel = endDate.toLocaleDateString(undefined, { month: 'short', day: 'numeric' });

  return (
    <div className="card" style={{ padding: 20 }}>
      <div style={{ display: 'flex', gap: 3 }}>
        {Array.from({ length: HEATMAP_WEEKS }, (_, w) => (
          <div key={w} style={{ display: 'flex', flexDirection: 'column', gap: 3 }}>
            {Array.from({ length: 7 }, (_, d) => {
              const idx = w * 7 + d;
              const count = days[idx] ?? 0;
              return (
                <div
                  key={d}
                  title={`${formatDay(idx)} · ${count} ${count === 1 ? 'event' : 'events'}`}
                  style={{
                    width: 14,
                    height: 14,
                    borderRadius: 3,
                    background: colorFor(level(count)),
                  }}
                />
              );
            })}
          </div>
        ))}
      </div>
      <div
        style={{
          display: 'flex',
          justifyContent: 'space-between',
          alignItems: 'center',
          marginTop: 14,
          fontSize: 11,
          color: 'var(--text-mute)',
        }}
      >
        <span>{startLabel}</span>
        <div style={{ display: 'flex', alignItems: 'center', gap: 6 }}>
          <span>Less</span>
          {[0, 1, 2, 3, 4].map((l) => (
            <div
              key={l}
              style={{ width: 11, height: 11, borderRadius: 3, background: colorFor(l) }}
            />
          ))}
          <span>More</span>
        </div>
        <span>{endLabel}</span>
      </div>
    </div>
  );
}

function SocialTab({ username, isSelf }: { username: string | null; isSelf: boolean }) {
  const [searchParams, setSearchParams] = useSearchParams();
  const active = socialListTabFromParam(searchParams.get('section'));
  const following = useUserFollowing(username);
  const followers = useUserFollowers(username);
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

function ReviewsTab({ username }: { username: string | null }) {
  const reviewsQuery = useUserReviews(username);
  const reviews = reviewsQuery.data?.content ?? [];

  if (reviewsQuery.isLoading) {
    return <ReviewsSkeleton />;
  }

  if (reviewsQuery.isError) {
    return (
      <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
        Reviews could not be loaded right now.
      </div>
    );
  }

  if (reviews.length === 0) {
    return (
      <div style={{ paddingBottom: 80, color: 'var(--text-dim)', fontSize: 14 }}>
        {username ? `${username} has not written any reviews yet.` : "You haven't written any reviews yet."}
      </div>
    );
  }

  return (
    <div style={{ paddingBottom: 80, display: 'flex', flexDirection: 'column', gap: 12 }}>
      {reviews.map((review) => (
        <ReviewCard key={review.id} review={review} showMedia />
      ))}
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
        <div style={{ fontSize: 18, fontWeight: 600, marginBottom: 8, letterSpacing: 0 }}>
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
