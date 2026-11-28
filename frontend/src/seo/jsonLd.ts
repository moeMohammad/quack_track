import { tmdbImageUrl } from '../catalog/utils';
import { buildMediaHrefFromTmdb, buildUserHref } from '../routing/seoUrls';
import type { MediaDetail, MediaReview } from '../types';
import { DEFAULT_OG_IMAGE_PATH, DEFAULT_SEO_DESCRIPTION, absoluteSeoUrl, plainTextSummary } from './utils';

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
  review?: JsonLdObject | JsonLdObject[];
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

function reviewedItemSchemaType(review: MediaReview) {
  if (review.media.mediaType !== 'tv') {
    return 'Movie';
  }
  if (review.targetType === 'episode') {
    return 'TVEpisode';
  }
  if (review.targetType === 'season' || review.media.mediaVariant === 'specials') {
    return 'TVSeason';
  }
  return 'TVSeries';
}

export function buildReviewJsonLd(review: MediaReview): JsonLdObject {
  const itemType = reviewedItemSchemaType(review);
  const mediaUrl = absoluteSeoUrl(
    buildMediaHrefFromTmdb(
      review.media.mediaType,
      review.media.tmdbId,
      review.media.parentTitle ?? review.media.title,
      review.media.mediaVariant,
    ),
  );
  const imageUrl = tmdbImageUrl(review.media.posterPath, 'w500');

  return {
    '@context': 'https://schema.org',
    '@type': 'Review',
    url: absoluteSeoUrl(`/reviews/${review.id}`),
    author: {
      '@type': 'Person',
      name: review.author.username,
      url: absoluteSeoUrl(buildUserHref(review.author.username)),
    },
    datePublished: review.createdAt,
    dateModified: review.updatedAt,
    reviewBody: plainTextSummary(review.body, review.body),
    itemReviewed: {
      '@type': itemType,
      name: review.media.title,
      url: mediaUrl,
      ...(imageUrl ? { image: absoluteSeoUrl(imageUrl) } : {}),
    },
  };
}

export function buildReviewedMediaJsonLd(review: MediaReview, reviewSchema = buildReviewJsonLd(review)): JsonLdObject {
  const imageUrl = tmdbImageUrl(review.media.posterPath, 'w500');

  return {
    '@context': 'https://schema.org',
    '@type': reviewedItemSchemaType(review),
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

export function buildWebsiteJsonLd(): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'WebSite',
    name: 'QuackTrack',
    description: DEFAULT_SEO_DESCRIPTION,
    url: absoluteSeoUrl('/'),
  };
}

export function buildOrganizationJsonLd(): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'Organization',
    name: 'QuackTrack',
    url: absoluteSeoUrl('/'),
    logo: absoluteSeoUrl(DEFAULT_OG_IMAGE_PATH),
    sameAs: ['https://discord.gg/gtMWWYYV'],
  };
}

export function buildEpisodeJsonLd(options: {
  episodeTitle: string;
  overview?: string | null;
  seasonNumber: number;
  episodeNumber: number;
  showTitle: string;
  showPath: string;
  canonicalPath: string;
  imageUrl?: string | null;
}): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'TVEpisode',
    name: options.episodeTitle,
    description: plainTextSummary(
      options.overview,
      `Track ${options.showTitle} season ${options.seasonNumber} episode ${options.episodeNumber} on QuackTrack.`,
    ),
    episodeNumber: options.episodeNumber,
    url: absoluteSeoUrl(options.canonicalPath),
    partOfSeason: {
      '@type': 'TVSeason',
      seasonNumber: options.seasonNumber,
    },
    partOfSeries: {
      '@type': 'TVSeries',
      name: options.showTitle,
      url: absoluteSeoUrl(options.showPath),
    },
    ...(options.imageUrl ? { image: absoluteSeoUrl(options.imageUrl) } : {}),
  };
}

export function buildProfileJsonLd(options: {
  username: string;
  title: string;
  canonicalPath: string;
  profilePath: string;
  avatarUrl?: string | null;
}): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'ProfilePage',
    name: options.title,
    url: absoluteSeoUrl(options.canonicalPath),
    mainEntity: {
      '@type': 'Person',
      name: options.username,
      url: absoluteSeoUrl(options.profilePath),
      ...(options.avatarUrl ? { image: absoluteSeoUrl(options.avatarUrl) } : {}),
    },
  };
}

export function buildCollectionJsonLd(options: {
  name: string;
  description: string;
  ownerUsername: string;
  itemCount: number;
  canonicalPath: string;
  imageUrl?: string | null;
}): JsonLdObject {
  return {
    '@context': 'https://schema.org',
    '@type': 'CollectionPage',
    name: options.name,
    description: options.description,
    url: absoluteSeoUrl(options.canonicalPath),
    author: {
      '@type': 'Person',
      name: options.ownerUsername,
      url: absoluteSeoUrl(buildUserHref(options.ownerUsername)),
    },
    numberOfItems: options.itemCount,
    ...(options.imageUrl ? { image: absoluteSeoUrl(options.imageUrl) } : {}),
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
