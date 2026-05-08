export const INDEX_ROBOTS = 'index,follow';
export const NOINDEX_ROBOTS = 'noindex,follow';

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

function isPublicVisibility(visibility: ContentVisibility | null | undefined) {
  return !visibility || visibility.toLowerCase() === 'public';
}
