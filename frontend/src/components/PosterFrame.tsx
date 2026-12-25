import type { ReactNode } from 'react';
import { tmdbImageUrl, type TmdbImageSize } from '../catalog/utils';
import type { MediaType } from '../types';
import { posterHatch } from '../utils';
import { PosterImage } from './PosterImage';

export function PosterFrame({
  path,
  size,
  title,
  mediaType,
  children,
}: {
  path: string | null | undefined;
  size: TmdbImageSize;
  title: string;
  mediaType: MediaType;
  children: ReactNode;
}) {
  return (
    <div
      style={{
        aspectRatio: '2 / 3',
        borderRadius: 6,
        overflow: 'hidden',
        position: 'relative',
        background: 'var(--bg-hover)',
        ...(tmdbImageUrl(path, size) ? {} : posterHatch(mediaType === 'movie' ? 24 : 210)),
      }}
    >
      <PosterImage path={path} size={size} title={title} mediaType={mediaType} />
      {children}
    </div>
  );
}
