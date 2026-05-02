import { useState, type KeyboardEvent, type MouseEvent } from 'react';
import { Link, useNavigate } from 'react-router-dom';
import type { FeedItem } from '../feed/api';
import { tmdbImageUrl } from '../catalog/utils';
import { posterHatch } from '../utils';
import { useMe } from '../auth/queryHooks';
import { useLikePost, useUnlikePost } from '../posts/queryHooks';
import { Avatar } from './Avatar';
import { MarkdownContent } from './MarkdownContent';
import { PostCommentsPanel } from './PostCommentsPanel';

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
  const me = useMe();
  const likePost = useLikePost();
  const unlikePost = useUnlikePost();
  const navigate = useNavigate();
  const media = item.media;
  const posterUrl = media ? tmdbImageUrl(media.posterPath, 'w185') : null;
  const hue = media?.mediaType === 'movie' ? 24 : 210;
  const mediaHref = media ? `/media/${media.mediaType}/${media.tmdbId}` : null;
  const reviewHref = reviewActivityHref(item);
  const activityMediaHref = reviewHref ?? mediaHref;
  const actorHref = `/u/${encodeURIComponent(item.actor.username)}`;
  const isPost = item.feedItemType === 'post';
  const postHref = `/posts/${item.id}`;
  const cardHref = isPost ? postHref : reviewHref;
  const likePending = likePost.isPending || unlikePost.isPending;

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
    if (!me.data) {
      navigate('/login');
      return;
    }
    if (item.likedByViewer) {
      unlikePost.mutate(item.id);
    } else {
      likePost.mutate(item.id);
    }
  };

  return (
    <div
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
        style={{
          display: 'flex',
          minHeight: 100,
          cursor: cardHref ? 'pointer' : 'default',
          outline: 'none',
        }}
      >
        {media && (
          <Link
            to={mediaHref!}
            onClick={stopCardClick}
            onKeyDown={stopCardKeyDown}
            style={{
              width: 76,
              flexShrink: 0,
              display: 'block',
              color: 'inherit',
              textDecoration: 'none',
              ...(posterUrl ? { background: '#000' } : posterHatch(hue)),
            }}
            aria-label={`Open ${media.title}`}
          >
            {posterUrl && (
              <img
                src={posterUrl}
                alt={media.title}
                style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
              />
            )}
          </Link>
        )}

        <div
          style={{
            flex: 1,
            minWidth: 0,
            padding: '16px 20px',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'center',
            gap: 8,
          }}
        >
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
              alignSelf: 'flex-start',
              textDecoration: 'none',
            }}
          >
            {item.actor.username}
          </Link>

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

          <div style={{ display: 'flex', alignItems: 'center', gap: 12, flexWrap: 'wrap' }}>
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

        <div
          style={{
            padding: '16px 20px',
            display: 'flex',
            flexDirection: 'column',
            justifyContent: 'space-between',
            alignItems: 'flex-end',
            flexShrink: 0,
            minWidth: 96,
          }}
        >
          <span style={{ fontSize: 12, color: 'var(--text-mute)' }}>{timeAgo(item.createdAt)} ago</span>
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
    </div>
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
    return `/media/tv/${item.media.tmdbId}/seasons/${item.seasonNumber}/episodes/${item.episodeNumber}${anchor}`;
  }
  if (item.media.mediaType === 'tv' && item.seasonNumber != null) {
    return `/media/tv/${item.media.tmdbId}?season=${item.seasonNumber}${anchor}`;
  }
  return `/media/${item.media.mediaType}/${item.media.tmdbId}${anchor}`;
}
