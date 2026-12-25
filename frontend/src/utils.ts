import type { CSSProperties } from 'react';

const SHORT_DATE_FORMAT = new Intl.DateTimeFormat(undefined, {
  year: 'numeric',
  month: 'short',
  day: 'numeric',
});

export function formatShortDate(value: string | null | undefined, fallback = ''): string {
  if (!value) return fallback;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? fallback : SHORT_DATE_FORMAT.format(date);
}

export function posterHatch(hue: number): CSSProperties {
  return { background: `oklch(32% 0.05 ${hue})` };
}

export function alertError(fallback: string) {
  return (err: unknown) => window.alert(err instanceof Error ? err.message : fallback);
}
