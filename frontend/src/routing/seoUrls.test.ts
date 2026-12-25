import { describe, expect, test } from 'vitest';
import {
  buildCollectionHref,
  buildMediaHref,
  buildTvEpisodeHref,
  buildUserHref,
  parseIdSlug,
  slugify,
} from './seoUrls';

describe('SEO URL helpers', () => {
  test('slugifies titles into stable URL-safe segments', () => {
    expect(slugify('Spider-Man: Across the Spider-Verse')).toBe('spider-man-across-the-spider-verse');
    expect(slugify('Amelie & Friends')).toBe('amelie-and-friends');
    expect(slugify('   !!!   ')).toBe('untitled');
  });

  test('builds canonical media and episode URLs with id-prefixed slugs', () => {
    expect(buildMediaHref({ mediaType: 'movie', id: 157336, title: 'Interstellar' })).toBe(
      '/movie/157336-interstellar',
    );
    expect(buildMediaHref({ mediaType: 'tv', id: 1399, title: 'Game of Thrones' })).toBe(
      '/tv/1399-game-of-thrones',
    );
    expect(buildMediaHref({ mediaType: 'tv', mediaVariant: 'specials', id: 1399, title: 'Game of Thrones: Specials' })).toBe(
      '/tv/1399-game-of-thrones/specials',
    );
    expect(buildTvEpisodeHref(1399, 'Game of Thrones', 1, 9, 'Baelor')).toBe(
      '/tv/1399-game-of-thrones/season/1/episode/9-baelor',
    );
  });

  test('builds user and collection URLs without the legacy /u prefix', () => {
    expect(buildUserHref('John Doe')).toBe('/user/John%20Doe');
    expect(buildCollectionHref('johndoe', 'sci-fi-masterpieces')).toBe(
      '/user/johndoe/collection/sci-fi-masterpieces',
    );
  });

  test('parses ids from canonical and legacy route segments', () => {
    expect(parseIdSlug('157336-interstellar')).toEqual({ id: 157336, slug: 'interstellar' });
    expect(parseIdSlug('157336')).toEqual({ id: 157336, slug: '' });
    expect(parseIdSlug('interstellar')).toBeNull();
  });
});
