/// <reference types="node" />

import { QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import type { FeedItem } from '../feed/api';
import { feedFilterItems, feedRequestUrls, filterFeedItemsForRequest } from '../feed/testFixtures';
import { HomePage } from './HomePage';
import type { AiringSoonItem } from '../library/api';
import {
  createMatchMedia,
  createTestQueryClient,
  jsonResponse,
  movieLibraryEntry,
  requestUrl,
  showLibraryEntry,
} from '../testUtils';

const indexCss = readFileSync('src/index.css', 'utf8');
const fetchMock = vi.fn<typeof fetch>();

describe('HomePage status composer', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal('matchMedia', createMatchMedia(false));
    localStorage.clear();
  });

  afterEach(() => {
    fetchMock.mockReset();
    localStorage.clear();
  });

  test('submits a markdown post, clears the draft, and refreshes the feed on success', async () => {
    const user = userEvent.setup();
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    const textarea = screen.getByPlaceholderText('Write a post…');
    await user.type(textarea, '**hello**');
    await user.click(screen.getByRole('button', { name: 'Post' }));

    await waitFor(() => expect(textarea).toHaveValue(''));
    expect(await screen.findByText('hello', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.queryByText('**hello**')).not.toBeInTheDocument();

    await waitFor(() => {
      const postCall = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input).href;
        return url.includes('/api/feed') && init?.method === 'POST';
      });
      expect(postCall).toBeTruthy();
    });
  });

  test('shows an inline error and preserves the draft on failure', async () => {
    const user = userEvent.setup();
    mockHomeApi({ failPostMessage: 'Server said no.' });

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    const textarea = screen.getByPlaceholderText('Write a post…');
    await user.type(textarea, '**hello**');
    await user.click(screen.getByRole('button', { name: 'Post' }));

    expect(await screen.findByText('Server said no.')).toBeInTheDocument();
    expect(textarea).toHaveValue('**hello**');
  });

  test('uses the signed-in avatar image in the composer and markdown preview', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      avatarUrl: 'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp',
    });

    renderHomePage();

    await screen.findByText('No activity from people you follow');
    expect(screen.getByAltText('duckfan')).toHaveAttribute(
      'src',
      'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp',
    );

    await user.type(screen.getByPlaceholderText('Write a post…'), 'hello');

    expect(screen.getAllByAltText('duckfan')).toHaveLength(2);
  });

  test('expands the status textarea as the draft grows', async () => {
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    const textarea = screen.getByPlaceholderText('Write a post…') as HTMLTextAreaElement;
    Object.defineProperty(textarea, 'scrollHeight', { configurable: true, value: 144 });

    fireEvent.change(textarea, {
      target: { value: 'A longer status draft\nthat wraps onto multiple lines\nand needs more room.' },
    });

    expect(textarea.style.height).toBe('144px');
    expect(textarea.style.overflowY).toBe('hidden');
  });

  test('updates infinite feed like counts immediately after liking a post', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      feedItems: [
        {
          id: 'post-liked',
          feedItemType: 'post',
          actor: { id: 'user-2', username: 'goosefan', avatarUrl: null },
          media: null,
          body: 'Like me',
          activityType: null,
          seasonNumber: null,
          episodeNumber: null,
          createdAt: '2026-04-22T18:00:00Z',
          likeCount: 4,
          commentCount: 0,
          likedByViewer: false,
        },
      ],
    });

    renderHomePage();

    expect(await screen.findByText('Like me')).toBeInTheDocument();
    expect(screen.getByText('4')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Like post' }));

    expect(await screen.findByRole('button', { name: 'Unlike post' })).toBeInTheDocument();
    expect(screen.getByText('5')).toBeInTheDocument();
  });

  test('filters feed items by checked categories and marks the active filter', async () => {
    const user = userEvent.setup();
    const items = feedFilterItems();
    mockHomeApi({ feedItems: items });

    const { container } = renderHomePage();

    expect(await screen.findByText('Written update')).toBeInTheDocument();
    expect(screen.getByText('Watched Northwind')).toBeInTheDocument();
    expect(screen.getByText('Review Harbor')).toBeInTheDocument();
    expect(container.querySelector('.feed-filter-dot')).not.toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Filter feed' }));

    const statuses = screen.getByRole('checkbox', { name: 'Statuses' });
    const reviews = screen.getByRole('checkbox', { name: 'Reviews' });
    const posts = screen.getByRole('checkbox', { name: 'Posts' });
    expect(statuses).toBeChecked();
    expect(reviews).toBeChecked();
    expect(posts).toBeChecked();

    await user.click(statuses);
    await user.click(posts);

    await waitFor(() => {
      expect(screen.queryByText('Written update')).not.toBeInTheDocument();
      expect(screen.queryByText('Watched Northwind')).not.toBeInTheDocument();
      expect(screen.getByText('Review Harbor')).toBeInTheDocument();
    });
    expect(container.querySelector('.feed-filter-dot')).toBeInTheDocument();

    await waitFor(() => {
      expect(feedRequestUrls(fetchMock)).toContain('/api/feed?scope=following&page=0&size=20&types=review');
    });
  });

  test('allows an empty filter selection and resets back to everything', async () => {
    const user = userEvent.setup();
    mockHomeApi({ feedItems: feedFilterItems() });

    const { container } = renderHomePage();

    expect(await screen.findByText('Written update')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Filter feed' }));
    await user.click(screen.getByRole('checkbox', { name: 'Statuses' }));
    await user.click(screen.getByRole('checkbox', { name: 'Reviews' }));
    await user.click(screen.getByRole('checkbox', { name: 'Posts' }));

    expect(await screen.findByText('No activity matches these filters')).toBeInTheDocument();
    expect(container.querySelector('.feed-filter-dot')).toBeInTheDocument();
    expect(feedRequestUrls(fetchMock)).toContain('/api/feed?scope=following&page=0&size=20&types=');

    await user.click(screen.getByRole('button', { name: 'Show everything' }));

    expect(await screen.findByText('Written update')).toBeInTheDocument();
    expect(screen.getByText('Watched Northwind')).toBeInTheDocument();
    expect(screen.getByText('Review Harbor')).toBeInTheDocument();
    expect(container.querySelector('.feed-filter-dot')).not.toBeInTheDocument();
  });

  test('renders active home announcements above Airing soon', async () => {
    mockHomeApi({
      homeAnnouncements: [
        {
          id: 'announcement-1',
          title: 'Maintenance window',
          body: 'QuackTrack will be read-only tonight.',
          placements: ['home'],
          status: 'published',
          startsAt: '2026-05-06T10:00:00Z',
          expiresAt: null,
          publishedAt: '2026-05-06T10:00:00Z',
        },
      ],
    });

    renderHomePage();

    const announcement = await screen.findByText('Announcment: Maintenance window');
    const airingSoon = await screen.findByRole('heading', { name: 'Airing soon' });

    expect(announcement.compareDocumentPosition(airingSoon)).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect(screen.getByText('QuackTrack will be read-only tonight.')).toBeInTheDocument();
  });

  test('hides airing soon cards outside the selected range', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      airingSoon: [
        {
          mediaType: 'tv',
          tmdbId: 101,
          title: 'Northwind',
          posterPath: '/northwind.jpg',
          seasonNumber: 1,
          episodeNumber: 2,
          airDate: localDateOnly(7),
        },
        {
          mediaType: 'tv',
          tmdbId: 102,
          title: 'Silo',
          posterPath: '/silo.jpg',
          seasonNumber: 4,
          episodeNumber: 1,
          airDate: localDateOnly(400),
        },
      ],
    });

    renderHomePage();

    const range = await screen.findByRole('combobox', { name: 'Airing soon range' });
    expect(range).toHaveValue('month');
    expect(await screen.findByAltText('Northwind TV Poster')).toBeInTheDocument();
    expect(screen.getByText('S1 E2')).toBeInTheDocument();
    expect(screen.queryByAltText('Silo TV Poster')).not.toBeInTheDocument();
    expect(screen.queryByText('S4 E1')).not.toBeInTheDocument();

    await user.selectOptions(range, 'all');

    expect(range).toHaveValue('all');
    expect(screen.getByAltText('Silo TV Poster')).toBeInTheDocument();
    expect(screen.getByText('S4 E1')).toBeInTheDocument();
    expect(localStorage.getItem('qt-airing-soon-horizon')).toBe('all');
  });

  test('uses the stored airing soon range on load', async () => {
    localStorage.setItem('qt-airing-soon-horizon', 'week');
    mockHomeApi({
      airingSoon: [
        {
          mediaType: 'tv',
          tmdbId: 101,
          title: 'Northwind',
          posterPath: '/northwind.jpg',
          seasonNumber: 1,
          episodeNumber: 2,
          airDate: localDateOnly(3),
        },
        {
          mediaType: 'tv',
          tmdbId: 103,
          title: 'Harbor',
          posterPath: '/harbor.jpg',
          seasonNumber: 2,
          episodeNumber: 1,
          airDate: localDateOnly(20),
        },
      ],
    });

    renderHomePage();

    expect(await screen.findByRole('combobox', { name: 'Airing soon range' })).toHaveValue('week');
    expect(await screen.findByAltText('Northwind TV Poster')).toBeInTheDocument();
    expect(screen.queryByAltText('Harbor TV Poster')).not.toBeInTheDocument();
  });

  test('lets the home page scroll as one document instead of pinning either column', async () => {
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    expect(document.querySelector('.home-sidebar')).toBeInTheDocument();

    const homeSidebarRule = indexCss.match(/\.home-sidebar\s*\{([\s\S]*?)\n\}/)?.[1] ?? '';
    expect(homeSidebarRule).not.toMatch(/position:\s*sticky;/);
    expect(homeSidebarRule).not.toMatch(/top:\s*76px;/);
  });

  test('hides caught-up watching TV shows from in progress', async () => {
    mockHomeApi({
      library: [
        movieLibraryEntry({ status: 'watching', completedAt: null }),
        showLibraryEntry({ watchedEpisodeCount: 12, hasUnwatchedAiredEpisode: false }),
      ],
    });

    renderHomePage();

    expect(await screen.findByAltText('The Quiet Hour Movie Poster')).toBeInTheDocument();
    expect(screen.queryByAltText('Northwind TV Poster')).not.toBeInTheDocument();
  });

  test('shows active rewatch passes in progress', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      library: [
        showLibraryEntry({
          status: 'completed',
          completedAt: '2026-01-18T22:05:00Z',
          watchedEpisodeCount: 8,
          rewatches: 1,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 1,
            watchedEpisodeCount: 0,
            totalEpisodeCount: 1,
            startedAt: '2026-04-27T12:00:00Z',
          },
        }),
      ],
    });

    renderHomePage();

    const poster = await screen.findByAltText('Northwind TV Poster');
    expect(poster).toBeInTheDocument();
    expect(screen.getByText('0/1')).toBeInTheDocument();

    await user.hover(poster);
    const rewatchButton = await screen.findByRole('button', { name: 'Mark next rewatch episode' });
    fireEvent.click(rewatchButton);

    await waitFor(() => {
      const rewatchCall = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input).href;
        return (
          url.includes('/api/library/tv/202/seasons/1/rewatch/episodes') &&
          init?.method === 'PUT' &&
          String(init.body).includes('"episodeNumber":1') &&
          String(init.body).includes('"watched":true')
        );
      });
      expect(rewatchCall).toBeTruthy();
    });
  });

  test('hides active rewatch passes with no next episode', async () => {
    mockHomeApi({
      library: [
        movieLibraryEntry({ status: 'watching', completedAt: null }),
        showLibraryEntry({
          status: 'completed',
          completedAt: '2026-01-18T22:05:00Z',
          watchedEpisodeCount: 8,
          rewatches: 1,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: null,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 1,
            startedAt: '2026-04-27T12:00:00Z',
          },
        }),
      ],
    });

    renderHomePage();

    expect(await screen.findByAltText('The Quiet Hour Movie Poster')).toBeInTheDocument();
    expect(screen.queryByAltText('Northwind TV Poster')).not.toBeInTheDocument();
  });

  test('shows first-watch and rewatch progress separately for the same show', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      nextEpisode: { seasonNumber: 4, episodeNumber: 3 },
      library: [
        showLibraryEntry({
          watchedEpisodeCount: 32,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 10,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
        }),
      ],
    });

    renderHomePage();

    const posters = await screen.findAllByAltText('Northwind TV Poster');
    expect(posters).toHaveLength(2);

    await user.hover(posters[0]);
    expect(await screen.findByText('S4E3')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Mark next episode' })).toBeInTheDocument();

    await user.hover(posters[1]);
    expect(await screen.findByText('Rewatch S1E2')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Mark next rewatch episode' })).toBeInTheDocument();
  });

  test('shows the next-episode action on touch devices without hover', async () => {
    const user = userEvent.setup();
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockHomeApi({
      nextEpisode: { seasonNumber: 1, episodeNumber: 4 },
      library: [
        showLibraryEntry({ hasUnwatchedAiredEpisode: true }),
      ],
    });

    renderHomePage();

    expect(await screen.findByAltText('Northwind TV Poster')).toBeInTheDocument();
    const markNextButton = await screen.findByRole('button', { name: 'Mark next episode' });
    await waitFor(() => expect(markNextButton).not.toBeDisabled());
    await user.click(markNextButton);

    await waitFor(() => {
      const markNextCall = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input).href;
        return url.includes('/api/library/tv/202/mark-next-episode') && init?.method === 'POST';
      });
      expect(markNextCall).toBeTruthy();
    });
  });

  test('offers to start the next season after completing a rewatch season from home', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      library: [
        showLibraryEntry({
          status: 'completed',
          completedAt: '2026-01-18T22:05:00Z',
          watchedEpisodeCount: 22,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 2,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
          seasons: [
            {
              seasonNumber: 1,
              status: 'completed',
              score: null,
              completed: true,
              watchedEpisodeCount: 10,
              totalEpisodeCount: 10,
              rewatches: 0,
              startedAt: '2026-01-04T10:15:30Z',
              completedAt: '2026-01-18T22:05:00Z',
            },
            {
              seasonNumber: 2,
              status: 'completed',
              score: null,
              completed: true,
              watchedEpisodeCount: 12,
              totalEpisodeCount: 12,
              rewatches: 0,
              startedAt: '2026-01-19T10:15:30Z',
              completedAt: '2026-01-28T22:05:00Z',
            },
          ],
        }),
      ],
      completedRewatchEpisode: 2,
    });

    renderHomePage();

    const poster = await screen.findByAltText('Northwind TV Poster');
    await user.hover(poster);
    fireEvent.click(await screen.findByRole('button', { name: 'Mark next rewatch episode' }));

    expect(await screen.findByText('Start S2 rewatch?')).toBeInTheDocument();
    // The show is completed and has no active pass left, so it leaves the list.
    const libraryRequests = () =>
      fetchMock.mock.calls.filter(([input]) => requestUrl(input).pathname === '/api/users/duckfan/library');
    await waitFor(() => expect(libraryRequests()).toHaveLength(2));
    expect(await screen.findByText('Start S2 rewatch?')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Dismiss next season rewatch' })).toBeInTheDocument();
    fireEvent.click(await screen.findByRole('button', { name: 'Start next season rewatch' }));

    await waitFor(() => {
      const startCall = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input).href;
        return (
          url.includes('/api/library/tv/202/seasons/2/rewatch/start') &&
          init?.method === 'POST'
        );
      });
      expect(startCall).toBeTruthy();
    });
  });

  test('shows next-season rewatch prompt only on the rewatch card', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      nextEpisode: { seasonNumber: 4, episodeNumber: 3 },
      library: [
        showLibraryEntry({
          watchedEpisodeCount: 32,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 2,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
          seasons: [
            {
              seasonNumber: 1,
              status: 'completed',
              score: null,
              completed: true,
              watchedEpisodeCount: 10,
              totalEpisodeCount: 10,
              rewatches: 0,
              startedAt: '2026-01-04T10:15:30Z',
              completedAt: '2026-01-18T22:05:00Z',
            },
            {
              seasonNumber: 2,
              status: 'completed',
              score: null,
              completed: true,
              watchedEpisodeCount: 12,
              totalEpisodeCount: 12,
              rewatches: 0,
              startedAt: '2026-01-19T10:15:30Z',
              completedAt: '2026-01-28T22:05:00Z',
            },
          ],
        }),
      ],
      completedRewatchEpisode: 2,
    });

    renderHomePage();

    const posters = await screen.findAllByAltText('Northwind TV Poster');
    expect(posters).toHaveLength(2);

    await user.hover(posters[1]);
    fireEvent.click(await screen.findByRole('button', { name: 'Mark next rewatch episode' }));

    await waitFor(() => {
      expect(screen.getAllByText('Start S2 rewatch?')).toHaveLength(1);
    });
  });

  test('keeps a rewatch prompt off the specials of the same show', async () => {
    const user = userEvent.setup();
    const consoleError = vi.spyOn(console, 'error');
    const completedSeason = {
      seasonNumber: 2,
      status: 'completed',
      score: null,
      completed: true,
      watchedEpisodeCount: 12,
      totalEpisodeCount: 12,
      rewatches: 0,
      startedAt: null,
      completedAt: null,
    };
    mockHomeApi({
      library: [
        showLibraryEntry({
          status: 'completed',
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 2,
            startedAt: '2026-04-27T12:00:00Z',
          },
          seasons: [completedSeason],
        }),
        showLibraryEntry({
          title: 'Northwind: Specials',
          mediaVariant: 'specials',
          hasUnwatchedAiredEpisode: true,
        }),
      ],
      completedRewatchEpisode: 2,
    });

    renderHomePage();

    await user.hover(await screen.findByAltText('Northwind TV Poster'));
    fireEvent.click(await screen.findByRole('button', { name: 'Mark next rewatch episode' }));

    expect(await screen.findAllByText('Start S2 rewatch?')).toHaveLength(1);
    expect(screen.getAllByAltText('Northwind: Specials TV Poster')).toHaveLength(1);
    expect(consoleError).not.toHaveBeenCalled();
    consoleError.mockRestore();
  });

  test('shows errors with a retry when the home requests fail', async () => {
    const user = userEvent.setup();
    mockHomeApi({ library: [showLibraryEntry({ hasUnwatchedAiredEpisode: true })] });
    const workingApi = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) =>
      ['/api/feed', '/api/library/airing-soon', '/api/users/duckfan/library'].includes(requestUrl(input).pathname)
        ? jsonResponse({ message: 'Nope' }, 500)
        : workingApi(input, init),
    );

    renderHomePage();

    expect(await screen.findByText("Couldn't load activity.")).toBeInTheDocument();
    expect(await screen.findByText("Couldn't load upcoming episodes.")).toBeInTheDocument();
    expect(await screen.findByText("Couldn't load what you have in progress.")).toBeInTheDocument();

    fetchMock.mockImplementation(workingApi);
    for (const button of screen.getAllByRole('button', { name: 'Try again' })) {
      await user.click(button);
    }

    expect(await screen.findByText('No activity from people you follow')).toBeInTheDocument();
    expect(await screen.findByText('Track shows to see upcoming episodes here.')).toBeInTheDocument();
    expect(await screen.findByAltText('Northwind TV Poster')).toBeInTheDocument();
  });

  test('says when upcoming episodes are outside the selected range', async () => {
    mockHomeApi({
      airingSoon: [
        {
          mediaType: 'tv',
          tmdbId: 101,
          title: 'Northwind',
          posterPath: null,
          seasonNumber: 1,
          episodeNumber: 2,
          airDate: localDateOnly(45),
        },
      ],
    });

    renderHomePage();

    expect(await screen.findByText(/Nothing airs in this range/)).toBeInTheDocument();
  });

  test('blocks the next-episode action when nothing has aired yet', async () => {
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockHomeApi({ library: [showLibraryEntry({ hasUnwatchedAiredEpisode: true })] });
    const workingApi = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) =>
      requestUrl(input).pathname.endsWith('/next-episode')
        ? jsonResponse({ canAdvance: false, lastWatched: null })
        : workingApi(input, init),
    );

    renderHomePage();

    expect(await screen.findByTitle('No new episodes aired yet')).toBeDisabled();
  });

  test('reports a failed next-episode save', async () => {
    const user = userEvent.setup();
    const alert = vi.fn();
    vi.stubGlobal('alert', alert);
    vi.stubGlobal('matchMedia', createMatchMedia(true));
    mockHomeApi({ library: [showLibraryEntry({ hasUnwatchedAiredEpisode: true })] });
    const workingApi = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) =>
      requestUrl(input).pathname.endsWith('/mark-next-episode')
        ? jsonResponse({ message: 'Slow down.' }, 429)
        : workingApi(input, init),
    );

    renderHomePage();

    const markNextButton = await screen.findByRole('button', { name: 'Mark next episode' });
    await waitFor(() => expect(markNextButton).not.toBeDisabled());
    await user.click(markNextButton);

    await waitFor(() => expect(alert).toHaveBeenCalledWith('Slow down.'));
  });
});

