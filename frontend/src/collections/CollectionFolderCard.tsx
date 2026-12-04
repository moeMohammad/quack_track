import { Link } from 'react-router-dom';
import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl } from '../catalog/utils';
import { buildCollectionHref } from '../routing/seoUrls';
import { posterHatch } from '../utils';
import type { CollectionMedia, CollectionSummary } from './api';

interface Props {
  collection: CollectionSummary;
  username: string;
}

export function CollectionFolderCard({ collection, username }: Props) {
  const href = buildCollectionHref(username, collection.slug);
  const preview = collection.previewItems.slice(0, 3);

  return (
    <Link
      to={href}
      aria-label={`${collection.name} collection`}
      style={{ textDecoration: 'none', color: 'inherit', display: 'block', minWidth: 0 }}
    >
      <article
        className="card"
        style={{
          padding: 18,
          minHeight: 224,
          display: 'flex',
          flexDirection: 'column',
          justifyContent: 'space-between',
          gap: 18,
          background: 'linear-gradient(180deg, var(--bg-elev) 0%, var(--bg-card) 100%)',
        }}
      >
        <ThumbnailPreview items={preview} />
        <div style={{ minWidth: 0 }}>
          <div
            style={{
              fontSize: 16,
              fontWeight: 700,
              marginBottom: 6,
              overflow: 'hidden',
              textOverflow: 'ellipsis',
              whiteSpace: 'nowrap',
            }}
          >
            {collection.name}
          </div>
          {collection.description && (
            <div
              style={{
                color: 'var(--text-dim)',
                fontSize: 13,
                lineHeight: 1.45,
                display: '-webkit-box',
                WebkitLineClamp: 2,
                WebkitBoxOrient: 'vertical',
                overflow: 'hidden',
                minHeight: 38,
              }}
            >
              {collection.description}
            </div>
          )}
          <div style={{ color: 'var(--text-mute)', fontSize: 12, marginTop: 10 }}>
            {collection.itemCount.toLocaleString()} {collection.itemCount === 1 ? 'title' : 'titles'}
          </div>
        </div>
      </article>
    </Link>
  );
}

function ThumbnailPreview({ items }: { items: CollectionMedia[] }) {
  return (
    <div
      aria-label="Collection preview thumbnails"
      style={{
        height: 132,
        display: 'grid',
        gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
        gap: 8,
        alignItems: 'center',
      }}
    >
      {items.map((item, index) => (
        <PreviewPoster key={`${item.mediaType}-${item.tmdbId}`} item={item} index={index} />
      ))}
    </div>
  );
}

function PreviewPoster({ item, index }: { item: CollectionMedia; index: number }) {
  const imageUrl = tmdbImageUrl(item.posterPath, 'w185');
  const imageDimensions = tmdbImageDimensions('w185', 'poster');
  const raise = index === 1 ? -8 : 8;

  return (
    <div
      style={{
        alignSelf: index === 1 ? 'start' : 'end',
        aspectRatio: '2 / 3',
        width: '100%',
        maxWidth: 72,
        justifySelf: 'center',
        borderRadius: 6,
        overflow: 'hidden',
        border: '1px solid var(--border-soft)',
        background: 'var(--bg-hover)',
        boxShadow: '0 14px 26px rgba(0,0,0,0.28)',
        transform: `translateY(${raise}px)`,
        ...(imageUrl ? {} : posterHatch(item.mediaType === 'movie' ? 24 : 210)),
      }}
    >
      {imageUrl && (
        <img
          src={imageUrl}
          alt={mediaImageAlt(item.title, item.mediaType)}
          width={imageDimensions.width}
          height={imageDimensions.height}
          loading="lazy"
          decoding="async"
          style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
        />
      )}
    </div>
  );
}
