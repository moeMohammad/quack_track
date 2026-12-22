import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import { readFileSync } from 'node:fs';
import { HelmetProvider } from 'react-helmet-async';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { MediaPage } from './MediaPage';

const fetchMock = vi.fn<typeof fetch>();
const indexCss = readFileSync('src/index.css', 'utf8');

describe('MediaPage library status release gates', () => {
  afterEach(() => {
    fetchMock.mockReset();
    vi.unstubAllGlobals();
  });

  test('shows watch availability country and streaming providers', async () => {
    mockWatchProvidersMovieApi();

    renderAt('/movie/101-quiet-hour');

    expect(await screen.findByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
    expect(screen.getByText('Your country')).toBeInTheDocument();
    const countrySelect = screen.getByRole('combobox', { name: 'Your country for streaming availability' });
    expect(countrySelect).toBeInTheDocument();
    expect(countrySelect).toHaveValue('US');
    expect(screen.getByText('Where to watch')).toBeInTheDocument();
    expect(screen.getByText('Netflix')).toBeInTheDocument();
    const watchCard = screen.getByText('Where to watch').closest('.media-watch-card');
    expect(watchCard).toBeInTheDocument();
    expect(watchCard).toHaveStyle({ gridColumn: '1 / -1' });
    expect(screen.queryByText('Following')).not.toBeInTheDocument();
  });

  test('shows followed users and their watch status below the watch availability card', async () => {
    mockWatchProvidersMovieApi([
      {
        userId: 'friend-1',
        username: 'gadwall',
        avatarUrl: 'https://cdn.example.com/gadwall.webp',
        status: 'watching',
      },
      {
        userId: 'friend-2',
        username: 'duckpal',
        avatarUrl: null,
        status: 'completed',
      },
    ]);

    renderAt('/movie/101-quiet-hour');

    expect(await screen.findByText('Following')).toBeInTheDocument();
    const watchCard = screen.getByText('Where to watch').closest('.media-watch-card');
    const followingCard = screen.getByText('Following').closest('.media-following-card');
    expect(watchCard).toBeInTheDocument();
    expect(followingCard).toBeInTheDocument();
    expect(followingCard).toHaveStyle({ gridColumn: '1 / -1' });
    expect(Boolean(watchCard!.compareDocumentPosition(followingCard!) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);

    const friendLink = screen.getByRole('link', { name: /gadwall/i });
    expect(friendLink).toHaveAttribute('href', '/user/gadwall');
    expect(friendLink).toHaveTextContent('Watching');

    const secondLink = screen.getByRole('link', { name: /duckpal/i });
    expect(secondLink).toHaveAttribute('href', '/user/duckpal');
    expect(secondLink).toHaveTextContent('Completed');
  });

  test('lets the watch availability and following cards span the responsive sidebar grid', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 1024px\)[\s\S]*\.media-watch-card,\s*\.media-following-card\s*\{[\s\S]*grid-column:\s*1 \/ -1;/,
    );
  });

  test('does not offer completed for a future movie even when TMDB status is released', async () => {
    mockFutureReleasedMovieApi();

    renderAt('/movie/101-future-film');

    expect(await screen.findByRole('heading', { name: 'Future Film' })).toBeInTheDocument();
    expect(await screen.findByRole('combobox', { name: 'Library status' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'Completed' })).not.toBeInTheDocument();
    expect(screen.getAllByText('This movie has not been released yet.').length).toBeGreaterThan(0);
  });
});

function renderAt(route: string) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <HelmetProvider>
      <QueryClientProvider client={queryClient}>
        <MemoryRouter initialEntries={[route]}>
          <Routes>
            <Route path="/movie/:mediaSlug" element={<MediaPage mediaTypeOverride="movie" />} />
          </Routes>
        </MemoryRouter>
      </QueryClientProvider>
    </HelmetProvider>,
  );
}

function mockWatchProvidersMovieApi(
  followingStatuses: Array<{
    userId: string;
    username: string;
    avatarUrl: string | null;
    status: string;
  }> = [],
) {
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), 'http://localhost:3000');
    if (url.pathname === '/api/auth/me') {
      return json({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        role: 'user',
        bio: null,
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: true,
      });
    }
    if (url.pathname === '/api/media/movie/101') {
      return json({
        id: 101,
        mediaType: 'movie',
        title: 'The Quiet Hour',
        releaseDate: '2020-01-10',
        releaseYear: 2020,
        originalTitle: 'The Quiet Hour',
        overview: 'A quiet thriller.',
        status: 'Released',
        genres: ['Thriller'],
        runtime: 105,
        seasonCount: null,
        episodeCount: null,
        networkOrStudio: 'Quiet Studio',
        country: 'US',
        certification: 'PG-13',
        posterPath: null,
        backdropPath: null,
        rating10: 7.4,
        communityScore100: null,
        voteCount: null,
        communityRating10: null,
        communityRatingCount: 0,
        cast: [],
        tags: [],
        seasons: [],
      });
    }
    if (url.pathname === '/api/media/movie/101/watch-providers') {
      return json({
        region: 'US',
        flatrate: [{ providerId: 8, name: 'Netflix', logoPath: '/netflix.png' }],
      });
    }
    if (url.pathname === '/api/library/movie/101') {
      return new Response('', { status: 404 });
    }
    if (url.pathname === '/api/library/movie/101/following') {
      return json(followingStatuses);
    }
    if (url.pathname === '/api/media/movie/101/reviews') {
      return json({ content: [], page: 0, size: 20, totalElements: 0, totalPages: 0, last: true });
    }
    return new Response('Not found', { status: 404 });
  });
}

function mockFutureReleasedMovieApi() {
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), 'http://localhost:3000');
    if (url.pathname === '/api/auth/me') {
      return json({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        role: 'user',
        bio: null,
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: true,
      });
    }
    if (url.pathname === '/api/media/movie/101') {
      return json({
        id: 101,
        mediaType: 'movie',
        title: 'Future Film',
        releaseDate: '2099-01-10',
        releaseYear: 2099,
        originalTitle: 'Future Film',
        overview: 'A future release.',
        status: 'Released',
        genres: ['Mystery'],
        runtime: 105,
        seasonCount: null,
        episodeCount: null,
        networkOrStudio: 'Future Studio',
        country: 'US',
        certification: null,
        posterPath: null,
        backdropPath: null,
        rating10: null,
        communityScore100: null,
        voteCount: null,
        communityRating10: null,
        communityRatingCount: 0,
        cast: [],
        tags: [],
        seasons: [],
      });
    }
    if (url.pathname === '/api/library/movie/101') {
      return new Response('', { status: 404 });
    }
    if (url.pathname === '/api/library/movie/101/following') {
      return json([]);
    }
    if (url.pathname === '/api/media/movie/101/reviews') {
      return json({ content: [], page: 0, size: 20, totalElements: 0, totalPages: 0, last: true });
    }
    if (url.pathname === '/api/media/movie/101/watch-providers') {
      return json({ region: 'US', flatrate: [] });
    }
    return new Response('Not found', { status: 404 });
  });
}

function json(body: unknown) {
  return Response.json(body);
}
