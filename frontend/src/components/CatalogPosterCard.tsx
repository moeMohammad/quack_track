import { Link } from 'react-router-dom';
import type { MediaSummary } from '../types';
import { formatCommunityScore, formatRating10, formatReleaseYear, getMediaHref, tmdbImageUrl } from '../catalog/utils';
import { posterHatch } from '../utils';

interface Props {
  media: MediaSummary;
  rank?: number;
}

export function CatalogPosterCard({ media, rank }: Props) {
  const posterUrl = tmdbImageUrl(media.posterPath, 'w342');

  return (
    <Link
      to={getMediaHref(media)}
      style={{
        color: 'inherit',
        textDecoration: 'none',
        display: 'block',
      }}
    >
      <article
        className="card"
        style={{
          overflow: 'hidden',
          height: '100%',
          position: 'relative',
        }}
      >
        <div
          style={{
            aspectRatio: '2 / 3',
            background: 'var(--bg-card)',
            position: 'relative',
            overflow: 'hidden',
            ...(!posterUrl ? posterHatch(media.mediaType === 'movie' ? 24 : 210) : {}),
          }}
        >
          {posterUrl ? (
            <img
              src={posterUrl}
              alt={media.title}
              style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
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
              }}
            >
              Poster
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

        <div style={{ padding: 12, display: 'flex', flexDirection: 'column', gap: 8 }}>
          <div>
            <div style={{ fontSize: 14, fontWeight: 600, lineHeight: 1.3 }}>{media.title}</div>
            <div style={{ fontSize: 11, color: 'var(--text-dim)', marginTop: 4 }}>
              {media.mediaType.toUpperCase()} · {formatReleaseYear(media.releaseYear)}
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

          <div style={{ display: 'flex', gap: 8, flexWrap: 'wrap', fontSize: 11 }}>
            <span className="pill">{formatRating10(media.rating10)} / 10</span>
            <span className="pill pill-accent">{formatCommunityScore(media.communityScore100)}</span>
          </div>
        </div>
      </article>
    </Link>
  );
}
