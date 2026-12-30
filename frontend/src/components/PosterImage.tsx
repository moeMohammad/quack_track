import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl, type TmdbImageSize } from '../catalog/utils';
import type { MediaType } from '../types';
import { PosterFallback } from './PosterFallback';
import { RetryImage } from './RetryImage';

interface Props {
  path: string | null | undefined;
  size: TmdbImageSize;
  title: string;
  mediaType: MediaType;
  /** Turn off for thumbnails too small to fit the title if the image fails. */
  showTitle?: boolean;
  loading?: 'eager' | 'lazy';
  fetchPriority?: 'high';
}

export function PosterImage({
  path,
  size,
  title,
  mediaType,
  showTitle = true,
  loading = 'lazy',
  fetchPriority,
}: Props) {
  const url = tmdbImageUrl(path, size);
  if (!url) {
    return null;
  }
  const { width, height } = tmdbImageDimensions(size);
  const alt = mediaImageAlt(title, mediaType);
  return (
    <RetryImage
      src={url}
      alt={alt}
      width={width}
      height={height}
      loading={loading}
      fetchPriority={fetchPriority}
      decoding="async"
      style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
      fallback={<PosterFallback title={title} label={alt} mediaType={mediaType} showTitle={showTitle} />}
    />
  );
}
