import { useState, type KeyboardEvent, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import type { FeedItem } from '../feed/api';
import { tmdbImageUrl } from '../catalog/utils';
import { buildEntryHref, buildReviewTargetHref, buildUserHref } from '../routing/seoUrls';
import { posterHatch } from '../utils';
import { useMe } from '../auth/queryHooks';
import { useDeletePost, useLikePost, useUnlikePost } from '../posts/queryHooks';
import { ModerationDialog, type ModerationAction } from '../moderation/ModerationDialog';
import { ShareCopyToast, type ShareCopyToastNotice } from '../moderation/ShareCopyToast';
import { shareOrCopyUrl } from '../moderation/share';
import { timeAgo } from '../notifications/utils';
import { isPrivilegedUserRole } from '../users/roles';
import { Avatar } from './Avatar';
import { FlagIcon, ShareIcon, TrashIcon } from './CardActionIcons';
import { MarkdownContent } from './MarkdownContent';
import { PostCommentsPanel } from './PostCommentsPanel';
import { PosterImage } from './PosterImage';
import { CriticBadge } from './CriticBadge';
import { UserRoleTag } from './UserRoleTag';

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
  const [moderationAction, setModerationAction] = useState<ModerationAction | null>(null);
  const [shareNotice, setShareNotice] = useState<ShareCopyToastNotice | null>(null);
  const me = useMe();
  const likePost = useLikePost();
  const unlikePost = useUnlikePost();
  const deletePost = useDeletePost();
  const navigate = useNavigate();
  const media = item.media;
  const posterUrl = media ? tmdbImageUrl(media.posterPath, 'w185') : null;
  const hue = media?.mediaType === 'movie' ? 24 : 210;
  const mediaHref = media ? buildEntryHref(media) : null;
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

  const stopCardClick = (event: MouseEvent<HTMLElement>) => {
    event.stopPropagation();
  };

  const openPost = () => {
    if (cardHref) {
      navigate(cardHref);
    }
  };

  const handleCardKeyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || !cardHref || (event.key !== 'Enter' && event.key !== ' ')) return;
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

  const openDeleteDialog = () => {
    deletePost.reset();
    setModerationAction('delete');
  };

  const closeModerationDialog = () => setModerationAction(null);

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
            className="activity-card-poster"
            style={{
              ...(posterUrl ? { background: '#000' } : posterHatch(hue)),
            }}
            aria-label={`Open ${media.title}`}
          >
            <PosterImage path={media.posterPath} size="w185" title={media.title} mediaType={media.mediaType} showTitle={false} />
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
            <CriticBadge isCritic={item.actor.isCritic} />
          </div>

          <div style={{ fontSize: 13, color: 'var(--text-dim)', lineHeight: 1.4 }}>
            {item.body ? (
              isWrittenPost ? <MarkdownContent content={item.body} /> : item.body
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
          <div className="activity-card-meta-row" onClick={stopCardClick}>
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
                    onClick={() => setModerationAction('report')}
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
      {moderationAction && (
        <ModerationDialog
          action={moderationAction}
          targetType="post"
          targetId={item.id}
          isOwn={isOwnPost}
          deletion={deletePost}
          onDelete={(input) => deletePost.mutate({ postId: item.id, ...input }, { onSuccess: closeModerationDialog })}
          onClose={closeModerationDialog}
        />
      )}
      <ShareCopyToast notice={shareNotice} onDismiss={() => setShareNotice(null)} />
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

function activityVerb(item: FeedItem): string {
  switch (item.activityType) {
    case 'status_changed':
      return 'updated their list for';
    case 'episode_watched':
      return `watched S${item.seasonNumber ?? '?'}E${item.episodeNumber ?? '?'} of`;
    case 'review_published':
      if (item.seasonNumber != null && item.episodeNumber != null) {
        return `reviewed Season ${item.seasonNumber} Episode ${item.episodeNumber} of`;
      }
      if (item.seasonNumber != null) {
        return `reviewed Season ${item.seasonNumber} of`;
      }
      return 'reviewed';
    default:
      return '';
  }
}

function reviewActivityHref(item: FeedItem): string | null {
  if (item.activityType !== 'review_published' || !item.media || !item.reviewId) {
    return null;
  }
  return `${buildReviewTargetHref(item.media, item.seasonNumber, item.episodeNumber)}#review-${item.reviewId}`;
}
