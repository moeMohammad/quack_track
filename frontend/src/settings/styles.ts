import type { CSSProperties } from 'react';

export const sectionStyle: CSSProperties = {
  display: 'grid',
  gap: 14,
  padding: 22,
  marginBottom: 16,
};

export const headingStyle: CSSProperties = {
  margin: 0,
  fontSize: 18,
};

export const textStyle: CSSProperties = {
  margin: '8px 0 0',
  color: 'var(--text-dim)',
  fontSize: 13,
  lineHeight: 1.6,
};

export const noteStyle: CSSProperties = {
  ...textStyle,
  margin: 0,
  fontSize: 12,
  color: 'var(--text-mute)',
};

export const errorStyle: CSSProperties = {
  padding: '10px 12px',
  background: 'color-mix(in oklab, #d44848 12%, transparent)',
  border: '1px solid color-mix(in oklab, #d44848 48%, transparent)',
  borderRadius: 8,
  fontSize: 12,
  color: 'var(--text)',
};

export const rowStyle: CSSProperties = {
  display: 'flex',
  flexWrap: 'wrap',
  gap: 8,
  alignItems: 'center',
};
