import { mediaImageAlt, tmdbImageDimensions, tmdbImageUrl, type TmdbImageSize } from '../catalog/utils';
import type { MediaType } from '../types';

interface Props {
  path: string | null | undefined;
  size: TmdbImageSize;
  title: string;
  mediaType: MediaType;
}

export function PosterImage({ path, size, title, mediaType }: Props) {
  const url = tmdbImageUrl(path, size);
  if (!url) {
    return null;
  }
  const { width, height } = tmdbImageDimensions(size);
  return (
    <img
      src={url}
      alt={mediaImageAlt(title, mediaType)}
      width={width}
      height={height}
      loading="lazy"
      decoding="async"
      style={{ width: '100%', height: '100%', objectFit: 'cover', display: 'block' }}
    />
  );
}
