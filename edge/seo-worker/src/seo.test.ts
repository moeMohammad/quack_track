import { describe, expect, test } from 'vitest';
import {
  buildHeadInjectionHtml,
  isKnownCrawler,
  renderSnapshotHtml,
  safeJsonLd,
  type SeoRenderPayload,
} from './seo';

const payload: SeoRenderPayload = {
  title: 'The Quiet Hour - Cast, Reviews & Watchlist | QuackTrack',
  description: 'Track The Quiet Hour on QuackTrack.',
  canonicalPath: '/movie/101-the-quiet-hour',
  robots: 'index,follow',
  imageUrl: 'https://image.tmdb.org/t/p/w500/quiet.jpg',
  structuredData: [
    {
      '@context': 'https://schema.org',
      '@type': 'Movie',
      name: 'The Quiet Hour',
    },
  ],
  snapshot: {
    kind: 'media',
    eyebrow: 'Movie',
    title: 'The Quiet Hour',
    summary: 'Track The Quiet Hour on QuackTrack.',
    imageUrl: 'https://image.tmdb.org/t/p/w500/quiet.jpg',
    imageAlt: 'The Quiet Hour Movie Poster',
    facts: ['Drama'],
    links: [{ label: 'Browse movies', href: '/browse' }],
  },
};

describe('SEO Worker helpers', () => {
  test('detects known crawlers without matching ordinary browsers', () => {
    expect(isKnownCrawler('Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)')).toBe(true);
    expect(isKnownCrawler('Twitterbot/1.0')).toBe(true);
    expect(isKnownCrawler('Mozilla/5.0 AppleWebKit/537.36 Chrome/124 Safari/537.36')).toBe(false);
  });

  test('builds canonical, robots, Open Graph, Twitter, and JSON-LD head tags', () => {
    const html = buildHeadInjectionHtml(payload, new URL('https://quacktrack.test/movie/101-the-quiet-hour'));

    expect(html).toContain('<link rel="canonical" href="https://quacktrack.test/movie/101-the-quiet-hour">');
    expect(html).toContain('<meta name="robots" content="index,follow">');
    expect(html).toContain('<meta property="og:title" content="The Quiet Hour - Cast, Reviews &amp; Watchlist | QuackTrack">');
    expect(html).toContain('<meta name="twitter:card" content="summary_large_image">');
    expect(html).toContain('<script type="application/ld+json">');
    expect(html).toContain('"@type":"Movie"');
  });

  test('escapes script-breaking JSON-LD characters', () => {
    const json = safeJsonLd({ name: '</script><script>alert(1)</script>' });

    expect(json).not.toContain('</script>');
    expect(json).toContain('\\u003c/script\\u003e');
  });

  test('renders escaped static crawler snapshot content', () => {
    const html = renderSnapshotHtml({
      ...payload.snapshot,
      title: '<script>alert(1)</script>',
      summary: 'A <strong>quiet</strong> page.',
    });

    expect(html).toContain('&lt;script&gt;alert(1)&lt;/script&gt;');
    expect(html).toContain('A &lt;strong&gt;quiet&lt;/strong&gt; page.');
    expect(html).toContain('href="/browse"');
    expect(html).toContain('alt="The Quiet Hour Movie Poster"');
  });

  test('filters unsafe protocols from crawler-facing URLs', () => {
    const head = buildHeadInjectionHtml(
      { ...payload, canonicalPath: 'javascript:alert(1)', imageUrl: 'data:text/html;base64,abc' },
      new URL('https://quacktrack.test/movie/101-the-quiet-hour'),
    );
    const snapshot = renderSnapshotHtml({
      ...payload.snapshot,
      imageUrl: 'javascript:alert(1)',
      links: [
        { label: 'Unsafe', href: 'javascript:alert(1)' },
        { label: 'Safe', href: '/browse' },
      ],
    });

    expect(head).not.toContain('javascript:');
    expect(head).not.toContain('data:text');
    expect(head).toContain('<link rel="canonical" href="https://quacktrack.test/movie/101-the-quiet-hour">');
    expect(snapshot).not.toContain('javascript:');
    expect(snapshot).toContain('<li>Unsafe</li>');
    expect(snapshot).toContain('href="/browse"');
  });
});
