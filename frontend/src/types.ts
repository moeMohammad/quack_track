import type { UserRole } from './users/roles';
import type { ContentVisibility } from './seo/robots';

export type MediaType = 'movie' | 'tv';
export type MediaVariant = 'main' | 'specials';

export interface ActivityItem {
  id: number;
  user: string;
  avatar: string;
  avatarHue: number;
  action: string;
  target: string;
  showId: number;
  time: string;
  likes: number;
  replies: number;
  detail?: string;
  review?: string;
}

export interface PagedResponse<T> {
  content: T[];
  page: number;
  size: number;
  totalElements: number;
  totalPages: number;
  last: boolean;
}

export interface MediaSummary {
  id: number;
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
  title: string;
  releaseDate?: string | null;
  releaseYear?: number | null;
  posterPath?: string | null;
  backdropPath?: string | null;
  genreNames?: string[];
  rating10?: number | null;
  communityScore100?: number | null;
  voteCount?: number | null;
  communityRating10?: number | null;
  communityRatingCount?: number | null;
}

export interface MediaCast {
  id: number;
  name: string;
  character?: string | null;
  profilePath?: string | null;
}

export interface MediaSeason {
  seasonNumber: number;
  name: string;
  episodeCount: number;
  posterPath?: string | null;
  rating10?: number | null;
  communityRating10?: number | null;
  communityRatingCount?: number | null;
  airDate?: string | null;
}

export interface MediaSpecialsSummary {
  seasonNumber: 0;
  name: string;
  episodeCount: number;
  posterPath?: string | null;
  rating10?: number | null;
  airDate?: string | null;
}

export interface WatchProvider {
  providerId: number;
  name: string;
  logoPath?: string | null;
}

export interface WatchProviders {
  region: string;
  link?: string | null;
  flatrate: WatchProvider[];
}

export interface MediaDetail extends MediaSummary {
  originalTitle?: string | null;
  overview?: string | null;
  status?: string | null;
  genres: string[];
  runtime?: number | null;
  seasonCount?: number | null;
  episodeCount?: number | null;
  networkOrStudio?: string | null;
  country?: string | null;
  certification?: string | null;
  cast: MediaCast[];
  tags: string[];
  seasons: MediaSeason[];
  specials?: MediaSpecialsSummary | null;
  nextMovie?: MediaSummary | null;
}

export interface SeasonEpisode {
  id: number;
  episodeNumber: number;
  title: string;
  airDate?: string | null;
  runtime?: number | null;
  rating10?: number | null;
  stillPath?: string | null;
  episodeType?: string | null;
}

export interface EpisodeDetail extends SeasonEpisode {
  seasonNumber: number;
  overview?: string | null;
}

export type ReviewTargetType = 'media' | 'season' | 'episode';
export type ReviewSentiment = 'bad' | 'meh' | 'good';
export type ReviewVote = 'upvote' | 'downvote';

export interface ReviewAuthor {
  id: string;
  username: string;
  role?: UserRole;
  avatarUrl?: string | null;
}

export interface ReviewMedia {
  mediaType: MediaType;
  mediaVariant?: MediaVariant;
  parentTitle?: string | null;
  tmdbId: number;
  title: string;
  posterPath?: string | null;
}

export interface MediaReview {
  id: string;
  author: ReviewAuthor;
  media: ReviewMedia;
  targetType: ReviewTargetType;
  seasonNumber?: number | null;
  episodeNumber?: number | null;
  sentiment?: ReviewSentiment | null;
  body: string;
  createdAt: string;
  updatedAt: string;
  upvoteCount: number;
  downvoteCount: number;
  rankingScore: number;
  viewerVote?: ReviewVote | null;
  ownedByViewer: boolean;
  visibility?: ContentVisibility;
}

export type PersonCredit = MediaSummary;

export interface PersonDetail {
  id: number;
  name: string;
  profilePath?: string | null;
  knownForDepartment?: string | null;
  biography?: string | null;
  combinedCredits: PersonCredit[];
}

export interface MediaSearchResult extends MediaSummary {
  resultType: 'media';
}

export interface PersonSearchResult {
  resultType: 'person';
  id: number;
  title: string;
  profilePath?: string | null;
  knownForDepartment?: string | null;
}

export type SearchResult = MediaSearchResult | PersonSearchResult;

export type PageId =
  | 'home'
  | 'profile'
  | 'browse'
  | 'shows'
  | 'movies'
  | 'social'
  | 'contact'
  | 'admin'
  | 'notifications'
  | 'login'
  | 'signup'
  | 'legal'
  | 'settings';
export type Theme = 'dark' | 'light';

export type NavFn = (p: PageId) => void;
