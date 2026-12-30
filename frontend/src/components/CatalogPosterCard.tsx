import { Link } from 'react-router-dom';
import type { MediaSummary } from '../types';
import {
  formatReleaseYear,
  mediaImageAlt,
  tmdbArtworkUrl,
  tmdbImageDimensions,
} from '../catalog/utils';
import { buildMediaHref } from '../routing/seoUrls';
import { posterHatch } from '../utils';
import { PosterFallback } from './PosterFallback';
import { RetryImage } from './RetryImage';

interface Props {
  media: MediaSummary;
  rank?: number;
  reason?: string;
  onOpen?: () => void;
  priority?: boolean;
}

export function CatalogPosterCard({ media, rank, reason, onOpen, priority = false }: Props) {
  const artUrl = tmdbArtworkUrl(media.posterPath, media.backdropPath, 'w342', 'w780');
  const isBackdropFallback = !media.posterPath && Boolean(media.backdropPath);
  const imageDimensions = tmdbImageDimensions(isBackdropFallback ? 'w780' : 'w342', isBackdropFallback ? 'backdrop' : 'poster');
  const imageAlt = mediaImageAlt(media.title, media.mediaType, isBackdropFallback ? 'backdrop' : 'poster');

  return (
    <Link
      to={buildMediaHref(media)}
      onClick={onOpen}
      style={{
        color: 'inherit',
        textDecoration: 'none',
        display: 'block',
        minWidth: 0,
        height: '100%',
      }}
    >
      <article
        style={{
          minWidth: 0,
          height: '100%',
          position: 'relative',
          display: 'flex',
          flexDirection: 'column',
        }}
      >
        <div
          style={{
            aspectRatio: '2 / 3',
            background: 'var(--bg-elev)',
            position: 'relative',
            overflow: 'hidden',
            borderRadius: 'var(--radius-lg)',
            border: '1px solid var(--border-soft)',
            boxShadow: 'var(--shadow)',
            ...(!artUrl ? posterHatch(media.mediaType === 'movie' ? 24 : 210) : {}),
          }}
        >
          {artUrl ? (
            <RetryImage
              src={artUrl}
              alt={imageAlt}
              width={imageDimensions.width}
              height={imageDimensions.height}
              loading={priority ? 'eager' : 'lazy'}
              fetchPriority={priority ? 'high' : undefined}
              decoding="async"
              style={{
                width: '100%',
                height: '100%',
                objectFit: 'cover',
                display: 'block',
                transform: isBackdropFallback ? 'scale(1.08)' : undefined,
              }}
              fallback={<PosterFallback title={media.title} label={imageAlt} mediaType={media.mediaType} showTitle />}
            />
          ) : (
            <div
              style={{
                position: 'absolute',
                inset: 0,
                display: 'flex',
                alignItems: 'center',
                justifyContent: 'center',
                fontSize: 11,
                fontFamily: 'var(--font-mono)',
                color: 'rgba(255,255,255,0.78)',
                letterSpacing: '0.06em',
                textTransform: 'uppercase',
                padding: 12,
                textAlign: 'center',
              }}
            >
              TMDB art pending
            </div>
          )}

          {typeof rank === 'number' && (
            <div
              style={{
                position: 'absolute',
                top: 10,
                left: 10,
                background: 'rgba(8, 10, 8, 0.78)',
                color: 'var(--accent)',
                padding: '4px 7px',
                borderRadius: 999,
                fontSize: 11,
                fontWeight: 700,
                fontFamily: 'var(--font-mono)',
              }}
            >
              #{rank}
            </div>
          )}
        </div>

        <div style={{ paddingTop: 12, display: 'flex', flexDirection: 'column', gap: 6, minWidth: 0 }}>
          <div style={{ minWidth: 0 }}>
            <div
              style={{
                fontSize: 14,
                fontWeight: 600,
                lineHeight: 1.4,
                minWidth: 0,
                display: '-webkit-box',
                WebkitLineClamp: 2,
                WebkitBoxOrient: 'vertical',
                overflow: 'hidden',
                minHeight: 40,
              }}
            >
              {media.title}
            </div>
            <div
              style={{
                fontSize: 11,
                color: 'var(--text-dim)',
                marginTop: 4,
                display: 'flex',
                alignItems: 'center',
                gap: 7,
                minWidth: 0,
              }}
            >
              <span
                aria-hidden
                style={{
                  width: 8,
                  height: 8,
                  borderRadius: 999,
                  background: media.mediaType === 'movie' ? 'var(--accent)' : '#55b2ff',
                  flexShrink: 0,
                }}
              />
              <span style={{ minWidth: 0, whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
                {media.mediaType === 'movie' ? 'Movie' : 'TV'} · {formatReleaseYear(media.releaseYear)}
              </span>
            </div>
          </div>

          {media.genreNames && media.genreNames.length > 0 && (
            <div
              style={{
                fontSize: 11,
                color: 'var(--text-mute)',
                whiteSpace: 'nowrap',
                overflow: 'hidden',
                textOverflow: 'ellipsis',
              }}
            >
              {media.genreNames.join(', ')}
            </div>
          )}

          {reason && (
            <div
              style={{
                fontSize: 11,
                color: 'var(--text-dim)',
                lineHeight: 1.35,
                minHeight: 15,
              }}
            >
              {reason}
            </div>
          )}
        </div>
      </article>
    </Link>
  );
}
