export const INDEX_ROBOTS = 'index,follow';
export const NOINDEX_ROBOTS = 'noindex,follow';
export const NOINDEX_NOFOLLOW_ROBOTS = 'noindex,nofollow';
export const MIN_INDEXABLE_REVIEW_CHARS = 100;
export const MIN_INDEXABLE_COLLECTION_ITEMS = 3;

export type ContentVisibility = 'public' | 'friends_only' | 'private' | string;

interface ProfileRobotsInput {
  visibility?: ContentVisibility | null;
  stats: {
    totalMovies: number;
    totalShows: number;
    reviewsWritten?: number | null;
  };
}

export function visibilityRobots(visibility: ContentVisibility | null | undefined) {
  return isPublicVisibility(visibility) ? INDEX_ROBOTS : NOINDEX_ROBOTS;
}

export function isIndexableReviewBody(body: string | null | undefined) {
  return Array.from((body ?? '').trim()).length >= MIN_INDEXABLE_REVIEW_CHARS;
}

export function reviewRobots(visibility: ContentVisibility | null | undefined, body: string | null | undefined) {
  if (!isPublicVisibility(visibility) || !isIndexableReviewBody(body)) {
    return NOINDEX_ROBOTS;
  }
  return INDEX_ROBOTS;
}

export function collectionRobots(visibility: ContentVisibility | null | undefined, itemCount: number) {
  if (!isPublicVisibility(visibility) || itemCount < MIN_INDEXABLE_COLLECTION_ITEMS) {
    return NOINDEX_ROBOTS;
  }
  return INDEX_ROBOTS;
}

export function reviewedMediaRobots(publicReviewCount: number) {
  return publicReviewCount > 0 ? INDEX_ROBOTS : NOINDEX_ROBOTS;
}

export function profileRobots(profile: ProfileRobotsInput) {
  const loggedTitles = profile.stats.totalMovies + profile.stats.totalShows;
  if (!isPublicVisibility(profile.visibility) || loggedTitles < 5 || (profile.stats.reviewsWritten ?? 0) <= 0) {
    return NOINDEX_ROBOTS;
  }
  return INDEX_ROBOTS;
}

export function reviewPageRobots(pageNumber: number, baseRobots = INDEX_ROBOTS) {
  return pageNumber > 5 ? NOINDEX_ROBOTS : baseRobots;
}

export function isPublicVisibility(visibility: ContentVisibility | null | undefined) {
  return !visibility || visibility.toLowerCase() === 'public';
}
