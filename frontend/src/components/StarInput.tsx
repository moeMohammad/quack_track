import { useState } from 'react';

interface StarInputProps {
  value: number;
  onChange: (n: number) => void;
  disabled?: boolean;
  title?: string;
}

export function StarInput({ value, onChange, disabled = false, title }: StarInputProps) {
  const [hover, setHover] = useState(0);
  return (
    <div style={{ display: 'flex', gap: 2, opacity: disabled ? 0.55 : 1 }} title={title}>
      {[1, 2, 3, 4, 5, 6, 7, 8, 9, 10].map((n) => (
        <button
          key={n}
          type="button"
          disabled={disabled}
          onMouseEnter={() => {
            if (!disabled) setHover(n);
          }}
          onMouseLeave={() => setHover(0)}
          onClick={() => {
            if (!disabled) onChange(n);
          }}
          aria-label={`Rate ${n} out of 10`}
          style={{
            width: 18,
            height: 22,
            color: n <= (hover || value) ? 'var(--accent)' : 'var(--border)',
            padding: 0,
            cursor: disabled ? 'not-allowed' : 'pointer',
          }}
        >
          <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor">
            <path d="M12 17.3l-6.2 3.7 1.7-7-5.5-4.8 7.2-.6L12 2l2.8 6.6 7.2.6-5.5 4.8 1.7 7z" />
          </svg>
        </button>
      ))}
      <span
        style={{
          marginLeft: 8,
          fontSize: 14,
          fontFamily: 'var(--font-mono)',
          color: 'var(--accent)',
          fontWeight: 600,
        }}
      >
        {(hover || value).toFixed(0)}
      </span>
    </div>
  );
}
