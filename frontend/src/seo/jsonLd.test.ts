import { describe, expect, test } from 'vitest';
import type { MediaDetail, MediaReview } from '../types';
import {
  buildBreadcrumbJsonLd,
  buildMediaJsonLd,
  buildReviewedMediaJsonLd,
  buildReviewJsonLd,
  serializeJsonLd,
} from './jsonLd';

const movie: MediaDetail = {
  id: 101,
  mediaType: 'movie',
  title: 'The Quiet Hour',
  releaseYear: 2024,
  originalTitle: 'The Quiet Hour',
  overview: 'A precise mystery.',
  status: 'Released',
  genres: ['Mystery', 'Drama'],
  runtime: 102,
  seasonCount: null,
  episodeCount: null,
  networkOrStudio: 'QuackTrack Studios',
  country: 'US',
  certification: 'PG-13',
  posterPath: '/quiet.jpg',
  backdropPath: '/quiet-bg.jpg',
  rating10: 7.7,
  communityScore100: 77,
  voteCount: 400,
  communityRating10: 8.6,
  communityRatingCount: 9,
  directors: [{ id: 10, name: 'Nora Vance', profilePath: null }],
  cast: [{ id: 1, name: 'Ava Finch', character: 'Mara', profilePath: null }],
  tags: [],
  seasons: [],
};

const show: MediaDetail = {
  ...movie,
  id: 202,
  mediaType: 'tv',
  title: 'Northwind',
  releaseYear: 2025,
  seasonCount: 2,
  episodeCount: 16,
  posterPath: '/northwind.jpg',
  backdropPath: '/northwind-bg.jpg',
};

const review: MediaReview = {
  id: 'review-1',
  author: { id: 'user-1', username: 'Duck Fan', role: 'user', avatarUrl: null },
  media: { mediaType: 'movie', tmdbId: 101, title: 'The Quiet Hour', posterPath: '/quiet.jpg' },
  targetType: 'media',
  seasonNumber: null,
  episodeNumber: null,
  sentiment: 'good',
  body: 'Shared review body',
  createdAt: '2026-02-01T00:00:00Z',
  updatedAt: '2026-02-02T00:00:00Z',
  upvoteCount: 8,
  downvoteCount: 1,
  rankingScore: 0.72,
  viewerVote: null,
  ownedByViewer: false,
};

describe('JSON-LD builders', () => {
  test('maps movie detail to Movie schema with aggregate rating and cast', () => {
    const schema = buildMediaJsonLd(movie, {
      canonicalPath: '/movie/101-the-quiet-hour',
      imageUrl: 'https://image.tmdb.org/t/p/w500/quiet.jpg',
    });

    expect(schema['@type']).toBe('Movie');
    expect(schema.name).toBe('The Quiet Hour');
    expect(schema.genre).toEqual(['Mystery', 'Drama']);
    expect(schema.contentRating).toBe('PG-13');
    expect(schema.aggregateRating).toEqual({
      '@type': 'AggregateRating',
      ratingValue: 8.6,
      ratingCount: 9,
      bestRating: 10,
      worstRating: 1,
    });
    expect(schema.director).toEqual([{ '@type': 'Person', name: 'Nora Vance' }]);
    expect(schema.actor).toEqual([{ '@type': 'Person', name: 'Ava Finch' }]);
  });

  test('maps tv detail to TVSeries schema with series counts', () => {
    const schema = buildMediaJsonLd(show, {
      canonicalPath: '/tv/202-northwind',
      imageUrl: 'https://image.tmdb.org/t/p/w500/northwind.jpg',
    });

    expect(schema['@type']).toBe('TVSeries');
    expect(schema.numberOfSeasons).toBe(2);
    expect(schema.numberOfEpisodes).toBe(16);
  });

  test('maps reviews and nests them inside reviewed media schema', () => {
    const reviewSchema = buildReviewJsonLd(review);
    const mediaSchema = buildReviewedMediaJsonLd(review);

    expect(reviewSchema).toMatchObject({
      '@type': 'Review',
      reviewBody: 'Shared review body',
      author: { '@type': 'Person', name: 'Duck Fan' },
    });
    expect(mediaSchema).toMatchObject({
      '@type': 'Movie',
      name: 'The Quiet Hour',
      review: reviewSchema,
    });
  });

  test.each([
    ['main', 1, 3, 'Northwind S1 E3'],
    ['main', 2, null, 'Northwind Season 2'],
    ['specials', 0, 4, 'Northwind Episode 4'],
  ] as const)('names the %s season %s episode %s that was reviewed', (mediaVariant, seasonNumber, episodeNumber, name) => {
    const schema = buildReviewJsonLd({
      ...review,
      media: { ...review.media, mediaType: 'tv', title: 'Northwind', mediaVariant },
      targetType: episodeNumber ? 'episode' : 'season',
      seasonNumber,
      episodeNumber,
    });

    expect(schema.itemReviewed).toMatchObject({ name, partOfSeries: { '@type': 'TVSeries', name: 'Northwind' } });
    expect(schema.itemReviewed).not.toHaveProperty('url');
  });

  test('builds ordered breadcrumb list and escapes script-breaking JSON', () => {
    const breadcrumbs = buildBreadcrumbJsonLd([
      { name: 'Home', path: '/browse' },
      { name: 'Movies', path: '/browse?format=movie' },
      { name: 'Mystery', path: '/browse?genre=Mystery' },
      { name: 'The Quiet Hour', path: '/movie/101-the-quiet-hour' },
    ]);

    expect(breadcrumbs['@type']).toBe('BreadcrumbList');
    expect(breadcrumbs.itemListElement.map((item) => item.position)).toEqual([1, 2, 3, 4]);
    expect(breadcrumbs.itemListElement[3].item.name).toBe('The Quiet Hour');
    expect(serializeJsonLd({ name: '</script><script>alert(1)</script>' })).not.toContain('</script>');
  });
});
