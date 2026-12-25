import type { CSSProperties } from 'react';

export const inputStyle: CSSProperties = {
  padding: '10px 12px',
  background: 'var(--bg-card)',
  border: '1px solid var(--border)',
  borderRadius: 8,
  color: 'var(--text)',
  fontSize: 14,
  fontFamily: 'inherit',
  outline: 'none',
};

export const errorStyle: CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, var(--accent) 12%, transparent)',
  border: '1px solid color-mix(in oklab, var(--accent) 40%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};

export const successStyle: CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, var(--accent) 10%, transparent)',
  border: '1px solid color-mix(in oklab, var(--accent) 35%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};
