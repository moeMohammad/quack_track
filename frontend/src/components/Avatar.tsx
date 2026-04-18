interface Props {
  name: string;
  hue?: number;
  size?: number;
  onClick?: () => void;
}

export function Avatar({ name, hue = 28, size = 32, onClick }: Props) {
  const initials = (name || '??').slice(0, 2).toUpperCase();
  return (
    <div
      onClick={onClick}
      style={{
        width: size,
        height: size,
        borderRadius: '50%',
        background: `oklch(55% 0.08 ${hue})`,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        fontWeight: 600,
        fontSize: size * 0.4,
        color: '#fff',
        flexShrink: 0,
        cursor: onClick ? 'pointer' : 'default',
      }}
    >
      {initials}
    </div>
  );
}
