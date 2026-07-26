/// <reference types="node" />

import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Navbar } from './Navbar';

const indexCss = readFileSync('src/index.css', 'utf8');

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

      if (url.pathname === '/api/notifications/unread-count') {
        return new Response(JSON.stringify({ unreadCount: 0 }), {
          headers: {
            'Content-Type': 'application/json',
          },
        });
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
          <Navbar current="home" theme="dark" onToggleTheme={() => {}} />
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

      if (url.pathname === '/api/notifications/unread-count') {
        return jsonResponse({ unreadCount: 1 });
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

  test('shows a persistent email verification notification and resends from the dialog', async () => {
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
          emailVerified: false,
        });
      }

      if (url.pathname === '/api/notifications/unread-count') {
        return jsonResponse({ unreadCount: 0 });
      }

      if (url.pathname === '/api/notifications') {
        return jsonResponse({
          content: [],
          page: 0,
          size: 5,
          totalElements: 0,
          totalPages: 0,
          last: true,
          unreadCount: 0,
        });
      }

      if (url.pathname === '/api/auth/resend-verification-email' && init?.method === 'POST') {
        return new Response(null, { status: 204 });
      }

      throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
    });

    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Notifications' }));
    await user.click(await screen.findByRole('menuitem', { name: /Please verify your email address/i }));

    const dialog = screen.getByRole('dialog', { name: 'Verify email address' });
    expect(within(dialog).getByText(/duck@example\.com/)).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Okay' }));

    expect(fetchMock).toHaveBeenCalledWith(
      expect.stringContaining('/api/auth/resend-verification-email'),
      expect.objectContaining({ method: 'POST' }),
    );
  });

  test('opens the mobile navigation drawer and closes it after route navigation', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi();

    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Open navigation' }));
    const drawer = screen.getByRole('dialog', { name: 'Navigation' });

    const profileLink = within(drawer).getByRole('link', { name: 'Profile' });
    expect(profileLink).toHaveAttribute('href', '/profile');
    await user.click(profileLink);

    expect(screen.queryByRole('dialog', { name: 'Navigation' })).not.toBeInTheDocument();
  });

  test('shows the admin dashboard account menu item only for admins and owners', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi({ role: 'admin' });

    const first = renderNavbar();

    await user.click(await screen.findByText('DU'));
    expect(await screen.findByRole('menuitem', { name: 'Admin dashboard' })).toBeInTheDocument();
    first.unmount();

    fetchMock.mockReset();
    mockSignedInNavbarApi({ role: 'moderator' });

    renderNavbar();

    await user.click(await screen.findByText('DU'));
    expect(screen.queryByRole('menuitem', { name: 'Admin dashboard' })).not.toBeInTheDocument();
  });

  test('closes the mobile navigation drawer with Escape', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi();

    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Open navigation' }));
    expect(screen.getByRole('dialog', { name: 'Navigation' })).toBeInTheDocument();

    await user.keyboard('{Escape}');

    expect(screen.queryByRole('dialog', { name: 'Navigation' })).not.toBeInTheDocument();
  });

  test('shows signed-out actions in the mobile navigation drawer', async () => {
    const user = userEvent.setup();
    mockSignedOutNavbarApi();

    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Open navigation' }));
    const drawer = screen.getByRole('dialog', { name: 'Navigation' });

    const loginLink = within(drawer).getByRole('link', { name: 'Log in' });
    expect(loginLink).toHaveAttribute('href', '/login');
    await user.click(loginLink);

    expect(screen.queryByRole('dialog', { name: 'Navigation' })).not.toBeInTheDocument();
  });

  test('replaces the signed-out phone theme action with the header Sign up action', async () => {
    const user = userEvent.setup();
    const onToggleTheme = vi.fn();
    mockSignedOutNavbarApi();

    renderNavbar({ onToggleTheme });

    const signUpButton = await screen.findByRole('link', { name: 'Sign up' });
    expect(signUpButton).toHaveClass('navbar-phone-signup');
    expect(signUpButton).toHaveAttribute('href', '/signup');
    expect(screen.getByRole('button', { name: 'Toggle color scheme' })).toHaveClass(
      'navbar-theme-toggle-signed-out',
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-theme-toggle-signed-out\s*\{[\s\S]*display:\s*none;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-header-auth\.navbar-phone-signup\s*\{[\s\S]*display:\s*inline-flex;/,
    );

    await user.click(signUpButton);

    expect(onToggleTheme).not.toHaveBeenCalled();
  });

  test('keeps focus outline on the search shell instead of the inner input', () => {
    expect(indexCss).toMatch(/\.navbar-search-input:focus-visible\s*\{[^}]*outline:\s*none;/);
  });

  test('keeps phone navigation and search discoverable in the top bar', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-search-header\s*\{[\s\S]*display:\s*block;[\s\S]*flex-basis:\s*100%;/,
    );
    expect(indexCss).not.toMatch(/\.navbar-brand span:last-child\s*\{[^}]*display:\s*none;/);
  });

  test('keeps tablet navigation in the hamburger while restoring desktop pointer navigation', () => {
    expect(indexCss).toMatch(
      /\.btn\.navbar-menu-button\s*\{[\s\S]*display:\s*none;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 1024px\)[\s\S]*\.navbar-menu-button\s*\{[\s\S]*display:\s*inline-flex;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 1024px\) and \(hover: hover\) and \(pointer: fine\)[\s\S]*\.navbar-menu-button\s*\{[\s\S]*display:\s*none;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 1024px\) and \(hover: hover\) and \(pointer: fine\)[\s\S]*\.navbar-links\s*\{[\s\S]*display:\s*flex;/,
    );
  });

  test('uses a full-screen phone drawer without pushing drawer links to the bottom', () => {
    expect(indexCss).toMatch(/\.navbar-drawer-search\s*\{[^}]*flex:\s*0 0 auto;/);
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-drawer\s*\{[\s\S]*inset:\s*0;[\s\S]*width:\s*100vw;[\s\S]*border-right:\s*none;/,
    );
  });

  test('renders the mobile navigation trigger as three hamburger lines', async () => {
    mockSignedInNavbarApi();

    renderNavbar();

    const menuButton = await screen.findByRole('button', { name: 'Open navigation' });
    expect(menuButton.querySelectorAll('.navbar-menu-line')).toHaveLength(3);
    expect(indexCss).toMatch(/\.navbar-menu-lines\s*\{[^}]*width:\s*18px;/);
    expect(indexCss).toMatch(/\.navbar-menu-line\s*\{[^}]*width:\s*18px;[^}]*height:\s*2px;[^}]*background:\s*currentColor;/);
  });

  test('keeps the phone hamburger button transparent', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-menu-button\s*\{[\s\S]*background:\s*transparent;[\s\S]*border-color:\s*transparent;/,
    );
  });

  test('keeps the verification dialog constrained on phone screens', () => {
    expect(indexCss).toMatch(/\.verification-dialog\s*\{[\s\S]*max-width:\s*min\(420px,\s*calc\(100vw - 32px\)\);/);
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.verification-dialog\s*\{[\s\S]*max-width:\s*calc\(100vw - 24px\);/,
    );
  });
});

