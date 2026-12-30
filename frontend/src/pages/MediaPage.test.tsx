import { QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { MediaPage } from './MediaPage';
import { createTestQueryClient, jsonResponse, requestUrl } from '../testUtils';

const fetchMock = vi.fn<typeof fetch>();

describe('MediaPage library status release gates', () => {
  afterEach(() => {
    fetchMock.mockReset();
    vi.unstubAllGlobals();
    localStorage.clear();
  });

  test('shows watch availability country and streaming providers', async () => {
    localStorage.setItem('qt_watch_region', 'US');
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
        score: 8,
      },
      {
        userId: 'friend-2',
        username: 'duckpal',
        avatarUrl: null,
        status: 'completed',
        score: null,
      },
      {
        userId: 'friend-3',
        username: 'criticduck',
        avatarUrl: null,
        status: 'completed',
        score: 9,
      },
      {
        userId: 'friend-4',
        username: 'decimalfan',
        avatarUrl: null,
        status: 'completed',
        score: 8.5,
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
    expect(friendLink.querySelector('.media-following-rating')).toBeNull();

    const secondLink = screen.getByRole('link', { name: /duckpal/i });
    expect(secondLink).toHaveAttribute('href', '/user/duckpal');
    expect(secondLink).toHaveTextContent('Completed');
    expect(secondLink.querySelector('.media-following-rating')).toBeNull();

    const ratedLink = screen.getByRole('link', { name: /criticduck/i });
    expect(ratedLink).toHaveAttribute('href', '/user/criticduck');
    expect(ratedLink).toHaveTextContent('Completed');
    const ratingBadge = ratedLink.querySelector('.media-following-rating');
    expect(ratingBadge).toBeInTheDocument();
    expect(ratingBadge).toHaveTextContent('9');
    expect(ratingBadge).toHaveAttribute('aria-label', 'Rated 9 out of 10');
    expect(ratingBadge?.querySelector('svg')).toBeInTheDocument();

    const decimalRatedLink = screen.getByRole('link', { name: /decimalfan/i });
    expect(decimalRatedLink.querySelector('.media-following-rating')).toHaveTextContent('8.5');
  });

  test('does not offer completed for a future movie even when TMDB status is released', async () => {
    mockWatchProvidersMovieApi([], {
      title: 'Future Film',
      releaseDate: '2099-01-10',
      releaseYear: 2099,
    });

    renderAt('/movie/101-future-film');

    expect(await screen.findByRole('heading', { name: 'Future Film' })).toBeInTheDocument();
    expect(await screen.findByRole('combobox', { name: 'Library status' })).toBeInTheDocument();
    expect(screen.queryByRole('option', { name: 'Completed' })).not.toBeInTheDocument();
    expect(screen.getAllByText('This movie has not been released yet.').length).toBeGreaterThan(0);
  });

  test('keeps showing completed when it is no longer offered', async () => {
    mockWatchProvidersMovieApi([], { title: 'Future Film', releaseDate: '2099-01-10' });
    overrideResponse('/api/library/movie/101', () => jsonResponse(completedItem));

    renderAt('/movie/101-future-film');

    await waitFor(() => expect(screen.getByRole('combobox', { name: 'Library status' })).toHaveValue('completed'));
  });

  test('keeps the page when a background refresh fails', async () => {
    mockWatchProvidersMovieApi();
    const queryClient = renderAt('/movie/101-quiet-hour');
    expect(await screen.findByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
    overrideResponse('/api/media/movie/101', () => jsonResponse({ message: 'Nope' }, 500));

    await queryClient.invalidateQueries({ queryKey: ['catalog', 'detail'] });

    await waitFor(() =>
      expect(queryClient.getQueryState(['catalog', 'detail', 'movie', 101])?.status).toBe('error'),
    );
    expect(screen.getByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
  });

  test('reports a failed watched date change', async () => {
    const alert = vi.fn();
    vi.stubGlobal('alert', alert);
    mockWatchProvidersMovieApi();
    overrideResponse('/api/library/movie/101', (init) =>
      init?.method === 'PUT' ? jsonResponse({ message: 'Slow down.' }, 429) : jsonResponse(completedItem),
    );
    renderAt('/movie/101-quiet-hour');

    const input = await screen.findByLabelText('Movie watched date');
    fireEvent.change(input, { target: { value: '2026-02-03' } });
    fireEvent.blur(input);

    await waitFor(() => expect(alert).toHaveBeenCalledWith('Slow down.'));
  });

  test('switches the watch country at once and requests it one time', async () => {
    const user = userEvent.setup();
    localStorage.setItem('qt_watch_region', 'US');
    mockWatchProvidersMovieApi();
    renderAt('/movie/101-quiet-hour');
    const select = await screen.findByRole('combobox', { name: 'Your country for streaming availability' });
    expect(await screen.findByText('Netflix')).toBeInTheDocument();
    const requestedRegions = () =>
      fetchMock.mock.calls
        .map(([input]) => requestUrl(input))
        .filter((url) => url.pathname.endsWith('/watch-providers'))
        .map((url) => url.searchParams.get('region'));

    await user.selectOptions(select, 'DE');
    expect(select).toHaveValue('DE');
    expect(await screen.findByText('Netflix')).toBeInTheDocument();

    await user.selectOptions(select, 'US');
    expect(screen.getByText('Netflix')).toBeInTheDocument();
    expect(requestedRegions()).toEqual(['US', 'DE']);
  });

  test('renders the director section before cast using the same card layout', async () => {
    mockWatchProvidersMovieApi([], {
      directors: [
        { id: 501, name: 'Christopher Nolan', profilePath: '/nolan.jpg' },
      ],
      cast: [
        { id: 1, name: 'Robert Downey Jr.', character: 'Victor von Doom', profilePath: '/rdj.jpg' },
      ],
    });

    renderAt('/movie/101-quiet-hour');

    const directorHeading = await screen.findByRole('heading', { name: 'Director' });
    const castHeading = screen.getByRole('heading', { name: 'Cast' });
    expect(Boolean(directorHeading.compareDocumentPosition(castHeading) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);

    const directorLink = screen.getByRole('link', { name: /Christopher Nolan/i });
    expect(directorLink).toHaveAttribute('href', '/people/501-christopher-nolan');
    expect(directorLink).toHaveClass('card');
    expect(directorLink.parentElement).toHaveClass('media-cast-grid');
    expect(directorLink).toHaveTextContent('Christopher Nolan');
    expect(directorLink).toHaveTextContent('Director');
    expect(directorLink.querySelector('img')).toHaveAttribute('src', 'https://image.tmdb.org/t/p/w92/nolan.jpg');
  });

  test('renders multiple directors with plural heading before cast', async () => {
    mockWatchProvidersMovieApi([], {
      directors: [
        { id: 501, name: 'Anthony Russo', profilePath: '/anthony.jpg' },
        { id: 502, name: 'Joe Russo', profilePath: '/joe.jpg' },
      ],
      cast: [
        { id: 1, name: 'Robert Downey Jr.', character: 'Victor von Doom', profilePath: '/rdj.jpg' },
      ],
    });

    renderAt('/movie/101-quiet-hour');

    const directorsHeading = await screen.findByRole('heading', { name: 'Directors' });
    const castHeading = screen.getByRole('heading', { name: 'Cast' });
    expect(Boolean(directorsHeading.compareDocumentPosition(castHeading) & Node.DOCUMENT_POSITION_FOLLOWING)).toBe(true);
    expect(screen.getByRole('link', { name: /Anthony Russo/i })).toHaveAttribute('href', '/people/501-anthony-russo');
    expect(screen.getByRole('link', { name: /Joe Russo/i })).toHaveAttribute('href', '/people/502-joe-russo');
  });

  test('hides the director section when no directors are returned', async () => {
    mockWatchProvidersMovieApi([], {
      directors: [],
      cast: [
        { id: 1, name: 'Robert Downey Jr.', character: 'Victor von Doom', profilePath: '/rdj.jpg' },
      ],
    });

    renderAt('/movie/101-quiet-hour');

    expect(await screen.findByRole('heading', { name: 'Cast' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: /^Directors?$/i })).not.toBeInTheDocument();
  });
});

const completedItem = {
  mediaType: 'movie',
  tmdbId: 101,
  status: 'completed',
  favorite: false,
  score: null,
  startedAt: null,
  completedAt: '2026-01-18T12:00:00Z',
  rewatches: 0,
};

function overrideResponse(pathname: string, respond: (init?: RequestInit) => Response) {
  const base = fetchMock.getMockImplementation()!;
  fetchMock.mockImplementation(async (input, init) =>
    requestUrl(input).pathname === pathname ? respond(init) : base(input, init),
  );
}

function renderAt(route: string) {
  const queryClient = createTestQueryClient();

  render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <Routes>
          <Route path="/movie/:mediaSlug" element={<MediaPage mediaTypeOverride="movie" />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
  return queryClient;
}

function mockWatchProvidersMovieApi(
  followingStatuses: Array<{
    userId: string;
    username: string;
    avatarUrl: string | null;
    status: string;
    score?: number | null;
  }> = [],
  movie: Record<string, unknown> = {},
) {
  vi.stubGlobal('fetch', fetchMock);
  fetchMock.mockImplementation(async (input) => {
    const url = new URL(String(input), 'http://localhost:3000');
    if (url.pathname === '/api/auth/me') {
      return Response.json({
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
      return Response.json({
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
        ...movie,
      });
    }
    if (url.pathname === '/api/media/movie/101/watch-providers') {
      return Response.json({
        region: 'US',
        flatrate: [{ providerId: 8, name: 'Netflix', logoPath: '/netflix.png' }],
      });
    }
    if (url.pathname === '/api/library/movie/101') {
      return new Response('', { status: 404 });
    }
    if (url.pathname === '/api/library/movie/101/following') {
      return Response.json(followingStatuses);
    }
    if (url.pathname === '/api/media/movie/101/reviews') {
      return Response.json({ content: [], page: 0, size: 20, totalElements: 0, totalPages: 0, last: true });
    }
    return new Response('Not found', { status: 404 });
  });
}
