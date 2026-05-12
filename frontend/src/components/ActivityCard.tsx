import { useState, type KeyboardEvent, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import type { FeedItem } from '../feed/api';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb, buildTvEpisodeHref, buildUserHref } from '../routing/seoUrls';
import { posterHatch } from '../utils';
import { useMe } from '../auth/queryHooks';
import { useDeletePost, useLikePost, useUnlikePost } from '../posts/queryHooks';
import { useCreateReport } from '../moderation/queryHooks';
import { ReasonDialog } from '../moderation/ReasonDialog';
import { ConfirmDialog } from '../moderation/ConfirmDialog';
import { ShareCopyToast, type ShareCopyToastNotice } from '../moderation/ShareCopyToast';
import { shareOrCopyUrl } from '../moderation/share';
import { isPrivilegedUserRole } from '../users/roles';
import { Avatar } from './Avatar';
import { MarkdownContent } from './MarkdownContent';
import { PostCommentsPanel } from './PostCommentsPanel';
import { UserRoleTag } from './UserRoleTag';

function timeAgo(iso: string): string {
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return '';
  const seconds = Math.max(0, Math.floor((Date.now() - then) / 1000));
  if (seconds < 60) return `${seconds}s`;
  const minutes = Math.floor(seconds / 60);
  if (minutes < 60) return `${minutes}m`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}h`;
  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d`;
  const months = Math.floor(days / 30);
  if (months < 12) return `${months}mo`;
  return `${Math.floor(months / 12)}y`;
}

interface Props {
  item: FeedItem;
  defaultCommentsOpen?: boolean;
  commentsPageSize?: number;
  commentsSort?: 'oldest' | 'recent';
  highlightCommentId?: string | null;
  fullThread?: boolean;
}