function renderNavbar({
  current = 'home',
  onToggleTheme = () => {},
}: {
  current?: React.ComponentProps<typeof Navbar>['current'];
  onToggleTheme?: React.ComponentProps<typeof Navbar>['onToggleTheme'];
} = {}) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <Navbar current={current} theme="dark" onToggleTheme={onToggleTheme} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockSignedInNavbarApi(options: { role?: string } = {}) {
  fetchMock.mockImplementation(async (input) => {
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
        role: options.role ?? 'user',
        bio: '',
        avatarUrl: null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/notifications/unread-count') {
      return jsonResponse({ unreadCount: 0 });
    }

    if (url.pathname === '/api/notifications') {
      return jsonResponse({
        content: [],
        page: 0,
        size: 5,
        totalElements: 0,
        totalPages: 0,
        last: true,
        unreadCount: 0,
      });
    }

    return jsonResponse({ content: [] });
  });
}

function mockSignedOutNavbarApi() {
  fetchMock.mockImplementation(async (input) => {
    const requestUrl =
      typeof input === 'string'
        ? input
        : input instanceof URL
          ? input.toString()
          : input.url;
    const url = new URL(requestUrl, 'http://localhost');

    if (url.pathname === '/api/auth/me') {
      return jsonResponse({}, 401);
    }

    return jsonResponse({ content: [] });
  });
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      'Content-Type': 'application/json',
    },
  });
}