function renderHomePage() {
  const queryClient = createTestQueryClient();

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <HomePage onNav={() => {}} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function localDateOnly(daysFromToday: number): string {
  const date = new Date();
  date.setDate(date.getDate() + daysFromToday);
  const year = date.getFullYear();
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${year}-${month}-${day}`;
}

function mockHomeApi(options: {
  failPostMessage?: string;
  avatarUrl?: string | null;
  feedItems?: FeedItem[];
  library?: unknown[];
  completedRewatchEpisode?: number;
  nextEpisode?: { seasonNumber: number; episodeNumber: number } | null;
  homeAnnouncements?: unknown[];
  airingSoon?: AiringSoonItem[];
} = {}) {
  let feedItems = [...(options.feedItems ?? [])];
  let library = options.library ?? [];

  fetchMock.mockImplementation(async (input, init) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return jsonResponse({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        bio: '',
        avatarUrl: options.avatarUrl ?? null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/announcements/active' && url.searchParams.get('placement') === 'home') {
      return jsonResponse(options.homeAnnouncements ?? []);
    }

    if (url.pathname === '/api/feed' && url.searchParams.get('scope') === 'following') {
      const filteredFeedItems = filterFeedItemsForRequest(feedItems, url.searchParams.get('types'));
      return jsonResponse({
        content: filteredFeedItems,
        page: 0,
        size: filteredFeedItems.length,
        totalElements: filteredFeedItems.length,
        totalPages: filteredFeedItems.length === 0 ? 0 : 1,
        last: true,
      });
    }

    if (url.pathname === '/api/feed' && init?.method === 'POST') {
      if (options.failPostMessage) {
        return jsonResponse(
          {
            status: 400,
            error: 'Bad Request',
            message: options.failPostMessage,
            timestamp: '2026-04-22T00:00:00Z',
          },
          400,
        );
      }

      const body = JSON.parse(String(init.body)) as { body: string };
      const created = {
        id: 'post-1',
        feedItemType: 'post' as const,
        actor: { id: 'user-1', username: 'duckfan', avatarUrl: null },
        media: null,
        body: body.body,
        activityType: null,
        seasonNumber: null,
        episodeNumber: null,
        createdAt: '2026-04-22T18:00:00Z',
        likeCount: 0,
        commentCount: 0,
        likedByViewer: false,
      };
      feedItems = [created, ...feedItems];
      return jsonResponse(created, 201);
    }

    const likeMatch = url.pathname.match(/^\/api\/posts\/([^/]+)\/like$/);
    if (likeMatch && init?.method === 'PUT') {
      const postId = likeMatch[1];
      const updated = feedItems.find((item) => item.id === postId);
      if (!updated) {
        return jsonResponse({ message: 'Post not found' }, 404);
      }
      const response = {
        ...updated,
        likedByViewer: true,
        likeCount: updated.likedByViewer ? updated.likeCount : updated.likeCount + 1,
      };
      feedItems = feedItems.map((item) => (item.id === postId ? response : item));
      return jsonResponse(response);
    }

    if (url.pathname === '/api/library/airing-soon') {
      return jsonResponse(options.airingSoon ?? []);
    }

    if (url.pathname === '/api/library/tv/202/next-episode') {
      return jsonResponse({
        canAdvance: true,
        lastWatched: options.nextEpisode ?? null,
      });
    }

    if (url.pathname === '/api/library/tv/202/mark-next-episode' && init?.method === 'POST') {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: options.nextEpisode?.seasonNumber ?? 1,
        episodeNumber: options.nextEpisode?.episodeNumber ?? 1,
        watched: true,
      });
    }

    if (
      url.pathname === '/api/library/tv/202/seasons/1/rewatch/episodes' &&
      init?.method === 'PUT'
    ) {
      const body = String(init.body ?? '');
      const episodeNumber = body.includes('"episodeNumber":2') ? 2 : 1;
      const passCompleted = episodeNumber === 2 && options.completedRewatchEpisode === 2;
      if (passCompleted) {
        library = (library as Array<{ status: string }>).filter((entry) => entry.status === 'watching');
      }
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 1,
        accepted: [{
          mediaType: 'tv',
          tmdbId: 202,
          seasonNumber: 1,
          episodeNumber,
          watched: true,
          passCompleted,
          seasonRewatches: 1,
        }],
        rejectedEpisodeNumbers: [],
        passCompleted,
        seasonRewatches: 1,
      });
    }

    if (
      url.pathname === '/api/library/tv/202/seasons/2/rewatch/start' &&
      init?.method === 'POST'
    ) {
      return jsonResponse({
        mediaType: 'tv',
        tmdbId: 202,
        seasonNumber: 2,
        status: 'active',
        startedAt: '2026-04-27T12:20:00Z',
        completedAt: null,
        seasonRewatches: 0,
        episodes: [],
      });
    }

    if (url.pathname === '/api/users/duckfan/library') {
      return jsonResponse(library);
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}