export function ActivityCard({
  item,
  defaultCommentsOpen = false,
  commentsPageSize = 3,
  commentsSort = 'recent',
  highlightCommentId = null,
  fullThread = false,
}: Props) {
  const [commentsOpen, setCommentsOpen] = useState(defaultCommentsOpen);
  const [reasonDialog, setReasonDialog] = useState<null | 'report' | 'delete'>(null);
  const [confirmOwnDelete, setConfirmOwnDelete] = useState(false);
  const [shareNotice, setShareNotice] = useState<ShareCopyToastNotice | null>(null);
  const [warnUser, setWarnUser] = useState(false);
  const me = useMe();
  const likePost = useLikePost();
  const unlikePost = useUnlikePost();
  const deletePost = useDeletePost();
  const createReport = useCreateReport();
  const navigate = useNavigate();
  const media = item.media;
  const posterUrl = media ? tmdbImageUrl(media.posterPath, 'w185') : null;
  const posterDimensions = tmdbImageDimensions('w185', 'poster');
  const hue = media?.mediaType === 'movie' ? 24 : 210;
  const mediaHref = media ? buildMediaHrefFromTmdb(media.mediaType, media.tmdbId, media.parentTitle ?? media.title, media.mediaVariant) : null;
  const reviewHref = reviewActivityHref(item);
  const activityMediaHref = reviewHref ?? mediaHref;
  const actorHref = buildUserHref(item.actor.username);
  const isPost = item.feedItemType === 'post';
  const isWrittenPost = isPost && (item.activityType == null || item.activityType === 'post_created');
  const postHref = `/posts/${item.id}`;
  const cardHref = isPost ? postHref : reviewHref;
  const likePending = likePost.isPending || unlikePost.isPending;
  const viewer = me.data;
  const isOwnPost = Boolean(viewer && viewer.id === item.actor.id);
  const viewerIsStaff = isPrivilegedUserRole(viewer?.role);
  const canDeletePost = isWrittenPost && Boolean(viewer && (isOwnPost || viewerIsStaff));
  const canReportPost = isWrittenPost && Boolean(viewer && !isOwnPost && !viewerIsStaff);
  const canWarnOnDelete = canDeletePost && Boolean(viewer && viewerIsStaff && !isOwnPost);

  const stopCardClick = (event: MouseEvent<HTMLElement>) => {
    event.stopPropagation();
  };

  const stopCardKeyDown = (event: KeyboardEvent<HTMLElement>) => {
    event.stopPropagation();
  };

  const openPost = () => {
    if (cardHref) {
      navigate(cardHref);
    }
  };

  const handleCardKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (!cardHref || (event.key !== 'Enter' && event.key !== ' ')) return;
    event.preventDefault();
    openPost();
  };

  const handleLike = () => {
    if (!viewer) {
      navigate('/login');
      return;
    }
    if (item.likedByViewer) {
      unlikePost.mutate(item.id);
    } else {
      likePost.mutate(item.id);
    }
  };

  const openReportDialog = () => {
    if (!viewer) {
      navigate('/login');
      return;
    }
    createReport.reset();
    setReasonDialog('report');
  };

  const openDeleteDialog = () => {
    if (!viewer) {
      navigate('/login');
      return;
    }
    deletePost.reset();
    setWarnUser(false);
    if (isOwnPost) {
      setConfirmOwnDelete(true);
      return;
    }
    setReasonDialog('delete');
  };

  const closeOwnDeleteDialog = () => {
    setConfirmOwnDelete(false);
  };

  const confirmOwnPostDelete = () => {
    deletePost.mutate(
      { postId: item.id, reason: null, warnUser: false },
      { onSuccess: closeOwnDeleteDialog },
    );
  };

  const closeReasonDialog = () => {
    setReasonDialog(null);
    setWarnUser(false);
  };

  const submitReason = (reason: string) => {
    if (reasonDialog === 'report') {
      createReport.mutate(
        { targetType: 'post', targetId: item.id, reason },
        { onSuccess: closeReasonDialog },
      );
      return;
    }
    if (reasonDialog === 'delete') {
      deletePost.mutate(
        { postId: item.id, reason, warnUser: canWarnOnDelete && warnUser },
        { onSuccess: closeReasonDialog },
      );
    }
  };

  const handleShare = async () => {
    const result = await shareOrCopyUrl(`Post by ${item.actor.username}`, postHref);
    setShareNotice((current) => (result === 'shared' ? null : { id: (current?.id ?? 0) + 1, result }));
  };

  return (
    <article
      className="card"
      style={{
        padding: 0,
        display: 'flex',
        gap: 0,
        overflow: 'hidden',
        minHeight: 100,
        flexDirection: 'column',
      }}
    >
      <div
        role={cardHref ? 'link' : undefined}
        tabIndex={cardHref ? 0 : undefined}
        onClick={openPost}
        onKeyDown={handleCardKeyDown}
        className={`activity-card-main${media ? ' activity-card-main-with-media' : ''}`}
        style={{
          cursor: cardHref ? 'pointer' : 'default',
        }}
      >
        {media && (
          <Link
            to={mediaHref!}
            onClick={stopCardClick}
            onKeyDown={stopCardKeyDown}
            className="activity-card-poster"
            style={{
              ...(posterUrl ? { background: '#000' } : posterHatch(hue)),
            }}
            aria-label={`Open ${media.title}`}
          >
            {posterUrl && (
              <img
                src={posterUrl}
                alt={mediaImageAlt(media.title, media.mediaType)}
                width={posterDimensions.width}
                height={posterDimensions.height}
                loading="lazy"
                decoding="async"
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
            )}
          </Link>
        )}

        <div className="activity-card-content">
          <div className="activity-card-title-row">
            <Link
              to={actorHref}
              onClick={stopCardClick}
              style={{
                padding: 0,
                fontSize: 14,
                fontWeight: 600,
                color: 'var(--accent)',
                textAlign: 'left',
                lineHeight: 1.2,
                textDecoration: 'none',
              }}
            >
              {item.actor.username}
            </Link>
            <UserRoleTag role={item.actor.role} />
          </div>

          <div style={{ fontSize: 13, color: 'var(--text-dim)', lineHeight: 1.4 }}>
            {item.body ? (
              <MarkdownContent content={item.body} />
            ) : item.activityType && media ? (
              <span>
                {activityVerb(item)}{' '}
                <Link
                  to={activityMediaHref!}
                  onClick={stopCardClick}
                  style={{ color: 'var(--accent)', fontWeight: 500, textDecoration: 'none' }}
                >
                  {media.title}
                </Link>
              </span>
            ) : null}
          </div>

          <div className="activity-card-author-row">
            <Link
              to={actorHref}
              aria-label={`Open ${item.actor.username} profile`}
              onClick={stopCardClick}
              style={{ display: 'inline-flex', textDecoration: 'none' }}
            >
              <Avatar name={item.actor.username} imageUrl={item.actor.avatarUrl} hue={28} size={24} />
            </Link>
          </div>
        </div>

        <div className="activity-card-side">
          <div className="activity-card-meta-row" onClick={stopCardClick} onKeyDown={stopCardKeyDown}>
            {isWrittenPost && (
              <div className="activity-card-action-strip">
                <button
                  type="button"
                  className="activity-card-icon-action"
                  onClick={() => void handleShare()}
                  aria-label="Share post"
                  title="Share"
                >
                  <ShareIcon />
                </button>
                {canDeletePost ? (
                  <button
                    type="button"
                    className="activity-card-icon-action"
                    onClick={openDeleteDialog}
                    aria-label="Delete post"
                    title="Delete"
                  >
                    <TrashIcon />
                  </button>
                ) : canReportPost ? (
                  <button
                    type="button"
                    className="activity-card-icon-action"
                    onClick={openReportDialog}
                    aria-label="Report post"
                    title="Report"
                  >
                    <FlagIcon />
                  </button>
                ) : null}
              </div>
            )}
            <span style={{ fontSize: 12, color: 'var(--text-mute)', whiteSpace: 'nowrap' }}>
              {timeAgo(item.createdAt)} ago
            </span>
          </div>
          {isPost && (
            <div
              onClick={stopCardClick}
              style={{ display: 'flex', alignItems: 'center', justifyContent: 'flex-end', gap: 14 }}
            >
              <button
                type="button"
                onClick={handleLike}
                disabled={likePending}
                aria-label={item.likedByViewer ? 'Unlike post' : 'Like post'}
                title={item.likedByViewer ? 'Unlike' : 'Like'}
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 5,
                  padding: '4px 0',
                  color: item.likedByViewer ? 'var(--accent)' : 'var(--text-mute)',
                  fontSize: 12,
                  fontWeight: 700,
                }}
              >
                <HeartIcon filled={item.likedByViewer} />
                <span>{item.likeCount}</span>
              </button>
              <button
                type="button"
                onClick={() => setCommentsOpen((open) => !open)}
                aria-expanded={commentsOpen}
                aria-label="Show comments"
                title="Comments"
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: 5,
                  padding: '4px 0',
                  color: commentsOpen ? 'var(--accent)' : 'var(--text-mute)',
                  fontSize: 12,
                  fontWeight: 700,
                }}
              >
                <CommentIcon />
                <span>{item.commentCount}</span>
              </button>
            </div>
          )}
        </div>
      </div>

      {isPost && commentsOpen && (
        <div style={{ borderTop: '1px solid var(--border-soft)', padding: '14px 20px 16px' }}>
          <PostCommentsPanel
            postId={item.id}
            pageSize={commentsPageSize}
            sort={commentsSort}
            highlightCommentId={highlightCommentId}
            fullThread={fullThread}
          />
        </div>
      )}
      {reasonDialog && (
        <ReasonDialog
          title={reasonDialog === 'report' ? 'Report post' : 'Delete post'}
          submitLabel={reasonDialog === 'report' ? 'Submit report' : 'Delete post'}
          pending={reasonDialog === 'report' ? createReport.isPending : deletePost.isPending}
          error={
            reasonDialog === 'report'
              ? createReport.error?.message ?? null
              : deletePost.error?.message ?? null
          }
          warnOption={reasonDialog === 'delete' && canWarnOnDelete}
          warnValue={warnUser}
          onWarnChange={setWarnUser}
          onCancel={closeReasonDialog}
          onSubmit={submitReason}
        />
      )}
      <ShareCopyToast notice={shareNotice} onDismiss={() => setShareNotice(null)} />
      {confirmOwnDelete && (
        <ConfirmDialog
          title="Delete post"
          message="Are you sure want to delete this post"
          confirmLabel="Delete post"
          pending={deletePost.isPending}
          error={deletePost.error?.message ?? null}
          onCancel={closeOwnDeleteDialog}
          onConfirm={confirmOwnPostDelete}
        />
      )}
    </article>
  );
}

