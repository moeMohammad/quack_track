import { readFileSync } from 'node:fs';
import { render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { HelmetProvider } from 'react-helmet-async';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { CollectionPage } from '../collections/CollectionPage';
import { BrowsePage } from '../pages/BrowsePage';
import { LoginPage } from '../pages/LoginPage';
import { MediaPage } from '../pages/MediaPage';
import { NotFoundPage } from '../pages/NotFoundPage';
import { PersonPage } from '../pages/PersonPage';
import { ProfilePage } from '../pages/ProfilePage';
import { ReviewPage } from '../pages/ReviewPage';

const fetchMock = vi.fn<typeof fetch>();
const HOMEPAGE_TITLE = 'QuackTrack | Track Movies, TV Shows & Discover What to Watch';
const HOMEPAGE_DESCRIPTION =
  'Track movies and TV shows on QuackTrack, discover what to watch next, follow community reviews, and keep your watchlist in one place.';

describe('route metadata', () => {
  afterEach(() => {
    fetchMock.mockReset();
    vi.unstubAllGlobals();
  });

  test('static app shell includes crawlable homepage metadata before JavaScript runs', () => {
    const html = readFileSync('index.html', 'utf8');

    expect(html).toContain(`<title>${HOMEPAGE_TITLE}</title>`);
    expect(html).toContain(`<meta name="description" content="${HOMEPAGE_DESCRIPTION}" />`);
  });

  test('browse page at the root sets homepage title and social metadata', async () => {
    mockApi();
    renderAt('/', <Route path="/" element={<BrowsePage />} />);

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    expect(screen.getByRole('main')).toHaveAttribute('aria-busy', 'false');
    expect(document.title).toBe(HOMEPAGE_TITLE);
    expect(meta('description')).toBe(HOMEPAGE_DESCRIPTION);
    expect(meta('robots')).toBe('index,follow');
    expect(property('og:title')).toBe(HOMEPAGE_TITLE);
    expect(property('og:image')).toMatch(/\/assets\/og-default\.png$/);
    expect(property('og:image:width')).toBe('1200');
    expect(meta('twitter:card')).toBe('summary_large_image');
    const schemas = jsonLdScripts();
    expect(schemas.some((schema) => schema['@type'] === 'WebSite')).toBe(true);
    expect(schemas.some((schema) => schema['@type'] === 'Organization')).toBe(true);
  });

  test('browse page at /browse has its own title so it does not duplicate the homepage', async () => {
    mockApi();
    renderAt('/browse', <Route path="/browse" element={<BrowsePage />} />);

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    expect(document.title).toBe('Browse Movies & TV Shows | QuackTrack');
    expect(meta('description')).not.toBe(HOMEPAGE_DESCRIPTION);
    expect(property('og:title')).toBe('Browse Movies & TV Shows | QuackTrack');
  });

  test('catalog fallback states are excluded from Google snippets', async () => {
    mockApiWithCatalogFailures();
    renderAt('/browse', <Route path="/browse" element={<BrowsePage />} />);

    const states = await screen.findAllByText('Live catalog results are temporarily unavailable.');

    expect(states.length).toBeGreaterThan(0);
    for (const state of states) {
      expect(state.closest('[data-nosnippet]')).not.toBeNull();
    }
  });

  test('media detail page sets title, description, image, and twitter metadata', async () => {
    mockApi();
    renderAt('/movie/101-the-quiet-hour', <Route path="/movie/:mediaSlug" element={<MediaPage mediaTypeOverride="movie" />} />);

    expect(await screen.findByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
    expect(document.title).toBe('The Quiet Hour (2024) - Cast, Reviews & Watchlist | QuackTrack');
    expect(meta('description')).toBe('A precise mystery.');
    expect(meta('robots')).toBe('noindex,follow');
    expect(property('og:image')).toBe('https://image.tmdb.org/t/p/w500/quiet.jpg');
    expect(meta('twitter:image')).toBe('https://image.tmdb.org/t/p/w500/quiet.jpg');
    const schemas = jsonLdScripts();
    expect(schemas.some((schema) => schema['@type'] === 'Movie' && schema.aggregateRating?.ratingValue === 8.6)).toBe(true);
    expect(schemas.some((schema) => schema['@type'] === 'BreadcrumbList')).toBe(true);
  });

  test('profile page sets profile title and avatar image metadata', async () => {
    mockApi();
    renderAt('/user/Duck%20Fan', <Route path="/user/:username" element={<ProfilePage onNav={() => {}} username="Duck Fan" />} />);

    expect(await screen.findByRole('heading', { name: 'Duck Fan' })).toBeInTheDocument();
    expect(document.title).toBe("Duck Fan's Movie & TV Profile | QuackTrack");
    expect(property('og:image')).toBe('https://cdn.quacktrack.test/duck.webp');
  });

  test('thin profile page sets noindex robots metadata', async () => {
    mockApi();
    renderAt('/user/Thin%20Fan', <Route path="/user/:username" element={<ProfilePage onNav={() => {}} username="Thin Fan" />} />);

    expect(await screen.findByRole('heading', { name: 'Thin Fan' })).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,follow');
  });

  test('review tab pagination beyond page five sets noindex robots metadata', async () => {
    mockApi();
    renderAt(
      '/user/Duck%20Fan/reviews?page=6',
      <Route path="/user/:username/:tab" element={<ProfilePage onNav={() => {}} username="Duck Fan" tab="reviews" />} />,
    );

    expect(await screen.findByRole('heading', { name: 'Duck Fan' })).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,follow');
    expect(canonical()).toMatch(/\/user\/Duck%20Fan\/reviews$/);
  });

  test('restricted collection page sets noindex robots metadata', async () => {
    mockApi();
    renderAt(
      '/user/Duck%20Fan/collection/private-list',
      <Route path="/user/:username/collection/:collectionSlug" element={<CollectionPage />} />,
    );

    expect(await screen.findByRole('heading', { name: 'Private List' })).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,follow');
  });

  test('review page sets review title and media image metadata', async () => {
    mockApi();
    renderAt('/reviews/review-1', <Route path="/reviews/:reviewId" element={<ReviewPage />} />);

    expect(await screen.findByText('Shared review body')).toBeInTheDocument();
    expect(screen.getByRole('heading', { level: 1, name: "Duck Fan's Review of The Quiet Hour" })).toBeInTheDocument();
    expect(document.title).toBe("Duck Fan's Review of The Quiet Hour | QuackTrack");
    expect(meta('description')).toBe('Shared review body');
    expect(meta('robots')).toBe('noindex,follow');
    expect(property('og:image')).toBe('https://image.tmdb.org/t/p/w500/quiet.jpg');
    const schemas = jsonLdScripts();
    expect(schemas.some((schema) => schema['@type'] === 'Movie' && schema.review?.['@type'] === 'Review')).toBe(true);
  });

  test('person page emits noindex,follow robots metadata', async () => {
    mockApi();
    renderAt('/people/501-donald-duck', <Route path="/people/:personId" element={<PersonPage />} />);
    expect(await screen.findByRole('heading', { name: 'Donald Duck' })).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,follow');
  });

  test('login page emits noindex,nofollow robots metadata', async () => {
    mockApi();
    renderAt('/login', <Route path="/login" element={<LoginPage />} />);
    expect(await screen.findByRole('heading', { name: 'Welcome back' })).toBeInTheDocument();
    expect(document.title).toBe('Log In | QuackTrack');
    expect(meta('robots')).toBe('noindex,nofollow');
  });

  test('restricted review page sets noindex robots metadata', async () => {
    mockApi();
    renderAt('/reviews/private-review', <Route path="/reviews/:reviewId" element={<ReviewPage />} />);

    expect(await screen.findByText('Private review body')).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,follow');
  });

  test('not found page sets noindex and noarchive robots metadata', async () => {
    renderAt('/invalid-route', <Route path="/invalid-route" element={<NotFoundPage />} />);

    expect(await screen.findByRole('heading', { name: 'Page Not Found' })).toBeInTheDocument();
    expect(document.title).toBe('Page Not Found | QuackTrack');
    expect(meta('robots')).toBe('noindex,noarchive');
  });

  test('media page error state sets noindex and noarchive robots metadata', async () => {
    mockApiWithCatalogFailures();
    renderAt('/movie/999999-missing', <Route path="/movie/:mediaSlug" element={<MediaPage mediaTypeOverride="movie" />} />);

    expect(await screen.findByText("We couldn't load that title.")).toBeInTheDocument();
    expect(meta('robots')).toBe('noindex,noarchive');
  });
});

function renderAt(route: string, childRoute: React.ReactElement) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <HelmetProvider>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>{childRoute}</Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </HelmetProvider>,
  );
}

