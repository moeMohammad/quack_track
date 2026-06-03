import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  clearStoredWatchRegion,
  getStoredWatchRegion,
  listWatchRegionCodes,
  regionFromTimeZone,
  resolveBrowserWatchRegion,
  setStoredWatchRegion,
} from './watchRegion';

describe('watch region storage', () => {
  afterEach(() => {
    clearStoredWatchRegion();
  });

  it('persists explicit user overrides', () => {
    setStoredWatchRegion('ae');
    expect(getStoredWatchRegion()).toBe('AE');
    expect(resolveBrowserWatchRegion()).toBe('AE');
  });
});

describe('regionFromTimeZone', () => {
  it('maps Asia/Dubai to AE using packaged tz data', () => {
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
      locale: 'en-US',
      calendar: 'gregory',
      numberingSystem: 'latn',
      timeZone: 'Asia/Dubai',
    } as Intl.ResolvedDateTimeFormatOptions);

    expect(regionFromTimeZone()).toBe('AE');
  });
});

describe('resolveBrowserWatchRegion', () => {
  afterEach(() => {
    clearStoredWatchRegion();
  });

  it('uses time zone before en-US locale', () => {
    vi.stubGlobal('navigator', {
      language: 'en-US',
      languages: ['en-US', 'en'],
    });
    vi.spyOn(Intl.DateTimeFormat.prototype, 'resolvedOptions').mockReturnValue({
      locale: 'en-US',
      calendar: 'gregory',
      numberingSystem: 'latn',
      timeZone: 'Asia/Dubai',
    } as Intl.ResolvedDateTimeFormatOptions);

    expect(resolveBrowserWatchRegion()).toBe('AE');
  });
});

describe('listWatchRegionCodes', () => {
  it('includes standard ISO countries from the package', () => {
    const codes = listWatchRegionCodes();
    expect(codes.length).toBeGreaterThan(100);
    expect(codes).toContain('US');
    expect(codes).toContain('AE');
  });
});
