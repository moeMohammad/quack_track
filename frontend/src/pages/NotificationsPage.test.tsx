import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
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
});

function renderPage() {
  const queryClient = createTestQueryClient();

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <NotificationsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}
