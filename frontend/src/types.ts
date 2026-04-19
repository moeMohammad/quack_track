export type ShowStatus = 'watching' | 'completed' | 'planning' | 'paused' | 'dropped';
export type ShowType = 'TV' | 'Movie';
export type MediaType = 'movie' | 'tv';

export interface Show {
  id: number;
  title: string;
  year: number;
  type: ShowType;
  seasons: number;
  episodes: number;
  progress: number;
  total: number;
  score: number;
  status: ShowStatus;
  genres: string[];
  hue: number;
  label: string;
}

export interface UserStats {
  watching: number;
  completed: number;
  planning: number;
  episodes: number;
  daysWatched: number;
  meanScore: number;
}

export interface User {
  name: string;
  handle: string;
  avatar: string;
  banner: string;
  bio: string;
  joined: string;
  stats: UserStats;
}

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

export interface AiringItem {
  id: number;
  title: string;
  ep: number;
  time: string;
  hue: number;
}

export interface TrendingItem {
  id: number;
  title: string;
  members: string;
  score: number;
  hue: number;
}

export interface CastMember {
  name: string;
  role: string;
  hue: number;
}

export interface Episode {
  n: number;
  title: string;
  date: string;
  runtime: number;
  rating: number;
  watched: boolean;
}

export interface SeasonData {
  n: number;
  episodes: Episode[];
}

export interface Review {
  user: string;
  avatar: string;
  hue: number;
  score: number;
  time: string;
  likes: number;
  text: string;
}

export interface ShowDetail {
  id: number;
  title: string;
  originalTitle: string;
  year: number;
  type: string;
  status: string;
  format: string;
  source: string;
  episodes: number;
  seasons: number;
  duration: string;
  studio: string;
  network: string;
  country: string;
  rated: string;
  score: number;
  users: number;
  popularity: number;
  favorites: number;
  ranked: number;
  hue: number;
  synopsis: string;
  genres: string[];
  tags: string[];
  cast: CastMember[];
  seasonsData: SeasonData[];
  reviews: Review[];
}

export interface AppData {
  user: User;
  shows: Show[];
  activity: ActivityItem[];
  airing: AiringItem[];
  trending: TrendingItem[];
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
  title: string;
  releaseYear?: number | null;
  posterPath?: string | null;
  backdropPath?: string | null;
  genreNames?: string[];
  rating10?: number | null;
  communityScore100?: number | null;
  voteCount?: number | null;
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
}

export interface SeasonEpisode {
  id: number;
  episodeNumber: number;
  title: string;
  airDate?: string | null;
  runtime?: number | null;
  rating10?: number | null;
  stillPath?: string | null;
}

export interface PersonCredit extends MediaSummary {}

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

export type PageId = 'home' | 'profile' | 'show' | 'browse' | 'shows' | 'movies' | 'login' | 'signup';
export type Theme = 'dark' | 'light';

export type NavFn = (p: PageId) => void;
