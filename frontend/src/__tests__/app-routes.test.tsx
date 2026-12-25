import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import App from '../App';

const fetchMock = vi.fn<typeof fetch>();
const completedFixtureAt = '2026-01-18T22:05:00Z';
const indexCss = readFileSync('src/index.css', 'utf8');

describe('catalog routes', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
    delete (navigator as unknown as Record<string, unknown>).share;
  });

  test('browse route renders live catalog sections', async () => {
    mockApi();

    renderAt('/browse');

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    expect(await screen.findByText('Lantern Road')).toBeInTheDocument();

    const trendingHeading = screen.getByRole('heading', { name: 'Trending now' });
    const trendingSection = trendingHeading.closest('section');
    const trendingGrid = Array.from(trendingSection?.children ?? []).find((child) => child !== trendingHeading.parentElement);

    expect(trendingGrid).toHaveClass('catalog-grid');
  });

  test('authenticated browse route renders personalized recommendation sections with reasons', async () => {
    mockApi({ authenticated: true, recommendations: true });

    renderAt('/browse');

    expect(await screen.findByRole('heading', { name: 'Recommended for you' })).toBeInTheDocument();
    expect(await screen.findByText('New Drama')).toBeInTheDocument();
    expect(screen.getByText('Because you like Drama')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'People you follow watched' })).toBeInTheDocument();
    expect(screen.getByText('Friend Mystery')).toBeInTheDocument();
    expect(screen.getByText('Watched by Goose Fan')).toBeInTheDocument();
  });

  test('authenticated browse route logs recommendation impressions and opens', async () => {
    mockApi({ authenticated: true, recommendations: true });
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('New Drama')).toBeInTheDocument();
    await waitFor(() => {
      expect(hasRecommendationEvent('impression', 301)).toBe(true);
    });

    await user.click(screen.getByRole('link', { name: /New Drama/i }));

    await waitFor(() => {
      expect(hasRecommendationEvent('open', 301)).toBe(true);
    });
  });

  test('not for me asks before hiding a recommendation and records feedback', async () => {
    mockApi({ authenticated: true, recommendations: true });
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('New Drama')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Not interested New Drama' })).not.toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Not for me? New Drama' }));

    expect(screen.queryByText('New Drama')).not.toBeInTheDocument();
    await waitFor(() => {
      expect(hasRecommendationEvent('not_interested', 301)).toBe(true);
    });
  });

  test('email verification success route shows status and refreshes auth user', async () => {
    mockApi({ authenticated: true });

    renderAt('/browse?emailVerification=success');

    expect(await screen.findByRole('status')).toHaveTextContent('Email verified');
    await waitFor(() => {
      expect(fetchMock.mock.calls.filter(([input]) => requestPath(input) === '/api/auth/me')).toHaveLength(2);
    });
  });

  test('email verification failure route shows an alert without blocking the app', async () => {
    mockApi();

    renderAt('/browse?emailVerification=failed');

    expect(await screen.findByRole('alert')).toHaveTextContent('Verification link is invalid or expired');
    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
  });

  test('email verification server error asks the user to retry instead of blaming the link', async () => {
    mockApi();

    renderAt('/browse?emailVerification=error');

    const alert = await screen.findByRole('alert');
    expect(alert).toHaveTextContent("We couldn't verify your email");
    expect(alert).not.toHaveTextContent('invalid or expired');
    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
  });

  test('authenticated browse route shows personalized loading state while recommendations load', async () => {
    mockApi({ authenticated: true, pendingRecommendations: true });

    renderAt('/browse');

    expect(await screen.findByRole('heading', { name: 'Recommended for you' })).toBeInTheDocument();
    expect(screen.getByText('Loading personalized recommendations...')).toBeInTheDocument();
  });

  test('anonymous browse route does not fetch personalized recommendations', async () => {
    mockApi();

    renderAt('/browse');

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input]) => requestPath(input) === '/api/recommendations/browse')).toBe(false);
  });

  test('root route does not refetch in a loop when the API is unreachable', async () => {
    fetchMock.mockImplementation(async () => new Response('origin unreachable', { status: 522 }));

    renderAt('/');

    await new Promise((resolve) => setTimeout(resolve, 500));

    const callsTo = (path: string) => fetchMock.mock.calls.filter(([input]) => requestPath(input) === path).length;
    expect(callsTo('/api/auth/me')).toBeLessThanOrEqual(2);
    expect(callsTo('/api/media/trending')).toBeLessThanOrEqual(2);
    expect(callsTo('/api/media/discover')).toBeLessThanOrEqual(6);
  });

  test('browse filters apply to personalized recommendation sections', async () => {
    mockApi({ authenticated: true, recommendations: true });
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('New Drama')).toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText('Genres'), 'Mystery');

    expect(screen.queryByText('New Drama')).not.toBeInTheDocument();
    expect(screen.getByText('No recommended titles match the current filters.')).toBeInTheDocument();
    expect(screen.getByText('Friend Mystery')).toBeInTheDocument();
  });

  test('browse search uses live title results instead of preloaded sections', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    await user.type(screen.getByPlaceholderText('Search titles'), 'north');

    expect(await screen.findByRole('heading', { name: 'Search results' })).toBeInTheDocument();
    expect(await screen.findByText('Northwind')).toBeInTheDocument();
    expect(screen.queryByText('The Quiet Hour')).not.toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return (
            url.pathname === '/api/search/multi' &&
            url.searchParams.get('q') === 'north' &&
            url.searchParams.get('page') === '1'
          );
        }),
      ).toBe(true);
    });
  });

  test('browse live search applies format and year filters without genre', async () => {
    mockApi({ authenticated: true, recommendations: true });
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('New Drama')).toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText('Genres'), 'Drama');
    await user.selectOptions(screen.getByLabelText('Year'), '2025');
    await user.type(screen.getByPlaceholderText('Search titles'), 'north');

    expect(await screen.findByRole('heading', { name: 'Search results' })).toBeInTheDocument();
    expect(await screen.findByText('Northwind')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Format'), 'movie');
    expect(await screen.findByText('No titles found for this search.')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Format'), 'tv');
    expect(await screen.findByText('Northwind')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Year'), '2024');
    expect(await screen.findByText('No titles found for this search.')).toBeInTheDocument();
  });

  test('browse live search excludes people results', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    await user.type(screen.getByPlaceholderText('Search titles'), 'elaine');

    expect(await screen.findByRole('heading', { name: 'Search results' })).toBeInTheDocument();
    expect(screen.queryByText('Elaine Vosse')).not.toBeInTheDocument();
    expect(await screen.findByText('No titles found for this search.')).toBeInTheDocument();
  });

  test('browse live search shows loading and failed states', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/browse');

    expect(await screen.findByText('The Quiet Hour')).toBeInTheDocument();
    await user.type(screen.getByPlaceholderText('Search titles'), 'slow');

    expect(await screen.findByText('Searching live titles...')).toBeInTheDocument();

    await user.clear(screen.getByPlaceholderText('Search titles'));
    await user.type(screen.getByPlaceholderText('Search titles'), 'broken');

    expect(await screen.findByText('Live search failed.')).toBeInTheDocument();
  });

  test('navbar search caps the dropdown and links to the full results page', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/browse');

    await user.type(screen.getByPlaceholderText('Search shows and movies…'), 'galaxy');

    expect(await screen.findByText('Galaxy 1')).toBeInTheDocument();
    expect(screen.getByText('Galaxy 6')).toBeInTheDocument();
    expect(screen.queryByText('Galaxy 7')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Show all results' }));

    expect(await screen.findByRole('heading', { name: /Results for/ })).toBeInTheDocument();
    expect(await screen.findByText('Galaxy 7')).toBeInTheDocument();
  });

  test('search results page paginates through results', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/search?q=galaxy');

    expect(await screen.findByRole('heading', { name: /Results for/ })).toBeInTheDocument();
    expect(await screen.findByText('Galaxy 1')).toBeInTheDocument();
    expect(screen.getByText('Galaxy 8')).toBeInTheDocument();
    expect(screen.getByText('Page 1 of 3')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Previous' })).toBeDisabled();

    await user.click(screen.getByRole('button', { name: 'Next' }));

    expect(await screen.findByText('Page 2 of 3')).toBeInTheDocument();
    expect(await screen.findByText('Galaxy 9')).toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return (
            url.pathname === '/api/search/multi' &&
            url.searchParams.get('q') === 'galaxy' &&
            url.searchParams.get('page') === '2'
          );
        }),
      ).toBe(true);
    });
  });

  test('media route renders detail and episodes from the backend', async () => {
    mockApi();

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    expect(await screen.findByText('Pilot')).toBeInTheDocument();
    expect(await screen.findByText('End of season')).toBeInTheDocument();
  });

  test('tv media route defaults to season one when specials are present', async () => {
    mockApi({ includeSpecials: true });

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    expect(await screen.findByRole('link', { name: /Northwind: Specials/i })).toHaveAttribute(
      'href',
      '/tv/202-northwind/specials',
    );
    expect(screen.queryByRole('button', { name: 'Specials' })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return url.pathname === '/api/media/tv/202/episodes' && url.searchParams.get('season') === '1';
        }),
      ).toBe(true);
    });
    expect(await screen.findByText('Pilot')).toBeInTheDocument();
    expect(screen.queryByText('Atom Eve')).not.toBeInTheDocument();
  });

  test('specials route renders special episodes from the dedicated endpoint', async () => {
    mockApi({ includeSpecials: true });

    renderAt('/tv/202-northwind/specials');

    expect(await screen.findByRole('heading', { name: 'Northwind: Specials' })).toBeInTheDocument();
    expect(await screen.findByRole('heading', { name: 'Special episodes' })).toBeInTheDocument();
    expect(await screen.findByText('Atom Eve')).toBeInTheDocument();
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([input]) => requestPath(input) === '/api/media/tv/202/specials')).toBe(true);
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return url.pathname === '/api/media/tv/202/episodes' && url.searchParams.get('season') === '0';
        }),
      ).toBe(true);
    });
  });

  test('legacy special episode route canonicalizes to the specials episode route', async () => {
    mockApi({ includeSpecials: true });

    renderAt('/tv/202-northwind/season/0/episode/1-atom-eve');

    expect(await screen.findByRole('heading', { name: 'Atom Eve' })).toBeInTheDocument();
    expect(screen.getByText('S0')).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole('link', { name: 'Northwind' })).toHaveAttribute(
        'href',
        '/tv/202-northwind/specials',
      );
    });
  });

  test('canonical tv slug route renders detail by parsing the TMDB id prefix', async () => {
    mockApi();

    renderAt('/tv/202-northwind');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    await waitFor(() => {
      expect(fetchMock.mock.calls.some(([input]) => requestPath(input) === '/api/media/tv/202')).toBe(true);
    });
  });

  test('canonical movie links include descriptive slugs', async () => {
    mockApi();

    renderAt('/browse');

    const quietHourLinks = await screen.findAllByRole('link', { name: /The Quiet Hour/i });
    expect(quietHourLinks.some((link) => link.getAttribute('href') === '/movie/101-the-quiet-hour')).toBe(true);
  });

  test('tv media route keeps season tabs on one scrollable row for long-running shows', async () => {
    mockApi({ manySeasons: true });

    renderAt('/media/tv/202');

    const seasonTen = await screen.findByRole('button', { name: 'Season 10' });
    const seasonSelector = seasonTen.parentElement;

    expect(seasonSelector).not.toBeNull();
    expect(seasonSelector as HTMLElement).toHaveStyle({
      flexWrap: 'nowrap',
      overflowX: 'auto',
    });
    expect(seasonTen).toHaveStyle({
      flexShrink: '0',
      whiteSpace: 'nowrap',
    });
  });

  test('watching tv media route defaults to the continuation season', async () => {
    mockApi({ authenticated: true, manySeasons: true, nextEpisodeSeason: 2 });

    renderAt('/tv/202-northwind');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    expect(await screen.findByText('Second Season Return')).toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return url.pathname === '/api/media/tv/202/episodes' && url.searchParams.get('season') === '2';
        }),
      ).toBe(true);
    });
  });

  test('explicit season query wins over the continuation season', async () => {
    mockApi({ authenticated: true, manySeasons: true, nextEpisodeSeason: 2 });

    renderAt('/tv/202-northwind?season=1');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    expect(await screen.findByText('Pilot')).toBeInTheDocument();
    expect(screen.queryByText('Second Season Return')).not.toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return url.pathname === '/api/media/tv/202/episodes' && url.searchParams.get('season') === '1';
        }),
      ).toBe(true);
    });
  });

  test('non-watching tv media route keeps the season one default', async () => {
    mockApi({ authenticated: true, manySeasons: true, nextEpisodeSeason: 2, showStatus: 'planning' });

    renderAt('/tv/202-northwind');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    expect(await screen.findByText('Pilot')).toBeInTheDocument();
    expect(screen.queryByText('Second Season Return')).not.toBeInTheDocument();
    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input]) => {
          const url = requestUrl(input);
          return url.pathname === '/api/media/tv/202/episodes' && url.searchParams.get('season') === '1';
        }),
      ).toBe(true);
    });
    expect(fetchMock.mock.calls.some(([input]) => requestPath(input) === '/api/library/tv/202/next-episode')).toBe(false);
  });

  test('tv media route adds vertical spacing before season reviews', async () => {
    mockApi();

    renderAt('/media/tv/202');

    const seasonReviews = await screen.findByRole('heading', { name: 'Season reviews' });

    expect(seasonReviews.closest('section')).toHaveStyle({ marginTop: '32px' });
  });

  test('movie media route labels the completed date as watched at', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/movie/101');

    expect(await screen.findByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
    expect(await screen.findByText('Watched at')).toBeInTheDocument();
    const watchedDateInput = screen.getByLabelText('Movie watched date');
    expect(watchedDateInput).toHaveAttribute('type', 'date');
    expect(watchedDateInput).toHaveValue(formatLocalDateInputValue(completedFixtureAt));
    expect(watchedDateInput).toBeVisible();
    expect(screen.queryByText('Started')).not.toBeInTheDocument();
  });

  test('completed movie media route edits watched at date', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/movie/101');

    const input = await screen.findByLabelText('Movie watched date');
    expect(input).toHaveAttribute('type', 'date');
    expect(input).toHaveValue(formatLocalDateInputValue(completedFixtureAt));
    expect(input).toBeVisible();
    expect(screen.queryByRole('button', { name: 'Open Movie watched date calendar' })).not.toBeInTheDocument();

    fireEvent.change(input, { target: { value: '2026-01-10' } });
    fireEvent.blur(input);

    await waitFor(() => {
      const body = lastJsonBodyFor('/api/library/movie/101', 'PUT');
      expect(body).not.toBeNull();
      expectLocalDate(body?.completedAt, 2026, 1, 10);
    });
  });

  test('non-completed movie media route keeps watched at read-only', async () => {
    mockApi({ authenticated: true, movieStatus: 'planning' });

    renderAt('/media/movie/101');

    expect(await screen.findByText('Watched at')).toBeInTheDocument();
    const showCard = screen.getByText('Your score').closest('section');
    expect(showCard).not.toBeNull();
    expect(within(showCard as HTMLElement).getByText('-')).toBeInTheDocument();
    expect(screen.queryByLabelText('Movie watched date')).not.toBeInTheDocument();
  });

  test('media route places favorite share and icon-only clear before collections', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/movie/101');

    const favorite = await screen.findByRole('button', { name: 'Favorite' });
    const clear = screen.getByRole('button', { name: 'Clear' });
    const share = screen.getByRole('button', { name: 'Share' });
    const collections = screen.getByRole('button', { name: 'Collections' });
    const actionRow = favorite.parentElement;

    expect(actionRow).toHaveStyle({
      display: 'grid',
      gridTemplateColumns: 'minmax(0, 1fr) 42px 42px',
    });
    expect(collections).toHaveStyle({ gridColumn: '1 / -1' });
    expect(favorite.compareDocumentPosition(share)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(share.compareDocumentPosition(clear)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(share.compareDocumentPosition(collections)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(clear).toHaveClass('media-clear-button');
    expect(clear).toHaveTextContent('');
    expect(clear).toHaveAttribute('title', 'Clear');
    expect(indexCss).toMatch(/\.media-clear-button:hover:not\(:disabled\)\s*\{[\s\S]*background:\s*#ef4444;/);
  });

  test('media route confirms before clearing a title from the library', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Clear' }));

    const dialog = screen.getByRole('dialog', { name: 'Clear from list' });
    expect(
      within(dialog).getByText(
        'This will remove this movie from your list and delete all progress, including watched episodes, completed seasons, scores, dates, favorites, and rewatches.',
      ),
    ).toBeInTheDocument();
    expect(
      fetchMock.mock.calls.some(([input, init]) => requestPath(input) === '/api/library/movie/101' && init?.method === 'DELETE'),
    ).toBe(false);

    await user.click(within(dialog).getByRole('button', { name: 'Clear' }));

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input, init]) => requestPath(input) === '/api/library/movie/101' && init?.method === 'DELETE'),
      ).toBe(true);
    });
  });

  test('media route refreshes episode progress after clearing a show', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/tv/202');

    const seasonProgress = await screen.findByText('Season progress');
    const progressSection = seasonProgress.closest('section');
    expect(progressSection).not.toBeNull();
    await waitFor(() => {
      expect(progressSection).toHaveTextContent('1 / 1');
    });

    await user.click(screen.getByRole('button', { name: 'Clear' }));
    await user.click(within(screen.getByRole('dialog', { name: 'Clear from list' })).getByRole('button', { name: 'Clear' }));

    await waitFor(() => {
      expect(progressSection).toHaveTextContent('0 / 1');
    });
  });

  test('media route copies the share URL when native share is unavailable', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Share' }));

    await waitFor(() => {
      expect(writeText).toHaveBeenCalledWith('http://localhost:3000/movie/101-the-quiet-hour');
    });
    expect(await screen.findByRole('status')).toHaveTextContent('Link copied');
    expect(screen.queryByRole('dialog', { name: 'Share The Quiet Hour' })).not.toBeInTheDocument();
  });

  test('media route uses native share directly when supported', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();
    const share = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Share' }));

    expect(share).toHaveBeenCalledWith({
      title: 'The Quiet Hour',
      url: 'http://localhost:3000/movie/101-the-quiet-hour',
    });
    expect(screen.queryByRole('dialog', { name: 'Share The Quiet Hour' })).not.toBeInTheDocument();
  });

  test('movie media route can log a completed rewatch', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Log rewatch' }));

    await screen.findByText('1');
    expect(
      fetchMock.mock.calls.some(([input, init]) => {
        const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
        return url.includes('/api/library/movie/101/rewatches') && init?.method === 'POST';
      }),
    ).toBe(true);
  });

  test('movie media route links to the next movie under the user score', async () => {
    mockApi({ authenticated: true, movieNextMovie: true });

    renderAt('/media/movie/101');

    expect(await screen.findByRole('heading', { name: 'The Quiet Hour' })).toBeInTheDocument();
    const scoreLabel = await screen.findByText('Your score');
    const scoreColumn = scoreLabel.parentElement;
    expect(scoreColumn).not.toBeNull();

    const nextMovieLink = within(scoreColumn as HTMLElement).getByRole('link', {
      name: 'Next movie The Quiet Hour Returns',
    });
    expect(nextMovieLink).toHaveAttribute('href', '/movie/102-the-quiet-hour-returns');
  });

  test('tv media route lets authenticated users rate the show itself with season one started fallback', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    const showScore = await screen.findByText('Show score');
    const showCard = showScore.closest('section');
    expect(showCard).not.toBeNull();
    const startedInput = within(showCard as HTMLElement).getByLabelText('Show started date');
    expect(startedInput).toHaveAttribute('type', 'date');
    expect(startedInput).toHaveValue('2026-02-01');
    expect(startedInput).toBeVisible();
    expect(screen.getByText('Season score')).toBeInTheDocument();
  });

  test('watching tv media route edits started and keeps completed read-only', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/tv/202');

    const startedInput = await screen.findByLabelText('Show started date');
    expect(startedInput).toHaveAttribute('type', 'date');
    expect(startedInput).toHaveValue('2026-02-01');
    expect(startedInput).toBeVisible();
    const showCard = screen.getByText('Show score').closest('section');
    expect(showCard).not.toBeNull();
    expect(within(showCard as HTMLElement).getByText('Completed')).toBeInTheDocument();
    expect(within(showCard as HTMLElement).getByText('-')).toBeInTheDocument();
    expect(screen.queryByLabelText('Show completed date')).not.toBeInTheDocument();
  });

  test('planning tv media route keeps started read-only as a placeholder', async () => {
    mockApi({ authenticated: true, showStatus: 'planning' });

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getAllByRole('combobox')[0]).toHaveValue('planning');
    });
    const showCard = screen.getByText('Show score').closest('section');
    expect(showCard).not.toBeNull();
    const startedStat = within(showCard as HTMLElement).getByText('Started').parentElement;
    expect(startedStat).not.toBeNull();
    expect(within(startedStat as HTMLElement).getByText('-')).toBeInTheDocument();
    expect(screen.queryByLabelText('Show started date')).not.toBeInTheDocument();
  });

  test('typing a date saves it once, when the field is left', async () => {
    mockApi({ authenticated: true });
    renderAt('/media/movie/101');
    const input = await screen.findByLabelText('Movie watched date');

    fireEvent.change(input, { target: { value: '0002-01-10' } });
    fireEvent.blur(input);
    expect(input).toHaveValue(formatLocalDateInputValue(completedFixtureAt));

    fireEvent.change(input, { target: { value: '2026-01-01' } });
    fireEvent.change(input, { target: { value: '2026-01-12' } });
    expect(input).toHaveValue('2026-01-12');
    expect(lastJsonBodyFor('/api/library/movie/101', 'PUT')).toBeNull();

    fireEvent.keyDown(input, { key: 'Enter' });
    fireEvent.blur(input);

    await waitFor(() => {
      expectLocalDate(lastJsonBodyFor('/api/library/movie/101', 'PUT')?.completedAt, 2026, 1, 12);
    });
    const saves = vi.mocked(fetch).mock.calls.filter(
      ([url, init]) => String(url).endsWith('/api/library/movie/101') && init?.method === 'PUT',
    );
    expect(saves).toHaveLength(1);
  });

  test('completed tv media route edits completed date', async () => {
    mockApi({ authenticated: true, completedShow: true });

    renderAt('/media/tv/202');

    const completedInput = await screen.findByLabelText('Show completed date');
    expect(completedInput).toHaveAttribute('type', 'date');
    expect(completedInput).toHaveValue(formatLocalDateInputValue(completedFixtureAt));
    expect(completedInput).toBeVisible();

    fireEvent.change(completedInput, { target: { value: '2026-01-10' } });
    fireEvent.blur(completedInput);

    await waitFor(() => {
      const body = lastJsonBodyFor('/api/library/tv/202', 'PUT');
      expect(body).not.toBeNull();
      expectLocalDate(body?.completedAt, 2026, 1, 10);
    });
  });

  test('watching season media route edits started date', async () => {
    mockApi({ authenticated: true });

    renderAt('/media/tv/202');

    const startedInput = await screen.findByLabelText('Season started date');
    expect(startedInput).toHaveAttribute('type', 'date');
    expect(startedInput).toHaveValue('2026-02-01');
    expect(startedInput).toBeVisible();
    expect(screen.queryByLabelText('Season completed date')).not.toBeInTheDocument();
  });

  test('completed season media route edits completed date', async () => {
    mockApi({ authenticated: true, completedSeason: true });

    renderAt('/media/tv/202');

    const completedInput = await screen.findByLabelText('Season completed date');
    expect(completedInput).toHaveAttribute('type', 'date');
    expect(completedInput).toHaveValue('2026-02-10');
    expect(completedInput).toBeVisible();
    expect(screen.queryByLabelText('Season started date')).not.toBeInTheDocument();

    fireEvent.change(completedInput, { target: { value: '2026-02-05' } });
    fireEvent.blur(completedInput);

    await waitFor(() => {
      const body = lastJsonBodyFor('/api/library/tv/202/seasons/1', 'PUT');
      expect(body).not.toBeNull();
      expectLocalDate(body?.completedAt, 2026, 2, 5);
    });
  });

  test('tv media route shows season stats in overview and show stats in summary', async () => {
    mockApi();

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();

    const overviewLabel = screen.getByText('Overview');
    const overviewSection = overviewLabel.closest('section');
    expect(overviewSection).not.toBeNull();
    expect(within(overviewSection as HTMLElement).getByText('Season 1 TMDB')).toBeInTheDocument();
    expect(within(overviewSection as HTMLElement).getByText('8.2')).toBeInTheDocument();
    expect(within(overviewSection as HTMLElement).getByText('Season 1 Community')).toBeInTheDocument();
    expect(within(overviewSection as HTMLElement).getByText('9.1')).toBeInTheDocument();
    expect(within(overviewSection as HTMLElement).getByText('Season 1 Votes')).toBeInTheDocument();
    expect(within(overviewSection as HTMLElement).getByText('3')).toBeInTheDocument();

    const summaryLabel = screen.getByText('Community Score');
    const summaryCard = summaryLabel.closest('.card');
    expect(summaryCard).not.toBeNull();
    expect(within(summaryCard as HTMLElement).getByText('8.7')).toBeInTheDocument();
    expect(within(summaryCard as HTMLElement).getByText('12')).toBeInTheDocument();
  });

  test('season score updates refresh the media detail community stats', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/tv/202');

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
    const detailCallsBefore = fetchMock.mock.calls.filter(([input]) => requestPath(input) === '/api/media/tv/202').length;
    const seasonScore = await screen.findByText('Season score');
    const seasonScoreCard = seasonScore.closest('section');
    expect(seasonScoreCard).not.toBeNull();

    await user.click(within(seasonScoreCard as HTMLElement).getAllByRole('button')[8]);

    await waitFor(() => {
      const detailCallsAfter = fetchMock.mock.calls.filter(([input]) => requestPath(input) === '/api/media/tv/202').length;
      expect(detailCallsAfter).toBeGreaterThan(detailCallsBefore);
    });
  });

  test('tv media route separates first watch and active rewatch progress', async () => {
    mockApi({ authenticated: true, completedSeason: true });
    const user = userEvent.setup();

    renderAt('/media/tv/202');

    expect(await screen.findByRole('tab', { name: 'First watch' })).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: 'Rewatch' }));
    await user.click(await screen.findByRole('button', { name: 'Start rewatch' }));

    expect(await screen.findByText('Rewatching')).toBeInTheDocument();
    await user.click(await screen.findByLabelText('Mark episode 1 rewatched'));

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input, init]) => {
          const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
          return (
            url.includes('/api/library/tv/202/seasons/1/rewatch/episodes') &&
            init?.method === 'PUT' &&
            String(init.body).includes('"episodeNumber":1')
          );
        }),
      ).toBe(true);
    });
  });

  test('tv media route allows rewatching a fully watched season before the show is completed', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/tv/202');

    await user.click(await screen.findByRole('tab', { name: 'Rewatch' }));

    expect(await screen.findByRole('button', { name: 'Start rewatch' })).toBeInTheDocument();
    expect(screen.queryByText('Complete this season before starting a rewatch.')).not.toBeInTheDocument();
  });

  test('episode rows navigate to an episode page with episode scoped reviews', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/tv/202');

    await user.click(await screen.findByRole('link', { name: 'Pilot' }));

    expect(await screen.findByRole('heading', { name: 'Pilot' })).toBeInTheDocument();
    expect(await screen.findByText('Episode review')).toBeInTheDocument();
    expect(await screen.findByText(hasText('A bold episode take'))).toBeInTheDocument();
  });

  test('unaired episode page disables progress and hides review composer', async () => {
    mockApi({ authenticated: true, unairedEpisode: true });

    renderAt('/media/tv/202/seasons/1/episodes/1');

    const markWatched = await screen.findByRole('button', { name: 'Mark episode watched' });
    expect(markWatched).toBeDisabled();
    expect(markWatched).toHaveClass('btn');
    expect(markWatched).not.toHaveClass('btn-primary');
    expect(await screen.findByText('This episode has not aired yet.')).toBeInTheDocument();
    expect(screen.queryByText('Episode review')).not.toBeInTheDocument();
    expect(screen.queryByPlaceholderText('Write a review…')).not.toBeInTheDocument();
  });

  test('profile reviews tab renders a user review with target context', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/u/Duck%20Fan/reviews');

    expect(await screen.findByRole('heading', { name: 'Duck Fan' })).toBeInTheDocument();
    expect((await screen.findByText('Northwind')).closest('a')).toHaveAttribute(
      'href',
      '/tv/202-northwind/season/1/episode/1-episode-1#review-review-1',
    );
    expect(await screen.findByText('Season 1, Episode 1')).toBeInTheDocument();
    const mehBadge = await screen.findByTitle('Meh');
    expect(mehBadge.querySelector('svg')).toBeInTheDocument();
    expect(await screen.findByLabelText('Admin role')).toHaveClass('user-role-tag-admin');
    const reviewBody = await screen.findByText(hasText('A bold episode take'));
    expect(reviewBody).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Open' })).not.toBeInTheDocument();

    await user.click(reviewBody);

    expect(await screen.findByRole('heading', { name: 'Pilot' })).toBeInTheDocument();
    expect(await screen.findByText('Episode review')).toBeInTheDocument();
  });

  test('collection detail route renders description and ordered media', async () => {
    mockApi();

    renderAt('/u/Duck%20Fan/collections/halloween');

    expect(await screen.findByRole('heading', { name: 'Halloween' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Back to collections' })).toHaveAttribute(
      'href',
      '/user/Duck%20Fan/collections',
    );
    expect(screen.getByText('October watches.')).toBeInTheDocument();
    expect(screen.getByText('The Quiet Hour')).toBeInTheDocument();
    expect(screen.getByText('Northwind')).toBeInTheDocument();
    expect(screen.getByText('The Quiet Hour').compareDocumentPosition(screen.getByText('Northwind'))).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    expect(screen.queryByText(/manual order/i)).not.toBeInTheDocument();
  });

  test('collection add title results close when search loses focus or clicking outside', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/u/Duck%20Fan/collections/halloween');

    expect(await screen.findByRole('heading', { name: 'Halloween' })).toBeInTheDocument();
    const searchInput = screen.getByLabelText('Search titles to add');
    await user.type(searchInput, 'sherlock');

    expect(await screen.findByText('Sherlock')).toBeInTheDocument();
    fireEvent.blur(searchInput);

    await waitFor(() => {
      expect(screen.queryByText('Sherlock')).not.toBeInTheDocument();
    });

    fireEvent.focus(searchInput);
    expect(await screen.findByText('Sherlock')).toBeInTheDocument();

    await user.click(screen.getByText('Sherlock'));

    await waitFor(() => {
      expect(screen.queryByText('Sherlock')).not.toBeInTheDocument();
    });

    fireEvent.focus(searchInput);
    expect(await screen.findByText('Sherlock')).toBeInTheDocument();

    await user.click(screen.getByRole('heading', { name: 'Add title' }));

    await waitFor(() => {
      expect(screen.queryByText('Sherlock')).not.toBeInTheDocument();
    });

    await user.click(searchInput);
    expect(await screen.findByText('Sherlock')).toBeInTheDocument();
  });

  test('collection add title marks existing and newly added media as added', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/u/Duck%20Fan/collections/halloween');

    expect(await screen.findByRole('heading', { name: 'Halloween' })).toBeInTheDocument();
    const searchInput = screen.getByLabelText('Search titles to add');

    await user.type(searchInput, 'north');
    const existingButton = await screen.findByRole('button', { name: 'Added Northwind' });
    expect(existingButton).toBeDisabled();

    await user.clear(searchInput);
    await user.type(searchInput, 'sherlock');
    const addButton = await screen.findByRole('button', { name: 'Add Sherlock' });
    expect(addButton).toBeEnabled();

    await user.click(addButton);

    const addedButton = await screen.findByRole('button', { name: 'Added Sherlock' });
    expect(addedButton).toBeDisabled();
    expect(addedButton).toHaveTextContent('Added');
  });

  test('collection detail uses horizontal item controls with distinct hover hooks', async () => {
    mockApi({ authenticated: true });

    renderAt('/u/Duck%20Fan/collections/halloween');

    expect(await screen.findByRole('heading', { name: 'Halloween' })).toBeInTheDocument();

    const left = screen.getByRole('button', { name: 'Move The Quiet Hour left' });
    const right = screen.getByRole('button', { name: 'Move The Quiet Hour right' });
    const lastLeft = screen.getByRole('button', { name: 'Move Northwind left' });
    const lastRight = screen.getByRole('button', { name: 'Move Northwind right' });
    const remove = screen.getByRole('button', { name: 'Remove The Quiet Hour' });

    expect(left).toBeDisabled();
    expect(left).toHaveClass('collection-item-control-disabled');
    expect(right).toBeEnabled();
    expect(right).not.toHaveClass('collection-item-control-disabled');
    expect(lastLeft).toBeEnabled();
    expect(lastLeft).not.toHaveClass('collection-item-control-disabled');
    expect(lastRight).toBeDisabled();
    expect(lastRight).toHaveClass('collection-item-control-disabled');
    expect(left).toHaveClass('collection-item-control-move');
    expect(right).toHaveClass('collection-item-control-move');
    expect(remove).toHaveClass('collection-item-control-delete');
    expect(screen.queryByRole('button', { name: 'Move The Quiet Hour up' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Move The Quiet Hour down' })).not.toBeInTheDocument();
  });

  test('media page collection picker adds the current media to an existing collection', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Collections' }));
    await user.click(await screen.findByRole('button', { name: 'Add to Halloween' }));

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input, init]) => {
          return (
            requestPath(input) === '/api/collections/collection-1/items' &&
            init?.method === 'POST' &&
            typeof init.body === 'string' &&
            JSON.parse(init.body).mediaType === 'movie' &&
            JSON.parse(init.body).tmdbId === 101
          );
        }),
      ).toBe(true);
    });
  });

  test('media page collection picker can create a collection and add the current media', async () => {
    mockApi({ authenticated: true });
    const user = userEvent.setup();

    renderAt('/media/movie/101');

    await user.click(await screen.findByRole('button', { name: 'Collections' }));
    await user.click(await screen.findByRole('button', { name: 'New collection' }));
    expect(screen.getByLabelText('Description (Optional)')).toBeInTheDocument();
    await user.type(screen.getByLabelText('Collection name'), 'Halloween Night');
    await user.click(screen.getByRole('button', { name: 'Create and add' }));

    await waitFor(() => {
      expect(
        fetchMock.mock.calls.some(([input, init]) => {
          return (
            requestPath(input) === '/api/collections' &&
            init?.method === 'POST' &&
            typeof init.body === 'string' &&
            JSON.parse(init.body).name === 'Halloween Night'
          );
        }),
      ).toBe(true);
      expect(
        fetchMock.mock.calls.some(([input, init]) => {
          return requestPath(input) === '/api/collections/collection-2/items' && init?.method === 'POST';
        }),
      ).toBe(true);
    });
  });

  test('person route renders biography and known credits', async () => {
    mockApi();

    renderAt('/people/303');

    expect(await screen.findByRole('heading', { name: 'Elaine Vosse' })).toBeInTheDocument();
    expect(await screen.findByText('Award-winning actor.')).toBeInTheDocument();
    expect(await screen.findByText('Northwind')).toBeInTheDocument();
  });

  test('person route accepts SEO id-slug urls from cast links', async () => {
    mockApi();

    renderAt('/people/303-elaine-vosse');

    expect(await screen.findByRole('heading', { name: 'Elaine Vosse' })).toBeInTheDocument();
    expect(await screen.findByText('Award-winning actor.')).toBeInTheDocument();
    expect(await screen.findByText('Northwind')).toBeInTheDocument();
    expect(screen.queryByText("That person page doesn't exist.")).not.toBeInTheDocument();
  });

  test('navbar search supports media navigation only', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/browse');

    await user.type(screen.getByPlaceholderText('Search shows and movies…'), 'elaine');

    expect(await screen.findByText('No results yet.')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /Elaine Vosse/i })).not.toBeInTheDocument();

    await user.clear(screen.getByPlaceholderText('Search shows and movies…'));
    await user.type(screen.getByPlaceholderText('Search shows and movies…'), 'north');
    await user.click(await screen.findByRole('button', { name: /Northwind/i }));

    expect(await screen.findByRole('heading', { name: 'Northwind' })).toBeInTheDocument();
  });

  test('social route searches app users', async () => {
    mockApi();
    const user = userEvent.setup();

    renderAt('/social');

    await user.type(await screen.findByPlaceholderText('Search people by username…'), 'duck');

    const result = await screen.findByRole('link', { name: 'Duck Fan' });
    expect(result).toHaveAttribute('href', '/user/Duck%20Fan');
  });

  test('admin route renders the admin overview for admin users', async () => {
    mockApi({ authenticated: true, role: 'admin' });

    renderAt('/admin');

    expect(await screen.findByRole('heading', { name: 'Admin dashboard' })).toBeInTheDocument();
    expect(await screen.findByText('Open reports')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input]) => {
      const requestUrl = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
      const url = new URL(requestUrl, 'http://localhost');
      return url.pathname === '/api/admin/stats' && url.searchParams.get('period') === 'lifetime';
    })).toBe(true);
  });

  test('admin reports show reported target details and an open link', async () => {
    mockApi({ authenticated: true, role: 'admin' });

    renderAt('/admin/reports');

    expect(await screen.findByText('Reported post body')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: /open post/i })).toHaveAttribute('href', '/posts/post-1');
    expect(screen.getByText('Post about Northwind')).toBeInTheDocument();
  });

  test('admin announcements form stays mounted while typing title and body', async () => {
    mockApi({ authenticated: true, role: 'admin', adminAnnouncements: true });
    const user = userEvent.setup();

    renderAt('/admin/announcements');

    await screen.findByText('Announcment: Existing announcement');
    await user.type(screen.getByPlaceholderText('Title'), 'Service update');
    await user.type(screen.getByPlaceholderText('Announcement body'), 'Maintenance tonight');

    expect(screen.getByPlaceholderText('Title')).toHaveValue('Service update');
    expect(screen.getByPlaceholderText('Announcement body')).toHaveValue('Maintenance tonight');
    expect(screen.getByRole('button', { name: 'Create' })).toBeEnabled();
  });

  test('admin audit log shows actor username', async () => {
    mockApi({ authenticated: true, role: 'admin' });

    renderAt('/admin/audit');

    expect(await screen.findByText('mohammad')).toBeInTheDocument();
    expect(screen.getByText('suspend_user')).toBeInTheDocument();
  });
});

