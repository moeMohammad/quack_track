import type { CSSProperties } from 'react';

export function posterStyle(hue: number, shade = 35): CSSProperties {
  return { background: `oklch(${shade}% 0.06 ${hue})` };
}

export function posterHatch(hue: number): CSSProperties {
  return { background: `oklch(32% 0.05 ${hue})` };
}
