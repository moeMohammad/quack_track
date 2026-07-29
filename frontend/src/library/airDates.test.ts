import { describe, expect, test } from 'vitest';
import { isCatalogDateReleased, isEpisodeUnaired, isTvEndedStatus, timeUntilAir } from './airDates';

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

  test('treats a release date matching the UTC day as released, matching the backend', () => {
    const now = new Date('2026-07-24T00:30:00Z');

    expect(isCatalogDateReleased('2026-07-24', now)).toBe(true);
    expect(isCatalogDateReleased('2026-07-25', now)).toBe(false);
  });

  test('rejects missing or malformed release dates', () => {
    expect(isCatalogDateReleased(null)).toBe(false);
    expect(isCatalogDateReleased('2026-02-30')).toBe(false);
    expect(isCatalogDateReleased('soon')).toBe(false);
  });

  test('matches TV ended status case-insensitively like the backend', () => {
    expect(isTvEndedStatus('Ended')).toBe(true);
    expect(isTvEndedStatus(' canceled ')).toBe(true);
    expect(isTvEndedStatus('Returning Series')).toBe(false);
    expect(isTvEndedStatus(null)).toBe(false);
  });
});