function HeartIcon({ filled }: { filled: boolean }) {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill={filled ? 'currentColor' : 'none'} stroke="currentColor" strokeWidth="2">
      <path d="M20.8 4.6a5.5 5.5 0 0 0-7.8 0L12 5.6l-1-1a5.5 5.5 0 0 0-7.8 7.8l1 1L12 21l7.8-7.6 1-1a5.5 5.5 0 0 0 0-7.8z" />
    </svg>
  );
}

function CommentIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2">
      <path d="M21 15a4 4 0 0 1-4 4H8l-5 3V7a4 4 0 0 1 4-4h10a4 4 0 0 1 4 4z" />
    </svg>
  );
}

function ShareIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <circle cx="18" cy="5" r="3" />
      <circle cx="6" cy="12" r="3" />
      <circle cx="18" cy="19" r="3" />
      <path d="m8.6 10.7 6.8-4.4" />
      <path d="m8.6 13.3 6.8 4.4" />
    </svg>
  );
}

function FlagIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <path d="M5 21V4" />
      <path d="M5 4h11l-1.5 4L16 12H5" />
    </svg>
  );
}

function TrashIcon() {
  return (
    <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden="true">
      <path d="M3 6h18" />
      <path d="M8 6V4h8v2" />
      <path d="M19 6 18 20H6L5 6" />
      <path d="M10 11v5" />
      <path d="M14 11v5" />
    </svg>
  );
}

