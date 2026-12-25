const ICON_PATHS = {
  check: 'm5 12 5 5L20 7',
  plus: 'M12 5v14M5 12h14',
  close: 'M18 6 6 18M6 6l12 12',
};

const OVERLAY = {
  background: 'rgba(0,0,0,0.55)',
  color: '#fff',
  border: 'rgba(255,255,255,0.35)',
  disabledOpacity: 0.5,
};

const THEMES = {
  poster: { ...OVERLAY, borderRadius: 6, padding: undefined },
  card: { ...OVERLAY, borderRadius: 5, padding: 0 },
  list: {
    background: 'transparent',
    color: 'var(--text-dim)',
    border: 'var(--border)',
    disabledOpacity: 0.45,
    borderRadius: 5,
    padding: undefined,
  },
};

export function OverlayIconButton({
  icon,
  theme,
  size,
  iconSize,
  title,
  label,
  disabled,
  disabledCursor = 'wait',
  accentHover = true,
  onClick,
}: {
  icon: keyof typeof ICON_PATHS;
  theme: keyof typeof THEMES;
  size: number;
  iconSize: number;
  title: string;
  label: string;
  disabled: boolean;
  disabledCursor?: 'wait' | 'not-allowed';
  accentHover?: boolean;
  onClick: (e: React.MouseEvent) => void;
}) {
  const { background, color, border, disabledOpacity, borderRadius, padding } = THEMES[theme];
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      title={title}
      aria-label={label}
      style={{
        width: size,
        height: size,
        borderRadius,
        border: `1px solid ${border}`,
        background,
        color,
        display: 'inline-flex',
        alignItems: 'center',
        justifyContent: 'center',
        cursor: disabled ? disabledCursor : 'pointer',
        opacity: disabled ? disabledOpacity : 1,
        padding,
      }}
      onMouseEnter={(e) => {
        if (disabled) return;
        if (!accentHover) {
          e.currentTarget.style.background = 'rgba(255,255,255,0.18)';
          return;
        }
        e.currentTarget.style.background = 'var(--accent)';
        e.currentTarget.style.color = '#1a1409';
        e.currentTarget.style.borderColor = 'var(--accent)';
      }}
      onMouseLeave={(e) => {
        e.currentTarget.style.background = background;
        e.currentTarget.style.color = color;
        e.currentTarget.style.borderColor = border;
      }}
    >
      <svg width={iconSize} height={iconSize} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="3">
        <path d={ICON_PATHS[icon]} />
      </svg>
    </button>
  );
}
