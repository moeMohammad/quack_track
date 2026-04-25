import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { HomePage } from './HomePage';

const fetchMock = vi.fn<typeof fetch>();

describe('HomePage status composer', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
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

function mockHomeApi(options: { failPostMessage?: string; avatarUrl?: string | null } = {}) {
  let feedItems: Array<{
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
  }> = [];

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

    if (url.pathname === '/api/library/airing-soon') {
      return jsonResponse([]);
    }

    if (url.pathname === '/api/users/duckfan/library' && url.searchParams.get('status') === 'watching') {
      return jsonResponse([]);
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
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
