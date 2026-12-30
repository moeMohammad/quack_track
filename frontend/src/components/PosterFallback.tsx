import type { MediaType } from '../types';
import { posterHatch } from '../utils';

/** Fills a poster box whose image could not be loaded. */
export function PosterFallback({
  title,
  label,
  mediaType,
  showTitle,
}: {
  title: string;
  label: string;
  mediaType: MediaType;
  showTitle: boolean;
}) {
  return (
    <div
      role="img"
      aria-label={label}
      style={{
        width: '100%',
        height: '100%',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        padding: showTitle ? 8 : 0,
        overflow: 'hidden',
        overflowWrap: 'anywhere',
        color: 'rgba(255,255,255,0.85)',
        fontSize: 12,
        fontWeight: 600,
        lineHeight: 1.3,
        textAlign: 'center',
        ...posterHatch(mediaType === 'movie' ? 24 : 210),
      }}
    >
      {showTitle ? title : null}
    </div>
  );
}
