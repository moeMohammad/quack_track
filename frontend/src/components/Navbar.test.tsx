import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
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
});