function activityVerb(item: FeedItem): string {
  switch (item.activityType) {
    case 'status_changed':
      return 'updated their list for';
    case 'episode_watched':
      return `watched S${item.seasonNumber ?? '?'}E${item.episodeNumber ?? '?'} of`;
    case 'movie_watched':
      return 'watched';
    case 'rated_media':
      return 'rated';
    case 'favorite_toggled':
      return 'favorited';
    case 'review_published':
      if (item.seasonNumber != null && item.episodeNumber != null) {
        return `reviewed Season ${item.seasonNumber} Episode ${item.episodeNumber} of`;
      }
      if (item.seasonNumber != null) {
        return `reviewed Season ${item.seasonNumber} of`;
      }
      return 'reviewed';
    case 'followed_user':
      return 'followed';
    default:
      return '';
  }
}

function reviewActivityHref(item: FeedItem): string | null {
  if (item.activityType !== 'review_published' || !item.media || !item.reviewId) {
    return null;
  }
  const anchor = `#review-${item.reviewId}`;
  if (item.media.mediaType === 'tv' && item.seasonNumber != null && item.episodeNumber != null) {
    return `${buildTvEpisodeHref(
      item.media.tmdbId,
      item.media.parentTitle ?? item.media.title,
      item.seasonNumber,
      item.episodeNumber,
    )}${anchor}`;
  }
  if (item.media.mediaType === 'tv' && item.seasonNumber != null) {
    return `${buildMediaHrefFromTmdb(
      item.media.mediaType,
      item.media.tmdbId,
      item.media.parentTitle ?? item.media.title,
      item.media.mediaVariant,
    )}?season=${item.seasonNumber}${anchor}`;
  }
  return `${buildMediaHrefFromTmdb(
    item.media.mediaType,
    item.media.tmdbId,
    item.media.parentTitle ?? item.media.title,
    item.media.mediaVariant,
  )}${anchor}`;
}
