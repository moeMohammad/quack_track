/// <reference types="node" />

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { HomePage } from './HomePage';

const indexCss = readFileSync('src/index.css', 'utf8');
const fetchMock = vi.fn<typeof fetch>();

describe('HomePage status composer', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
    vi.stubGlobal('matchMedia', createMatchMedia(false));
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('submits a markdown post, clears the draft, and refreshes the feed on success', async () => {
    const user = userEvent.setup();
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    const textarea = screen.getByPlaceholderText('Write a status…');
    await user.type(textarea, '**hello**');
    await user.click(screen.getByRole('button', { name: 'Post' }));

    await waitFor(() => expect(textarea).toHaveValue(''));
    expect(await screen.findByText('hello', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.queryByText('**hello**')).not.toBeInTheDocument();

    await waitFor(() => {
      const postCall = fetchMock.mock.calls.find(([input, init]) => {
        const url = typeof input === 'string' ? input : input instanceof URL ? input.toString() : input.url;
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

    const textarea = screen.getByPlaceholderText('Write a status…');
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

    await user.type(screen.getByPlaceholderText('Write a status…'), 'hello');

    expect(screen.getAllByAltText('duckfan')).toHaveLength(2);
  });

  test('expands the status textarea as the draft grows', async () => {
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    const textarea = screen.getByPlaceholderText('Write a status…') as HTMLTextAreaElement;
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

  test('lets the home page scroll as one document instead of pinning either column', async () => {
    mockHomeApi();

    renderHomePage();

    await screen.findByText('No activity from people you follow');

    expect(document.querySelector('.home-sidebar')).toBeInTheDocument();

    const homeSidebarRule = indexCss.match(/\.home-sidebar\s*\{([\s\S]*?)\n\}/)?.[1] ?? '';
    expect(homeSidebarRule).not.toMatch(/position:\s*sticky;/);
    expect(homeSidebarRule).not.toMatch(/top:\s*76px;/);
    expect(indexCss).not.toMatch(/\.home-feed-scroll\s*\{[\s\S]*overflow-y:\s*auto;/);
    expect(indexCss).not.toMatch(/\.home-sidebar-scroll\s*\{[\s\S]*overflow-y:\s*auto;/);
  });

  test('hides caught-up watching TV shows from in progress', async () => {
    mockHomeApi({
      library: [
        {
          mediaType: 'movie',
          tmdbId: 101,
          title: 'The Quiet Hour',
          releaseYear: 2026,
          posterPath: '/quiet-hour.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 0,
          rewatches: 0,
          activeRewatch: null,
          genres: [],
          seasons: [],
        },
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 12,
          rewatches: 0,
          activeRewatch: null,
          hasUnwatchedAiredEpisode: false,
          genres: [],
          seasons: [],
        },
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
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'completed',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: '2026-01-18T22:05:00Z',
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 8,
          rewatches: 1,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 1,
            watchedEpisodeCount: 0,
            totalEpisodeCount: 1,
            startedAt: '2026-04-27T12:00:00Z',
          },
          genres: [],
          seasons: [],
        },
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
        const url =
          typeof input === 'string'
            ? input
            : input instanceof URL
              ? input.toString()
              : input.url;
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
        {
          mediaType: 'movie',
          tmdbId: 101,
          title: 'The Quiet Hour',
          releaseYear: 2026,
          posterPath: '/quiet-hour.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 0,
          rewatches: 0,
          activeRewatch: null,
          genres: [],
          seasons: [],
        },
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'completed',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: '2026-01-18T22:05:00Z',
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 8,
          rewatches: 1,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: null,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 1,
            startedAt: '2026-04-27T12:00:00Z',
          },
          genres: [],
          seasons: [],
        },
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
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 32,
          rewatches: 0,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 10,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
          genres: [],
          seasons: [],
        },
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
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 3,
          rewatches: 0,
          activeRewatch: null,
          hasUnwatchedAiredEpisode: true,
          genres: [],
          seasons: [],
        },
      ],
    });

    renderHomePage();

    expect(await screen.findByAltText('Northwind TV Poster')).toBeInTheDocument();
    const markNextButton = await screen.findByRole('button', { name: 'Mark next episode' });
    await waitFor(() => expect(markNextButton).not.toBeDisabled());
    await user.click(markNextButton);

    await waitFor(() => {
      const markNextCall = fetchMock.mock.calls.find(([input, init]) => {
        const url =
          typeof input === 'string'
            ? input
            : input instanceof URL
              ? input.toString()
              : input.url;
        return url.includes('/api/library/tv/202/mark-next-episode') && init?.method === 'POST';
      });
      expect(markNextCall).toBeTruthy();
    });
  });

  test('offers to start the next season after completing a rewatch season from home', async () => {
    const user = userEvent.setup();
    mockHomeApi({
      library: [
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'completed',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: '2026-01-18T22:05:00Z',
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 22,
          rewatches: 0,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 2,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
          genres: [],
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
        },
      ],
      completedRewatchEpisode: 2,
    });

    renderHomePage();

    const poster = await screen.findByAltText('Northwind TV Poster');
    await user.hover(poster);
    fireEvent.click(await screen.findByRole('button', { name: 'Mark next rewatch episode' }));

    expect(await screen.findByText('Start S2 rewatch?')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Dismiss next season rewatch' })).toBeInTheDocument();
    fireEvent.click(await screen.findByRole('button', { name: 'Start next season rewatch' }));

    await waitFor(() => {
      const startCall = fetchMock.mock.calls.find(([input, init]) => {
        const url =
          typeof input === 'string'
            ? input
            : input instanceof URL
              ? input.toString()
              : input.url;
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
        {
          mediaType: 'tv',
          tmdbId: 202,
          title: 'Northwind',
          releaseYear: 2026,
          posterPath: '/northwind.jpg',
          backdropPath: null,
          rating10: null,
          status: 'watching',
          favorite: false,
          score: null,
          startedAt: '2026-01-04T10:15:30Z',
          completedAt: null,
          lastInteractedAt: '2026-04-27T12:00:00Z',
          watchedEpisodeCount: 32,
          rewatches: 0,
          activeRewatch: {
            seasonNumber: 1,
            nextEpisodeNumber: 2,
            watchedEpisodeCount: 1,
            totalEpisodeCount: 2,
            startedAt: '2026-04-27T12:00:00Z',
          },
          hasUnwatchedAiredEpisode: true,
          genres: [],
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
        },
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
});

function renderHomePage() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
      },
      mutations: {
        retry: false,
      },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <HomePage onNav={() => {}} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockHomeApi(options: {
  failPostMessage?: string;
  avatarUrl?: string | null;
  feedItems?: Array<{
    id: string;
    feedItemType: 'post';
    actor: { id: string; username: string; avatarUrl: string | null };
    media: null;
    body: string;
    activityType: null;
    seasonNumber: null;
    episodeNumber: null;
    createdAt: string;
    likeCount: number;
    commentCount: number;
    likedByViewer: boolean;
  }>;
  library?: unknown[];
  completedRewatchEpisode?: number;
  nextEpisode?: { seasonNumber: number; episodeNumber: number } | null;
  homeAnnouncements?: unknown[];
} = {}) {
  let feedItems = [...(options.feedItems ?? [])];

  fetchMock.mockImplementation(async (input, init) => {
    const requestUrl =
      typeof input === 'string'
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;
    const url = new URL(requestUrl, 'http://localhost');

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
      return jsonResponse({
        content: feedItems,
        page: 0,
        size: feedItems.length,
        totalElements: feedItems.length,
        totalPages: feedItems.length === 0 ? 0 : 1,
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

    if (likeMatch && init?.method === 'DELETE') {
      const postId = likeMatch[1];
      const updated = feedItems.find((item) => item.id === postId);
      if (!updated) {
        return jsonResponse({ message: 'Post not found' }, 404);
      }
      const response = {
        ...updated,
        likedByViewer: false,
        likeCount: updated.likedByViewer ? Math.max(0, updated.likeCount - 1) : updated.likeCount,
      };
      feedItems = feedItems.map((item) => (item.id === postId ? response : item));
      return jsonResponse(response);
    }

    if (url.pathname === '/api/library/airing-soon') {
      return jsonResponse([]);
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
          showRewatches: passCompleted ? 0 : 1,
        }],
        rejectedEpisodeNumbers: [],
        passCompleted,
        seasonRewatches: 1,
        showRewatches: passCompleted ? 0 : 1,
        activitySummary: null,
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
        showRewatches: 0,
        episodes: [],
      });
    }

    if (url.pathname === '/api/users/duckfan/library') {
      return jsonResponse(options.library ?? []);
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}

function createMatchMedia(matches: boolean) {
  return (query: string): MediaQueryList => ({
    matches,
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    addEventListener: vi.fn(),
    removeEventListener: vi.fn(),
    dispatchEvent: vi.fn(),
  });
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
