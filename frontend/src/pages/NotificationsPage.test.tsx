import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { NotificationsPage } from './NotificationsPage';
import { createTestQueryClient, emptyResponse, jsonResponse, requestUrl } from '../testUtils';

const fetchMock = vi.fn<typeof fetch>();

describe('NotificationsPage', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('keeps the email verification notification visible until the account is verified', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (input, init) => {
      const url = requestUrl(input);

      if (url.pathname === '/api/auth/me') {
        return jsonResponse({
          id: 'user-1',
          email: 'duck@example.com',
          username: 'duckfan',
          bio: '',
          avatarUrl: null,
          bannerUrl: null,
          emailVerified: false,
        });
      }

      if (url.pathname === '/api/notifications') {
        return jsonResponse({
          content: [],
          page: 0,
          size: 50,
          totalElements: 0,
          totalPages: 0,
          last: true,
          unreadCount: 0,
        });
      }

      if (url.pathname === '/api/auth/resend-verification-email' && init?.method === 'POST') {
        return emptyResponse();
      }

      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    renderPage();

    await user.click(await screen.findByRole('button', { name: /Please verify your email address/i }));
    const dialog = screen.getByRole('dialog', { name: 'Verify email address' });

    await user.click(within(dialog).getByRole('button', { name: 'Okay' }));

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/auth/resend-verification-email'),
      expect.objectContaining({ method: 'POST' }),
    );
    expect(screen.queryByText('No notifications yet')).not.toBeInTheDocument();
  });

  test('offers a retry when notifications fail to load', async () => {
    fetchMock.mockImplementation(async (input) =>
      requestUrl(input).pathname === '/api/auth/me' ? jsonResponse(verifiedUser) : jsonResponse({}, 500),
    );

    renderPage();

    expect(await screen.findByRole('button', { name: 'Try again' })).toBeInTheDocument();
    expect(screen.queryByText('No notifications yet')).not.toBeInTheDocument();
  });

  test('opens an unread notification even when marking it as read fails', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (input, init) => {
      if (init?.method === 'PATCH') return jsonResponse({}, 429);
      if (requestUrl(input).pathname === '/api/auth/me') return jsonResponse(verifiedUser);
      return jsonResponse({
        content: [
          {
            id: 'n1',
            notificationType: 'post_liked',
            actor: { id: 'user-2', username: 'rev2', avatarUrl: null },
            postId: 'post-1',
            commentId: null,
            preview: null,
            readAt: null,
            createdAt: '2026-04-25T08:00:00Z',
          },
        ],
        page: 0,
        size: 50,
        totalElements: 1,
        totalPages: 1,
        last: true,
        unreadCount: 1,
      });
    });

    renderPage();
    await user.click(await screen.findByText('rev2 liked your post'));

    expect(await screen.findByText('Post route')).toBeInTheDocument();
  });
});

const verifiedUser = {
  id: 'user-1',
  email: 'duck@example.com',
  username: 'duckfan',
  bio: '',
  avatarUrl: null,
  bannerUrl: null,
  emailVerified: true,
};

function renderPage() {
  const queryClient = createTestQueryClient();

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <Routes>
          <Route path="/" element={<NotificationsPage />} />
          <Route path="/posts/:postId" element={<div>Post route</div>} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