function meta(name: string) {
  return document.head.querySelector(`meta[name="${name}"]`)?.getAttribute('content') ?? null;
}

function property(name: string) {
  return document.head.querySelector(`meta[property="${name}"]`)?.getAttribute('content') ?? null;
}

function canonical() {
  return document.head.querySelector('link[rel="canonical"]')?.getAttribute('href') ?? null;
}

function jsonLdScripts() {
  return Array.from(document.head.querySelectorAll('script[type="application/ld+json"]')).map((script) =>
    JSON.parse(script.textContent || '{}'),
  );
}

function mockApi() {
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), 'http://localhost:3000');
    if (url.pathname === '/api/recommendations/browse') {
      return json({ recommendedForYou: [], peopleYouFollowWatched: [] });
    }
    if (url.pathname === '/api/media/trending' || url.pathname === '/api/media/discover') {
      return json({
        content: [
          {
            id: 101,
            mediaType: 'movie',
            title: 'The Quiet Hour',
            releaseYear: 2024,
            posterPath: '/quiet.jpg',
            backdropPath: '/quiet-bg.jpg',
            genreNames: ['Mystery'],
          },
        ],
        page: 1,
        size: 20,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }
    if (url.pathname === '/api/media/movie/101') {
      return json({
        id: 101,
        mediaType: 'movie',
        title: 'The Quiet Hour',
        releaseYear: 2024,
        originalTitle: 'The Quiet Hour',
        overview: 'A precise mystery.',
        status: 'Released',
        genres: ['Mystery'],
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
        cast: [],
        tags: [],
        seasons: [],
      });
    }
    if (url.pathname === '/api/library/movie/101') {
      return new Response('', { status: 404 });
    }
    if (url.pathname === '/api/media/movie/101/reviews') {
      return json({ content: [], page: 0, size: 20, totalElements: 0, totalPages: 0, last: true });
    }
    if (url.pathname === '/api/users/Duck%20Fan' || url.pathname === '/api/users/Duck Fan') {
      return json({
        id: 'user-1',
        username: 'Duck Fan',
        role: 'user',
        bio: 'Keeps a careful watchlist.',
        avatarUrl: 'https://cdn.quacktrack.test/duck.webp',
        bannerUrl: null,
        verified: true,
        joinedAt: '2026-01-01T00:00:00Z',
        followersCount: 12,
        followingCount: 5,
        followedByViewer: false,
        isSelf: false,
        stats: {
          totalMovies: 2,
          totalShows: 4,
          episodesWatched: 31,
          averageRating: 8.2,
          hoursWatched: 2.5,
          rewatches: 1,
          favoriteCount: 5,
          reviewsWritten: 2,
          followers: 12,
          following: 5,
        },
        visibility: 'public',
      });
    }
    if (url.pathname === '/api/users/Thin%20Fan' || url.pathname === '/api/users/Thin Fan') {
      return json({
        id: 'user-2',
        username: 'Thin Fan',
        role: 'user',
        bio: null,
        avatarUrl: null,
        bannerUrl: null,
        verified: false,
        joinedAt: '2026-01-01T00:00:00Z',
        createdAt: '2026-01-01T00:00:00Z',
        followersCount: 0,
        followingCount: 0,
        followedByViewer: false,
        isSelf: false,
        stats: {
          totalMovies: 2,
          totalShows: 2,
          episodesWatched: 0,
          meanScore: null,
          daysWatched: 0,
          watchingCount: 0,
          completedCount: 0,
          planningCount: 4,
          pausedCount: 0,
          droppedCount: 0,
          reviewsWritten: 1,
        },
        visibility: 'public',
      });
    }
    if (url.pathname === '/api/users/Duck%20Fan/reviews' || url.pathname === '/api/users/Duck Fan/reviews') {
      return json({ content: [], page: 0, size: 20, totalElements: 0, totalPages: 0, last: true });
    }
    if (
      url.pathname === '/api/users/Duck%20Fan/collections/private-list' ||
      url.pathname === '/api/users/Duck Fan/collections/private-list'
    ) {
      return json({
        id: 'collection-1',
        owner: { id: 'user-1', username: 'Duck Fan', avatarUrl: 'https://cdn.quacktrack.test/duck.webp', role: 'user' },
        name: 'Private List',
        slug: 'private-list',
        description: 'Friends only picks.',
        itemCount: 1,
        items: [
          {
            id: 'collection-item-1',
            mediaType: 'movie',
            tmdbId: 101,
            title: 'The Quiet Hour',
            releaseYear: 2024,
            posterPath: '/quiet.jpg',
            backdropPath: null,
            position: 0,
            addedAt: '2026-02-01T00:00:00Z',
          },
        ],
        createdAt: '2026-02-01T00:00:00Z',
        updatedAt: '2026-02-02T00:00:00Z',
        ownedByViewer: false,
        visibility: 'friends_only',
      });
    }
    if (url.pathname === '/api/reviews/review-1') {
      return json({
        id: 'review-1',
        author: { id: 'user-1', username: 'Duck Fan', avatarUrl: null, role: 'user' },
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
        visibility: 'public',
      });
    }
    if (url.pathname === '/api/reviews/private-review') {
      return json({
        id: 'private-review',
        author: { id: 'user-1', username: 'Duck Fan', avatarUrl: null, role: 'user' },
        media: { mediaType: 'movie', tmdbId: 101, title: 'The Quiet Hour', posterPath: '/quiet.jpg' },
        targetType: 'media',
        seasonNumber: null,
        episodeNumber: null,
        sentiment: 'good',
        body: 'Private review body',
        createdAt: '2026-02-01T00:00:00Z',
        updatedAt: '2026-02-02T00:00:00Z',
        upvoteCount: 0,
        downvoteCount: 0,
        rankingScore: 0,
        viewerVote: null,
        ownedByViewer: false,
        visibility: 'private',
      });
    }
    if (url.pathname === '/api/people/501') {
      return json({
        id: 501,
        name: 'Donald Duck',
        biography: 'An actor bio.',
        knownForDepartment: 'Acting',
        profilePath: null,
        combinedCredits: [],
      });
    }
    if (url.pathname === '/api/auth/me') {
      return new Response('', { status: 401 });
    }
    return new Response('Not found', { status: 404 });
  });
}

function mockApiWithCatalogFailures() {
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), 'http://localhost:3000');
    if (url.pathname === '/api/recommendations/browse') {
      return json({ recommendedForYou: [], peopleYouFollowWatched: [] });
    }
    if (url.pathname === '/api/media/trending' || url.pathname === '/api/media/discover') {
      return new Response('', { status: 503 });
    }
    return new Response('Not found', { status: 404 });
  });
}

function json(body: unknown) {
  return Response.json(body);
}
