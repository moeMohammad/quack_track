import { Link } from 'react-router-dom';
import type { FeedItem } from '../feed/api';
import { tmdbImageUrl } from '../catalog/utils';
import { posterHatch } from '../utils';
import { Avatar } from './Avatar';
import { MarkdownContent } from './MarkdownContent';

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

export function ActivityCard({ item }: { item: FeedItem }) {
  const media = item.media;
  const posterUrl = media ? tmdbImageUrl(media.posterPath, 'w185') : null;
  const hue = media?.mediaType === 'movie' ? 24 : 210;
  const mediaHref = media ? `/media/${media.mediaType}/${media.tmdbId}` : null;
  const actorHref = `/u/${encodeURIComponent(item.actor.username)}`;

  return (
    <div
      className="card"
      style={{
        padding: 0,
        display: 'flex',
        gap: 0,
        overflow: 'hidden',
        minHeight: 100,
      }}
    >
      {media && (
        <Link
          to={mediaHref!}
          style={{
            width: 76,
            flexShrink: 0,
            display: 'block',
            ...(posterUrl ? { background: '#000' } : posterHatch(hue)),
          }}
          aria-label={media.title}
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
                to={mediaHref!}
                style={{ color: 'var(--accent)', fontWeight: 500, textDecoration: 'none' }}
              >
                {media.title}
              </Link>
            </span>
          ) : null}
        </div>

        <Link
          to={actorHref}
          aria-label={`Open ${item.actor.username} profile`}
          style={{ display: 'inline-flex', alignSelf: 'flex-start', textDecoration: 'none' }}
        >
          <Avatar name={item.actor.username} imageUrl={item.actor.avatarUrl} hue={28} size={24} />
        </Link>
      </div>

      <div
        style={{
          padding: '16px 20px',
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'flex-start',
          alignItems: 'flex-end',
          flexShrink: 0,
        }}
      >
        <span style={{ fontSize: 12, color: 'var(--text-mute)' }}>{timeAgo(item.createdAt)} ago</span>
      </div>
    </div>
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
      return 'reviewed';
    case 'followed_user':
      return 'followed';
    default:
      return '';
  }
}