function renderAt(route: string) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockApi(options: {
  authenticated?: boolean;
  role?: string;
  completedSeason?: boolean;
  includeSpecials?: boolean;
  manySeasons?: boolean;
  unairedEpisode?: boolean;
  pendingRecommendations?: boolean;
  recommendations?: boolean;
  adminAnnouncements?: boolean;
  movieNextMovie?: boolean;
  movieStatus?: 'completed' | 'planning';
  showStatus?: 'watching' | 'completed' | 'planning';
  nextEpisodeSeason?: number;
  completedShow?: boolean;
} = {}) {
  let tvLibraryCleared = false;
  let collections = [
    {
      id: 'collection-1',
      name: 'Halloween',
      slug: 'halloween',
      description: 'October watches.',
      itemCount: 2,
      previewItems: [
        {
          mediaType: 'movie',
          tmdbId: 101,
          title: 'The Quiet Hour',
          releaseYear: 2024,
          posterPath: '/quiet.jpg',
          backdropPath: null,
        },
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2025,
          posterPath: '/northwind.jpg',
          backdropPath: null,
        },
      ],
      createdAt: '2026-05-01T00:00:00Z',
      updatedAt: '2026-05-01T00:00:00Z',
      ownedByViewer: options.authenticated ?? false,
      containsRequestedMedia: false,
      visibility: 'public',
    },
  ];

  fetchMock.mockImplementation(async (input, init) => {
    const requestUrl =
      typeof input === 'string'
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;
    const url = new URL(requestUrl, 'http://localhost');

    if (url.pathname === '/api/search/multi') {
      const query = (url.searchParams.get('q') || '').toLowerCase();
      if (query.includes('slow')) {
        return new Promise<Response>(() => {});
      }

      if (query.includes('broken')) {
        return jsonResponse({ message: 'Search failed' }, 500);
      }

      if (query.includes('elaine')) {
        return jsonResponse({
          content: [
            {
              resultType: 'person',
              id: 303,
              title: 'Elaine Vosse',
              profilePath: '/elaine.jpg',
              knownForDepartment: 'Acting',
            },
          ],
          page: 1,
          size: 1,
          totalElements: 1,
          totalPages: 1,
          last: true,
        });
      }

      if (query.includes('galaxy')) {
        const requestedPage = Number(url.searchParams.get('page') || '1');
        const content = Array.from({ length: 8 }, (_, index) => {
          const number = (requestedPage - 1) * 8 + index + 1;
          return {
            resultType: 'media',
            id: 900 + number,
            mediaType: 'tv',
            title: `Galaxy ${number}`,
            releaseYear: 2020,
            posterPath: null,
            rating10: 7.5,
            communityScore100: 75,
          };
        });
        return jsonResponse({
          content,
          page: requestedPage,
          size: 8,
          totalElements: 24,
          totalPages: 3,
          last: requestedPage >= 3,
        });
      }

      if (query.includes('sherlock')) {
        return jsonResponse({
          content: [
            {
              resultType: 'media',
              id: 303,
              mediaType: 'tv',
              title: 'Sherlock',
              releaseYear: 2010,
              posterPath: '/sherlock.jpg',
              rating10: 8.9,
              communityScore100: 89,
            },
          ],
          page: 1,
          size: 1,
          totalElements: 1,
          totalPages: 1,
          last: true,
        });
      }

      return jsonResponse({
        content: [
          {
            resultType: 'media',
            id: 202,
            mediaType: 'tv',
            title: 'Northwind',
            releaseYear: 2025,
            posterPath: '/northwind.jpg',
            rating10: 8.4,
            communityScore100: 84,
          },
        ],
        page: 1,
        size: 1,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/auth/me') {
      if (options.authenticated) {
        return jsonResponse({
          id: 'user-1',
          email: 'duck@example.com',
          username: 'Duck Fan',
          role: options.role ?? 'user',
          bio: null,
          avatarUrl: null,
          bannerUrl: null,
          emailVerified: true,
        });
      }
      return jsonResponse({}, 401);
    }

    if (url.pathname === '/api/admin/stats') {
      return jsonResponse({
        period: url.searchParams.get('period') ?? 'lifetime',
        counts: {
          users: 12,
          activeUsers: 10,
          suspendedUsers: 1,
          bannedUsers: 1,
          verifiedUsers: 8,
          posts: 20,
          reviews: 14,
          comments: 6,
          reports: 3,
          libraryEntries: 22,
          favorites: 7,
          collections: 4,
          activeSessions: 5,
          announcements: 1,
        },
        mostReviewedShows: [],
        mostReviewedMovies: [],
        mostFavoritedShows: [],
        mostFavoritedMovies: [],
        mostPostedMedia: [],
        mostActiveUsers: [],
        highestReportTargets: [],
        moderation: {
          openReports: 2,
          actionedReports: 1,
          dismissedReports: 0,
          warnings: 1,
          suspensions: 1,
          bans: 1,
          unbans: 0,
          bannedAccountsPastAppeal: 0,
        },
      });
    }

    if (url.pathname === '/api/admin/report-groups') {
      return jsonResponse({
        content: [
          {
            targetType: 'post',
            targetId: 'post-1',
            status: 'open',
            reportCount: 1,
            firstReportedAt: '2026-05-01T10:00:00Z',
            latestReportedAt: '2026-05-01T10:00:00Z',
            targetPreview: 'Reporter reason',
            target: {
              targetType: 'post',
              targetId: 'post-1',
              title: 'Post about Northwind',
              body: 'Reported post body',
              status: 'active',
              url: '/posts/post-1',
              author: {
                id: 'user-1',
                username: 'Duck Fan',
                role: 'user',
                avatarUrl: null,
              },
              media: {
                mediaType: 'tv',
                tmdbId: 202,
                title: 'Northwind',
                posterPath: '/northwind.jpg',
              },
              reviewTargetType: null,
              seasonNumber: null,
              episodeNumber: null,
              createdAt: '2026-04-30T12:00:00Z',
              deletedAt: null,
            },
            targetOwner: {
              id: 'user-1',
              username: 'Duck Fan',
              role: 'user',
              avatarUrl: null,
            },
            reports: [],
          },
        ],
        page: 0,
        size: 20,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/admin/announcements') {
      return jsonResponse(options.adminAnnouncements ? [
        {
          id: 'announcement-1',
          title: 'Existing announcement',
          body: 'Pinned copy',
          placements: ['home', 'social'],
          status: 'draft',
          startsAt: null,
          expiresAt: null,
          publishedAt: null,
          unpublishedAt: null,
          createdAt: '2026-05-01T00:00:00Z',
          updatedAt: '2026-05-01T00:00:00Z',
        },
      ] : []);
    }

    if (url.pathname === '/api/admin/audit-log') {
      return jsonResponse({
        content: [
          {
            id: 'audit-1',
            actorId: 'user-1',
            actorUsername: 'mohammad',
            actorRole: 'owner',
            actionType: 'suspend_user',
            targetType: 'user',
            targetId: 'target-1',
            reason: 'spam',
            metadata: {},
            ipAddress: null,
            userAgent: null,
            createdAt: '2026-05-07T00:29:32Z',
          },
        ],
        page: 0,
        size: 25,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/announcements/active') {
      return jsonResponse([]);
    }

    if (url.pathname === '/api/feed' && url.searchParams.get('scope') === 'global') {
      return jsonResponse({
        content: [],
        page: 0,
        size: 0,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    if (url.pathname === '/api/feed' && url.searchParams.get('scope') === 'following') {
      return jsonResponse({
        content: [],
        page: 0,
        size: 0,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    if (url.pathname === '/api/library/airing-soon') {
      return jsonResponse([]);
    }

    if (url.pathname === '/api/users/Duck%20Fan/library' || url.pathname === '/api/users/Duck Fan/library') {
      return jsonResponse([]);
    }

    if (url.pathname === '/api/users' && url.searchParams.get('q') === 'duck') {
      return jsonResponse([
        {
          id: 'user-1',
          username: 'Duck Fan',
          avatarUrl: null,
        },
      ]);
    }

    if (url.pathname === '/api/users/Duck%20Fan' || url.pathname === '/api/users/Duck Fan') {
      return jsonResponse({
        id: 'user-1',
        username: 'Duck Fan',
        bio: null,
        avatarUrl: null,
        bannerUrl: null,
        emailVerified: true,
        createdAt: '2026-01-01T00:00:00Z',
        followersCount: 0,
        followingCount: 0,
        isFollowing: false,
        isSelf: options.authenticated ?? false,
        stats: {
          totalShows: 1,
          totalMovies: 0,
          episodesWatched: 1,
          meanScore: 8,
          daysWatched: 0.1,
          watchingCount: 1,
          completedCount: 0,
          planningCount: 0,
          pausedCount: 0,
          droppedCount: 0,
          reviewsWritten: 0,
        },
        visibility: 'public',
      });
    }

    if (url.pathname === '/api/users/Duck%20Fan/reviews' || url.pathname === '/api/users/Duck Fan/reviews') {
      return jsonResponse(reviewPage());
    }

    if (url.pathname === '/api/users/Duck%20Fan/collections' || url.pathname === '/api/users/Duck Fan/collections') {
      return jsonResponse(collections);
    }

    if (
      url.pathname === '/api/users/Duck%20Fan/collections/halloween' ||
      url.pathname === '/api/users/Duck Fan/collections/halloween'
    ) {
      return jsonResponse({
        id: 'collection-1',
        owner: {
          id: 'user-1',
          username: 'Duck Fan',
          avatarUrl: null,
        },
        name: 'Halloween',
        slug: 'halloween',
        description: 'October watches.',
        itemCount: 2,
        items: [
          {
            id: 'item-1',
            mediaType: 'movie',
            tmdbId: 101,
            title: 'The Quiet Hour',
            releaseYear: 2024,
            posterPath: '/quiet.jpg',
            backdropPath: null,
            position: 0,
            addedAt: '2026-05-01T00:00:00Z',
          },
          {
            id: 'item-2',
            mediaType: 'tv',
            tmdbId: 202,
            title: 'Northwind',
            releaseYear: 2025,
            posterPath: '/northwind.jpg',
            backdropPath: null,
            position: 1,
            addedAt: '2026-05-01T00:00:00Z',
          },
        ],
        createdAt: '2026-05-01T00:00:00Z',
        updatedAt: '2026-05-01T00:00:00Z',
        ownedByViewer: options.authenticated ?? false,
        visibility: 'public',
      });
    }

    if (url.pathname === '/api/collections' && init?.method !== 'POST') {
      return jsonResponse(collections);
    }

    if (url.pathname === '/api/collections' && init?.method === 'POST') {
      const body = typeof init.body === 'string' ? JSON.parse(init.body) : {};
      const created = {
        id: 'collection-2',
        name: body.name,
        slug: 'halloween-night',
        description: body.description ?? null,
        itemCount: 0,
        previewItems: [],
        createdAt: '2026-05-02T00:00:00Z',
        updatedAt: '2026-05-02T00:00:00Z',
        ownedByViewer: true,
        containsRequestedMedia: false,
        visibility: 'public',
      };
      collections = [...collections, created];
      return jsonResponse(created, 201);
    }

    if (url.pathname === '/api/collections/collection-1/items' && init?.method === 'POST') {
      const body = typeof init.body === 'string' ? JSON.parse(init.body) : {};
      collections = collections.map((collection) =>
        collection.id === 'collection-1'
          ? { ...collection, containsRequestedMedia: true, itemCount: collection.itemCount + 1 }
          : collection,
      );
      return jsonResponse({
        id: body.tmdbId === 303 ? 'item-sherlock' : 'item-existing',
        mediaType: body.mediaType ?? 'movie',
        tmdbId: body.tmdbId ?? 101,
        title: body.tmdbId === 303 ? 'Sherlock' : 'The Quiet Hour',
        releaseYear: body.tmdbId === 303 ? 2010 : 2024,
        posterPath: body.tmdbId === 303 ? '/sherlock.jpg' : '/quiet.jpg',
        backdropPath: null,
        position: 2,
        addedAt: '2026-05-02T00:00:00Z',
      });
    }

    if (url.pathname === '/api/collections/collection-2/items' && init?.method === 'POST') {
      return jsonResponse({
        id: 'item-new',
        mediaType: 'movie',
        tmdbId: 101,
        title: 'The Quiet Hour',
        releaseYear: 2024,
        posterPath: '/quiet.jpg',
        backdropPath: null,
        position: 0,
        addedAt: '2026-05-02T00:00:00Z',
      });
    }

    if (url.pathname === '/api/media/trending') {
      return jsonResponse({
        content: [
          {
            id: 101,
            mediaType: 'movie',
            title: 'The Quiet Hour',
            releaseYear: 2024,
            posterPath: '/quiet.jpg',
            backdropPath: '/quiet-bg.jpg',
            genreNames: ['Drama'],
            rating10: 7.8,
            communityScore100: 78,
            voteCount: 900,
          },
        ],
        page: 1,
        size: 1,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/media/discover') {
      return jsonResponse({
        content: [
          {
            id: 102,
            mediaType: 'movie',
            title: 'Lantern Road',
            releaseYear: 2024,
            posterPath: '/lantern.jpg',
            backdropPath: '/lantern-bg.jpg',
            genreNames: ['Drama'],
            rating10: 8.1,
            communityScore100: 81,
            voteCount: 400,
          },
        ],
        page: 1,
        size: 1,
        totalElements: 1,
        totalPages: 1,
        last: true,
      });
    }

    if (url.pathname === '/api/recommendations/browse' && options.pendingRecommendations) {
      return new Promise<Response>(() => {});
    }

    if (url.pathname === '/api/recommendations/browse' && options.recommendations) {
      return jsonResponse({
        generatedAt: '2026-05-02T12:00:00Z',
        recommendedForYou: [
          {
            id: 301,
            mediaType: 'movie',
            title: 'New Drama',
            releaseYear: 2026,
            posterPath: '/new-drama.jpg',
            backdropPath: '/new-drama-bg.jpg',
            genreNames: ['Drama'],
            rating10: 8.6,
            communityScore100: 86,
            voteCount: 800,
            reason: 'Because you like Drama',
            sourceCount: 0,
            reasonCode: 'because_genre',
            sourceTypes: ['content'],
            exploration: false,
          },
        ],
        peopleYouFollowWatched: [
          {
            id: 302,
            mediaType: 'tv',
            title: 'Friend Mystery',
            releaseYear: 2025,
            posterPath: '/friend-mystery.jpg',
            backdropPath: '/friend-mystery-bg.jpg',
            genreNames: ['Mystery'],
            rating10: 8.4,
            communityScore100: 84,
            voteCount: 1200,
            reason: 'Watched by Goose Fan',
            sourceCount: 1,
            reasonCode: 'because_followed_users',
            sourceTypes: ['social'],
            exploration: false,
          },
        ],
      });
    }

    if (
      (url.pathname === '/api/recommendations/events' || url.pathname === '/api/recommendations/events/batch') &&
      init?.method === 'POST'
    ) {
      return new Response(null, { status: 204 });
    }

    if (url.pathname === '/api/media/movie/301') {
      return jsonResponse({
        id: 301,
        mediaType: 'movie',
        title: 'New Drama',
        originalTitle: 'New Drama',
        overview: 'A recommended drama.',
        status: 'Released',
        genres: ['Drama'],
        runtime: 104,
        seasonCount: null,
        episodeCount: null,
        networkOrStudio: 'Quack Films',
        country: 'US',
        certification: 'PG-13',
        posterPath: '/new-drama.jpg',
        backdropPath: '/new-drama-bg.jpg',
        rating10: 8.6,
        communityScore100: 86,
        voteCount: 800,
        cast: [],
        tags: [],
        seasons: [],
      });
    }

    if (url.pathname === '/api/media/tv/202') {
      const seasons = options.manySeasons
        ? Array.from({ length: 10 }, (_, index) => {
            const seasonNumber = index + 1;
            return {
              seasonNumber,
              name: `Season ${seasonNumber}`,
              episodeCount: 8,
              posterPath: `/s${seasonNumber}.jpg`,
              rating10: 8.2,
              communityRating10: 9.1,
              communityRatingCount: 3,
            };
          })
        : options.includeSpecials
          ? [
              {
                seasonNumber: 1,
                name: 'Season 1',
                episodeCount: 8,
                posterPath: '/s1.jpg',
                rating10: 8.2,
                communityRating10: 9.1,
                communityRatingCount: 3,
              },
            ]
        : [
            {
              seasonNumber: 1,
              name: 'Season 1',
              episodeCount: 8,
              posterPath: '/s1.jpg',
              rating10: 8.2,
              communityRating10: 9.1,
              communityRatingCount: 3,
            },
          ];

      return jsonResponse({
        id: 202,
        mediaType: 'tv',
        title: 'Northwind',
        originalTitle: 'Northwind',
        overview: 'Cold open mystery.',
        status: 'Returning Series',
        genres: ['Mystery'],
        runtime: 52,
        seasonCount: seasons.length,
        episodeCount: seasons.reduce((total, season) => total + season.episodeCount, 0),
        networkOrStudio: 'Lumen+',
        country: 'US',
        certification: 'TV-MA',
        posterPath: '/northwind.jpg',
        backdropPath: '/northwind-bg.jpg',
        rating10: 8.4,
        communityScore100: 84,
        voteCount: 1200,
        communityRating10: 8.7,
        communityRatingCount: 12,
        cast: [{ id: 1, name: 'Jude Okafor', character: 'Samuel Reyes', profilePath: '/jude.jpg' }],
        tags: ['ice storm'],
        seasons,
        specials: options.includeSpecials
          ? {
              seasonNumber: 0,
              name: 'Specials',
              episodeCount: 1,
              posterPath: '/specials.jpg',
              rating10: 8.6,
            }
          : null,
      });
    }

    if (url.pathname === '/api/media/tv/202/specials') {
      return jsonResponse({
        id: 202,
        mediaType: 'tv',
        title: 'Northwind: Specials',
        originalTitle: 'Northwind: Specials',
        overview: 'Special origin stories.',
        status: 'Returning Series',
        genres: ['Mystery'],
        runtime: 52,
        seasonCount: 1,
        episodeCount: 1,
        networkOrStudio: 'Lumen+',
        country: 'US',
        certification: 'TV-MA',
        posterPath: '/specials.jpg',
        backdropPath: '/northwind-bg.jpg',
        rating10: 8.6,
        communityScore100: 86,
        voteCount: 1200,
        communityRating10: null,
        communityRatingCount: 0,
        cast: [{ id: 1, name: 'Jude Okafor', character: 'Samuel Reyes', profilePath: '/jude.jpg' }],
        tags: ['ice storm'],
        seasons: [
          {
            seasonNumber: 0,
            name: 'Specials',
            episodeCount: 1,
            posterPath: '/specials.jpg',
            rating10: 8.6,
            communityRating10: null,
            communityRatingCount: 0,
          },
        ],
        mediaVariant: 'specials',
        parentTitle: 'Northwind',
        specials: null,
      });
    }

    if (url.pathname === '/api/media/movie/101') {
      return jsonResponse({
        id: 101,
        mediaType: 'movie',
        title: 'The Quiet Hour',
        originalTitle: 'The Quiet Hour',
        overview: 'A midnight drama.',
        status: 'Released',
        genres: ['Drama'],
        runtime: 104,
        seasonCount: null,
        episodeCount: null,
        networkOrStudio: 'Quiet Films',
        country: 'US',
        certification: 'PG-13',
        posterPath: '/quiet.jpg',
        backdropPath: '/quiet-bg.jpg',
        rating10: 7.8,
        communityScore100: 78,
        voteCount: 900,
        cast: [],
        tags: ['slow burn'],
        seasons: [],
        nextMovie: options.movieNextMovie
          ? {
              id: 102,
              mediaType: 'movie',
              title: 'The Quiet Hour Returns',
              releaseYear: 2025,
              posterPath: '/quiet-returns.jpg',
              backdropPath: '/quiet-returns-bg.jpg',
              genreNames: ['Drama'],
              rating10: 8.1,
              communityScore100: 81,
              voteCount: 500,
            }
          : null,
      });
    }

    if (url.pathname === '/api/library/movie/101') {
      if (init?.method === 'DELETE') {
        return new Response(null, { status: 204 });
      }
      return jsonResponse({
        mediaType: 'movie',
        tmdbId: 101,
        status: options.movieStatus ?? 'completed',
        favorite: false,
        score: 9,
        startedAt: '2026-01-04T10:15:30Z',
        completedAt: (options.movieStatus ?? 'completed') === 'completed' ? completedFixtureAt : null,
        rewatches: 0,
      });
    }

    if (url.pathname === '/api/library/movie/101/rewatches' && init?.method === 'POST') {
      return jsonResponse({
        mediaType: 'movie',
        tmdbId: 101,
        scope: 'movie',
        seasonNumber: null,
        status: 'completed',
        startedAt: '2026-04-27T12:00:00Z',
        completedAt: '2026-04-27T12:00:00Z',
        rewatches: 1,
        showRewatches: 1,
      });
    }

    if (url.pathname === '/api/library/tv/202') {
      if (init?.method === 'DELETE') {
        tvLibraryCleared = true;
        return new Response(null, { status: 204 });
      }
      if (tvLibraryCleared) {
        return jsonResponse({
          mediaType: 'tv',
          tmdbId: 202,
          status: null,
          favorite: false,
          score: null,
          startedAt: null,
          completedAt: null,
          rewatches: 0,
        });
      }
      const showStatus = options.completedShow ? 'completed' : options.showStatus ?? 'watching';
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        status: showStatus,
        favorite: false,
        score: 8,
        startedAt: showStatus === 'completed' ? '2026-01-04T10:15:30Z' : null,
        completedAt: showStatus === 'completed' ? completedFixtureAt : null,
        rewatches: 0,
      });
    }

    if (url.pathname === '/api/library/tv/202/next-episode') {
      const nextEpisodeSeason = options.nextEpisodeSeason ?? 1;
      return jsonResponse({
        canAdvance: true,
        nextEpisode: {
          seasonNumber: nextEpisodeSeason,
          episodeNumber: nextEpisodeSeason === 2 ? 1 : 2,
        },
        lastWatched: {
          seasonNumber: nextEpisodeSeason === 2 ? 1 : nextEpisodeSeason,
          episodeNumber: nextEpisodeSeason === 2 ? 8 : 1,
        },
      });
    }

    if (url.pathname === '/api/media/movie/101/reviews' || url.pathname === '/api/media/tv/202/reviews') {
      if (url.searchParams.get('target') === 'episode') {
        return jsonResponse(reviewPage());
      }
      return jsonResponse({
        content: [],
        page: 1,
        size: 0,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    if (url.pathname === '/api/media/tv/202/episodes') {
      if (url.searchParams.get('season') === '2') {
        return jsonResponse([
          {
            id: 21,
            episodeNumber: 1,
            title: 'Second Season Return',
            airDate: '2025-02-10',
            runtime: 50,
            rating10: 8.1,
            stillPath: '/s2e1.jpg',
            episodeType: 'standard',
          },
        ]);
      }

      if (options.includeSpecials && url.searchParams.get('season') === '0') {
        return jsonResponse([
          {
            id: 10,
            episodeNumber: 1,
            title: 'Atom Eve',
            airDate: '2023-07-21',
            runtime: 55,
            rating10: 8.6,
            stillPath: '/atom-eve.jpg',
            episodeType: 'standard',
          },
        ]);
      }

      return jsonResponse([
        {
          id: 1,
          episodeNumber: 1,
          title: 'Pilot',
          airDate: options.unairedEpisode ? '2099-01-10' : '2025-01-10',
          runtime: 52,
          rating10: 8.4,
          stillPath: '/ep1.jpg',
          episodeType: 'finale',
        },
      ]);
    }

    if (url.pathname === '/api/media/tv/202/seasons/0/episodes/1') {
      return jsonResponse({
        id: 10,
        seasonNumber: 0,
        episodeNumber: 1,
        title: 'Atom Eve',
        overview: 'A special origin story.',
        airDate: '2023-07-21',
        runtime: 55,
        rating10: 8.6,
        stillPath: '/atom-eve.jpg',
      });
    }

    if (url.pathname === '/api/media/tv/202/seasons/1/episodes/1') {
      return jsonResponse({
        id: 1,
        seasonNumber: 1,
        episodeNumber: 1,
        title: 'Pilot',
        overview: 'A cold case opens.',
        airDate: options.unairedEpisode ? '2099-01-10' : '2025-01-10',
        runtime: 52,
        rating10: 8.4,
        stillPath: '/ep1.jpg',
      });
    }

    if (url.pathname === '/api/library/tv/202/episodes') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: Number(url.searchParams.get('season') || 1),
        episodes: tvLibraryCleared ? [] : [{ episodeNumber: 1, watched: true }],
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/1') {
      if (tvLibraryCleared) {
        return jsonResponse({
          mediaType: 'tv',
          tmdbId: 202,
          seasonNumber: 1,
          status: null,
          score: null,
          watchedEpisodeCount: 0,
          totalEpisodeCount: null,
          isCompleted: false,
          startedAt: null,
          completedAt: null,
          rewatches: 0,
        });
      }
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 1,
        status: options.completedSeason ? 'completed' : 'watching',
        score: 9,
        watchedEpisodeCount: 1,
        totalEpisodeCount: options.completedSeason ? 1 : 8,
        isCompleted: options.completedSeason ?? false,
        startedAt: '2026-02-01T12:00:00Z',
        completedAt: options.completedSeason ? '2026-02-10T12:00:00Z' : null,
        rewatches: 0,
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/2') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 2,
        status: 'watching',
        score: null,
        watchedEpisodeCount: 0,
        totalEpisodeCount: 8,
        isCompleted: false,
        startedAt: null,
        completedAt: null,
        rewatches: 0,
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/0') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        mediaVariant: 'specials',
        seasonNumber: 0,
        status: 'watching',
        score: 8,
        watchedEpisodeCount: 1,
        totalEpisodeCount: 1,
        isCompleted: false,
        startedAt: '2026-02-01T12:00:00Z',
        rewatches: 0,
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/1/rewatch') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 1,
        status: null,
        startedAt: null,
        completedAt: null,
        seasonRewatches: 0,
        showRewatches: 0,
        episodes: [],
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/2/rewatch') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 2,
        status: null,
        startedAt: null,
        completedAt: null,
        seasonRewatches: 0,
        showRewatches: 0,
        episodes: [],
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/0/rewatch') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        mediaVariant: 'specials',
        seasonNumber: 0,
        status: null,
        startedAt: null,
        completedAt: null,
        seasonRewatches: 0,
        showRewatches: 0,
        episodes: [],
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/1/rewatch/start' && init?.method === 'POST') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 1,
        status: 'active',
        startedAt: '2026-04-27T12:00:00Z',
        completedAt: null,
        seasonRewatches: 0,
        showRewatches: 0,
        episodes: [{ episodeNumber: 1, watched: false }],
      });
    }

    if (url.pathname === '/api/library/tv/202/seasons/1/rewatch/episodes' && init?.method === 'PUT') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 1,
        accepted: [{
          mediaType: 'tv',
          tmdbId: 202,
          seasonNumber: 1,
          episodeNumber: 1,
          watched: true,
          passCompleted: true,
          seasonRewatches: 1,
          showRewatches: 1,
        }],
        rejectedEpisodeNumbers: [],
        passCompleted: true,
        seasonRewatches: 1,
        showRewatches: 1,
        activitySummary: null,
      });
    }

    if (url.pathname === '/api/people/303') {
      return jsonResponse({
        id: 303,
        name: 'Elaine Vosse',
        profilePath: '/elaine.jpg',
        knownForDepartment: 'Acting',
        biography: 'Award-winning actor.',
        combinedCredits: [
          {
            id: 202,
            mediaType: 'tv',
            title: 'Northwind',
            releaseYear: 2025,
            posterPath: '/northwind.jpg',
            rating10: 8.4,
            communityScore100: 84,
          },
        ],
      });
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}

function requestPath(input: Parameters<typeof fetch>[0]) {
  return requestUrl(input).pathname;
}

function requestUrl(input: Parameters<typeof fetch>[0]) {
  const requestUrl =
    typeof input === 'string'
      ? input
      : input instanceof URL
        ? input.toString()
        : input.url;
  return new URL(requestUrl, 'http://localhost');
}

function lastJsonBodyFor(pathname: string, method: string) {
  const matchingCalls = fetchMock.mock.calls.filter(([input, init]) => {
    return requestPath(input) === pathname && init?.method === method;
  });
  const lastCall = matchingCalls.at(-1);
  if (!lastCall || typeof lastCall[1]?.body !== 'string') {
    return null;
  }
  return JSON.parse(lastCall[1].body) as Record<string, string | null | undefined>;
}

function hasRecommendationEvent(eventType: string, tmdbId: number) {
  return fetchMock.mock.calls.some(([input, init]) => {
    const pathname = requestPath(input);
    if (init?.method !== 'POST' || typeof init.body !== 'string') {
      return false;
    }
    if (pathname === '/api/recommendations/events') {
      const body = JSON.parse(init.body) as { eventType?: string; tmdbId?: number };
      return body.eventType === eventType && body.tmdbId === tmdbId;
    }
    if (pathname === '/api/recommendations/events/batch') {
      const body = JSON.parse(init.body) as { events?: Array<{ eventType?: string; tmdbId?: number }> };
      return (body.events ?? []).some((event) => event.eventType === eventType && event.tmdbId === tmdbId);
    }
    return false;
  });
}

function expectLocalDate(value: string | null | undefined, year: number, month: number, day: number) {
  expect(value).toEqual(expect.any(String));
  const date = new Date(value as string);
  expect(date.getFullYear()).toBe(year);
  expect(date.getMonth() + 1).toBe(month);
  expect(date.getDate()).toBe(day);
}

function formatLocalDateInputValue(value: string) {
  const date = new Date(value);
  const year = String(date.getFullYear()).padStart(4, '0');
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function reviewPage() {
  return {
    content: [
      {
        id: 'review-1',
        author: {
          id: 'user-1',
          username: 'Duck Fan',
          role: 'admin',
          avatarUrl: null,
        },
        media: {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          posterPath: '/northwind.jpg',
        },
        targetType: 'episode',
        seasonNumber: 1,
        episodeNumber: 1,
        sentiment: 'meh',
        body: 'A **bold** episode take',
        createdAt: '2026-05-01T12:00:00Z',
        updatedAt: '2026-05-01T12:00:00Z',
        upvoteCount: 3,
        downvoteCount: 1,
        rankingScore: 0.43,
        viewerVote: null,
        ownedByViewer: false,
      },
    ],
    page: 0,
    size: 20,
    totalElements: 1,
    totalPages: 1,
    last: true,
  };
}

function hasText(text: string) {
  return (_content: string, element: Element | null) =>
    element?.textContent === text && Array.from(element.children).every((child) => child.textContent !== text);
}

function jsonResponse(data: unknown, status = 200) {
  return Promise.resolve(
    new Response(JSON.stringify(data), {
      status,
      headers: {
        'Content-Type': 'application/json',
      },
    }),
  );
}
