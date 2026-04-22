import { describe, expect, test } from 'vitest';
import { isEpisodeUnaired, timeUntilAir } from './airDates';

describe('airDates', () => {
  test('treats episodes airing today as already aired for local calendar-day gating', () => {
    const now = new Date(2026, 3, 22, 23, 0, 0);

    expect(isEpisodeUnaired('2026-04-22', now)).toBe(false);
  });

  test('renders same-day upcoming cards as Today', () => {
    const now = new Date(2026, 3, 22, 8, 30, 0);

    expect(timeUntilAir('2026-04-22', now)).toBe('Today');
  });
});
