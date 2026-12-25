import type { CSSProperties } from 'react';

interface Props {
  name: string;
  hue?: number;
  size?: number;
  imageUrl?: string | null;
  eager?: boolean;
  style?: CSSProperties;
}

export function Avatar({ name, hue = 28, size = 32, imageUrl, eager = false, style }: Props) {
  const initials = (name || '??').slice(0, 2).toUpperCase();
  return (
    <div
      style={{
        width: size,
        height: size,
        borderRadius: '50%',
        background: `oklch(55% 0.08 ${hue})`,
        overflow: 'hidden',
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        fontWeight: 600,
        fontSize: size * 0.4,
        color: '#fff',
        flexShrink: 0,
        cursor: 'default',
        ...style,
      }}
    >
      {imageUrl ? (
        <img
          src={imageUrl}
          alt={name}
          width={size}
          height={size}
          loading={eager ? 'eager' : 'lazy'}
          decoding="async"
          style={{
            width: '100%',
            height: '100%',
            objectFit: 'cover',
            display: 'block',
          }}
        />
      ) : (
        initials
      )}
    </div>
  );
}
