import { describe, expect, test } from 'vitest';
import { canAddToHomeScreenFromSafari, isIosHomeScreenApp } from './platform';

const IPHONE_SAFARI =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';
const IPAD_SAFARI =
  'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15';
const IPHONE_CHROME =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/130.0.6723.90 Mobile/15E148 Safari/604.1';
const IPHONE_EDGE =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 EdgiOS/130.0.2849.80 Mobile/15E148 Safari/604.1';
const IPHONE_IN_APP_BROWSER =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148 Instagram 350.0.0';
const ANDROID_CHROME =
  'Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36';

function device(userAgent: string, standalone?: boolean, maxTouchPoints = 5) {
  return { userAgent, standalone, maxTouchPoints };
}

describe('canAddToHomeScreenFromSafari', () => {
  test('accepts Safari tabs on iPhone and iPad', () => {
    expect(canAddToHomeScreenFromSafari(device(IPHONE_SAFARI, false))).toBe(true);
    expect(canAddToHomeScreenFromSafari(device(IPAD_SAFARI, false))).toBe(true);
  });

  test('rejects the already installed app', () => {
    expect(canAddToHomeScreenFromSafari(device(IPHONE_SAFARI, true))).toBe(false);
  });

  test('rejects Safari on a Mac', () => {
    expect(canAddToHomeScreenFromSafari(device(IPAD_SAFARI, false, 0))).toBe(false);
  });

  test('rejects other iOS browsers and in-app browsers', () => {
    expect(canAddToHomeScreenFromSafari(device(IPHONE_CHROME, false))).toBe(false);
    expect(canAddToHomeScreenFromSafari(device(IPHONE_EDGE, false))).toBe(false);
    expect(canAddToHomeScreenFromSafari(device(IPHONE_IN_APP_BROWSER, false))).toBe(false);
  });

  test('rejects non-Apple devices', () => {
    expect(canAddToHomeScreenFromSafari(device(ANDROID_CHROME))).toBe(false);
  });
});

describe('isIosHomeScreenApp', () => {
  test('is true only when launched from the Home Screen', () => {
    expect(isIosHomeScreenApp(device(IPHONE_SAFARI, true))).toBe(true);
    expect(isIosHomeScreenApp(device(IPHONE_SAFARI, false))).toBe(false);
    expect(isIosHomeScreenApp(device(ANDROID_CHROME))).toBe(false);
  });
});
