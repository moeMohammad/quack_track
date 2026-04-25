import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Navbar } from './Navbar';

const fetchMock = vi.fn<typeof fetch>();

describe('Navbar', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('renders the signed-in user avatar image when available', async () => {
    fetchMock.mockImplementation(async (input) => {
      const requestUrl =
        typeof input === 'string'
          ? input
          : input instanceof URL
            ? input.toString()
            : input.url;
      const url = new URL(requestUrl, 'http://localhost');

      if (url.pathname === '/api/auth/me') {
        return new Response(
          JSON.stringify({
            id: 'user-1',
            email: 'duck@example.com',
            username: 'duckfan',
            bio: '',
            avatarUrl: 'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp',
            bannerUrl: null,
          }),
          {
            headers: {
              'Content-Type': 'application/json',
            },
          },
        );
      }

      if (url.pathname === '/api/notifications') {
        return new Response(
          JSON.stringify({
            content: [],
            page: 0,
            size: 5,
            totalElements: 0,
            totalPages: 0,
            last: true,
            unreadCount: 0,
          }),
          {
            headers: {
              'Content-Type': 'application/json',
            },
          },
        );
      }

      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    const queryClient = new QueryClient({
      defaultOptions: {
        queries: { retry: false },
      },
    });

    render(
      <QueryClientProvider client={queryClient}>
        <MemoryRouter>
          <Navbar current="home" onNav={() => {}} theme="dark" onToggleTheme={() => {}} />
        </MemoryRouter>
      </QueryClientProvider>,
    );

    expect(await screen.findByAltText('duckfan')).toHaveAttribute(
      'src',
      'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp',
    );
  });

  test('opens recent notifications and marks one read on click', async () => {
    const user = userEvent.setup();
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
          avatarUrl: null,
          bannerUrl: null,
        });
      }

      if (url.pathname === '/api/notifications') {
        return jsonResponse({
          content: [
            {
              id: 'notification-1',
              notificationType: 'comment_replied',
              actor: { id: 'user-2', username: 'rev2', avatarUrl: null },
              postId: 'post-1',
              commentId: 'comment-1',
              preview: '**I agree** with ||this||',
              readAt: null,
              createdAt: '2026-04-25T08:00:00Z',
            },
          ],
          page: 0,
          size: 5,
          totalElements: 1,
          totalPages: 1,
          last: true,
          unreadCount: 1,
        });
      }

      if (url.pathname === '/api/notifications/notification-1/read' && init?.method === 'PATCH') {
        return new Response(null, { status: 204 });
      }

      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Notifications' }));
    expect(await screen.findByText('rev2 replied to your comment')).toBeInTheDocument();
    expect(screen.getByText('I agree', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'this' })).toBeInTheDocument();
    expect(screen.queryByText('**I agree** with ||this||')).not.toBeInTheDocument();

    await user.click(screen.getByText('rev2 replied to your comment'));

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/notifications/notification-1/read'),
      expect.objectContaining({ method: 'PATCH' }),
    );
  });
});

function renderNavbar() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <Navbar current="home" onNav={() => {}} theme="dark" onToggleTheme={() => {}} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json',
    },
  });
}
