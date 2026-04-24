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

  test('renders date-only future cards as a calendar date instead of a midnight countdown', () => {
    const now = new Date(2026, 3, 22, 19, 21, 0);

    expect(timeUntilAir('2026-04-27', now)).toBe('Apr 27');
  });

  test('uses an exact timestamp offset when TMDB provides one', () => {
    const now = new Date('2026-04-24T17:30:00Z');

    expect(timeUntilAir('2026-04-24T23:00:00+04:00', now)).toBe('1h 30m');
  });

  test('keeps exact same-day timestamps unaired until the timestamp passes', () => {
    const now = new Date('2026-04-24T17:30:00Z');

    expect(isEpisodeUnaired('2026-04-24T23:00:00+04:00', now)).toBe(true);
  });
});
