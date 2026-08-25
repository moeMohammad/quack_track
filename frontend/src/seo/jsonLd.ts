import { tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb } from '../routing/seoUrls';
import type { MediaDetail, MediaReview } from '../types';
import { absoluteSeoUrl, plainTextSummary } from './utils';

export type JsonLdValue = string | number | boolean | null | JsonLdObject | JsonLdValue[];
export type JsonLdObject = {
  [key: string]: JsonLdValue | undefined;
};

export type BreadcrumbJsonLd = {
  '@context': 'https://schema.org';
  '@type': 'BreadcrumbList';
  itemListElement: Array<{
    '@type': 'ListItem';
    position: number;
    item: {
      '@id': string;
      name: string;
    };
  }>;
};

type BreadcrumbItem = {
  name: string;
  path: string;
};

type MediaJsonLdOptions = {
  canonicalPath: string;
  imageUrl?: string | null;
  review?: JsonLdObject;
};

export function buildMediaJsonLd(media: MediaDetail, options: MediaJsonLdOptions): JsonLdObject {
  if (media.mediaType === 'tv' && media.mediaVariant === 'specials') {
    const schema: JsonLdObject = {
      '@context': 'https://schema.org',
      '@type': 'TVSeason',
      name: media.title,
      seasonNumber: 0,
      numberOfEpisodes: media.episodeCount ?? media.seasons[0]?.episodeCount,
      partOfSeries: {
        '@type': 'TVSeries',
        name: media.parentTitle ?? media.title.replace(/: Specials$/, ''),
      },
      description: plainTextSummary(media.overview, `Track ${media.title} on QuackTrack.`),
      url: absoluteSeoUrl(options.canonicalPath),
    };
    if (options.imageUrl) {
      schema.image = absoluteSeoUrl(options.imageUrl);
    }
    if (options.review) {
      schema.review = options.review;
    }
    return schema;
  }

  const schema: JsonLdObject = {
    '@context': 'https://schema.org',
    '@type': media.mediaType === 'tv' ? 'TVSeries' : 'Movie',
    name: media.title,
    description: plainTextSummary(
      media.overview,
      `Track ${media.title} on QuackTrack. View cast, ratings, community reviews, and watchlist details.`,
    ),
    url: absoluteSeoUrl(options.canonicalPath),
  };

  if (media.releaseYear) {
    schema.datePublished = String(media.releaseYear);
  }
  if (options.imageUrl) {
    schema.image = absoluteSeoUrl(options.imageUrl);
  }
  if (media.genres && media.genres.length > 0) {
    schema.genre = media.genres;
  }
  if (media.certification) {
    schema.contentRating = media.certification;
  }
  if (media.runtime && media.mediaType === 'movie') {
    schema.duration = `PT${media.runtime}M`;
  }
  if (media.networkOrStudio) {
    schema.productionCompany = {
      '@type': 'Organization',
      name: media.networkOrStudio,
    };
  }
  if (media.country) {
    schema.countryOfOrigin = {
      '@type': 'Country',
      name: media.country,
    };
  }
  if (media.cast && media.cast.length > 0) {
    schema.actor = media.cast.slice(0, 12).map((member) => ({
      '@type': 'Person',
      name: member.name,
    }));
  }
  if (hasCommunityRating(media)) {
    schema.aggregateRating = {
      '@type': 'AggregateRating',
      ratingValue: media.communityRating10,
      ratingCount: media.communityRatingCount,
      bestRating: 10,
      worstRating: 1,
    };
  }
  if (media.mediaType === 'tv') {
    if (media.seasonCount) {
      schema.numberOfSeasons = media.seasonCount;
    }
    if (media.episodeCount) {
      schema.numberOfEpisodes = media.episodeCount;
    }
  }
  if (options.review) {
    schema.review = options.review;
  }

  return schema;
}

export function buildReviewJsonLd(review: MediaReview): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'Review',
    author: {
      '@type': 'Person',
      name: review.author.username,
    },
    datePublished: review.createdAt,
    dateModified: review.updatedAt,
    reviewBody: plainTextSummary(review.body, review.body),
    itemReviewed: {
      '@type': review.media.mediaType === 'tv' ? 'TVSeries' : 'Movie',
      name: review.media.title,
      url: absoluteSeoUrl(
        buildMediaHrefFromTmdb(
          review.media.mediaType,
          review.media.tmdbId,
          review.media.parentTitle ?? review.media.title,
          review.media.mediaVariant,
        ),
      ),
    },
  };
}

export function buildReviewedMediaJsonLd(review: MediaReview, reviewSchema = buildReviewJsonLd(review)): JsonLdObject {
  const imageUrl = tmdbImageUrl(review.media.posterPath, 'w500');

  return {
    '@context': 'https://schema.org',
    '@type': review.media.mediaType === 'tv' ? 'TVSeries' : 'Movie',
    name: review.media.title,
    url: absoluteSeoUrl(
      buildMediaHrefFromTmdb(
        review.media.mediaType,
        review.media.tmdbId,
        review.media.parentTitle ?? review.media.title,
        review.media.mediaVariant,
      ),
    ),
    ...(imageUrl ? { image: absoluteSeoUrl(imageUrl) } : {}),
    review: reviewSchema,
  };
}

export function buildBreadcrumbJsonLd(items: BreadcrumbItem[]): BreadcrumbJsonLd {
  return {
    '@context': 'https://schema.org',
    '@type': 'BreadcrumbList',
    itemListElement: items.map((item, index) => ({
      '@type': 'ListItem',
      position: index + 1,
      item: {
        '@id': absoluteSeoUrl(item.path),
        name: item.name,
      },
    })),
  };
}

export function serializeJsonLd(value: JsonLdObject | BreadcrumbJsonLd) {
  return JSON.stringify(value)
    .replace(/</g, '\\u003c')
    .replace(/>/g, '\\u003e')
    .replace(/&/g, '\\u0026')
    .replace(/\u2028/g, '\\u2028')
    .replace(/\u2029/g, '\\u2029');
}

function hasCommunityRating(media: MediaDetail) {
  return (
    typeof media.communityRating10 === 'number' &&
    typeof media.communityRatingCount === 'number' &&
    media.communityRatingCount > 0
  );
}
