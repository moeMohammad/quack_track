/// <reference types="node" />

import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { readFileSync } from 'node:fs';
import { MemoryRouter, useLocation, useNavigate } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { Navbar } from './Navbar';
import { createTestQueryClient, requestUrl } from '../testUtils';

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
    mockSignedInNavbarApi({ avatarUrl: 'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp' });

    renderNavbar();

    expect(await screen.findByAltText('duckfan')).toHaveAttribute(
      'src',
      'https://cdn.quacktrack.test/users/user-1/profile/avatar.webp',
    );
  });

  test('opens recent notifications and marks one read on click', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi({}, [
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
    ]);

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
    mockSignedInNavbarApi({ emailVerified: false });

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
      /@media \(max-width: 640px\)[\s\S]*\.navbar-theme-toggle-signed-out\s*\{[^}]*display:\s*none;/,
    );
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-header-auth\.navbar-phone-signup\s*\{[^}]*display:\s*inline-flex;/,
    );

    await user.click(signUpButton);

    expect(onToggleTheme).not.toHaveBeenCalled();
  });

  test('opens search results from the keyboard and clears the search on the way back', async () => {
    const user = userEvent.setup();
    mockSearchApi();
    renderNavbar();
    const input = screen.getByPlaceholderText('Search shows and movies…');

    await user.type(input, 'batman');
    expect(screen.getByText('Searching TMDB…')).toBeInTheDocument();
    expect(screen.queryByText('No results yet.')).not.toBeInTheDocument();
    (await screen.findByRole('button', { name: /Batman/ })).focus();
    await user.keyboard('{Enter}');
    expect(await screen.findByText('route /movie/268-batman')).toBeInTheDocument();

    await user.type(input, 'batman{Enter}');
    expect(await screen.findByText('route /search?q=batman')).toBeInTheDocument();

    await user.click(screen.getByText('route /search?q=batman'));
    expect(input).toHaveValue('');
  });

  test('closes the search dropdown on Escape and on outside clicks', async () => {
    const user = userEvent.setup();
    mockSearchApi();
    renderNavbar();
    const input = screen.getByPlaceholderText('Search shows and movies…');

    await user.type(input, 'batman');
    await screen.findByRole('button', { name: /Batman/ });
    await user.keyboard('{Escape}');
    expect(screen.queryByRole('button', { name: /Batman/ })).not.toBeInTheDocument();

    await user.type(input, 's');
    await screen.findByRole('button', { name: /Batman/ });
    await user.click(document.body);
    expect(screen.queryByRole('button', { name: /Batman/ })).not.toBeInTheDocument();
  });

  test('stays signed in and says so when logging out fails', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi();
    const respond = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) =>
      requestUrl(input).pathname === '/api/auth/logout'
        ? Response.json({ message: 'nope' }, { status: 500 })
        : respond(input, init),
    );
    renderNavbar();

    await user.click(await screen.findByText('DU'));
    await user.click(screen.getByRole('menuitem', { name: 'Log out' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Could not log out');
    expect(screen.getByRole('menuitem', { name: 'Log out' })).toBeInTheDocument();
  });

  test('offers a retry when notifications fail to load', async () => {
    const user = userEvent.setup();
    mockSignedInNavbarApi();
    const respond = fetchMock.getMockImplementation()!;
    fetchMock.mockImplementation(async (input, init) =>
      requestUrl(input).pathname === '/api/notifications'
        ? Response.json({ message: 'nope' }, { status: 500 })
        : respond(input, init),
    );
    renderNavbar();

    await user.click(await screen.findByRole('button', { name: 'Notifications' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Could not load notifications.');
    expect(screen.queryByText('No notifications yet')).not.toBeInTheDocument();
  });

  test('keeps focus outline on the search shell instead of the inner input', () => {
    expect(indexCss).toMatch(/\.navbar-search-input:focus-visible\s*\{[^}]*outline:\s*none;/);
  });

  test('keeps phone navigation and search discoverable in the top bar', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-search-header\s*\{[^}]*display:\s*block;[^}]*flex-basis:\s*100%;/,
    );
    expect(indexCss).not.toMatch(/\.navbar-brand span:last-child\s*\{[^}]*display:\s*none;/);
  });

  test('restores the navigation links for desktop pointers at tablet widths', () => {
    expect(indexCss).toMatch(
      /@media \(max-width: 1024px\) and \(hover: hover\) and \(pointer: fine\)[\s\S]*\.navbar-links\s*\{[^}]*display:\s*flex;/,
    );
  });

  test('uses a full-screen phone drawer without pushing drawer links to the bottom', () => {
    expect(indexCss).toMatch(/\.navbar-drawer-search\s*\{[^}]*flex:\s*0 0 auto;/);
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.navbar-drawer\s*\{[^}]*inset:\s*0;[^}]*width:\s*100vw;[^}]*border-right:\s*none;/,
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
      /@media \(max-width: 640px\)[\s\S]*\.navbar-menu-button\s*\{[^}]*background:\s*transparent;[^}]*border-color:\s*transparent;/,
    );
  });

  test('keeps the verification dialog constrained on phone screens', () => {
    expect(indexCss).toMatch(/\.verification-dialog\s*\{[^}]*max-width:\s*min\(420px,\s*calc\(100vw - 32px\)\);/);
    expect(indexCss).toMatch(
      /@media \(max-width: 640px\)[\s\S]*\.verification-dialog\s*\{[^}]*max-width:\s*calc\(100vw - 24px\);/,
    );
  });
});

function renderNavbar({
  onToggleTheme = () => {},
}: {
  onToggleTheme?: React.ComponentProps<typeof Navbar>['onToggleTheme'];
} = {}) {
  const queryClient = createTestQueryClient();

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <Navbar current="home" theme="dark" onToggleTheme={onToggleTheme} />
        <CurrentRoute />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function CurrentRoute() {
  const { pathname, search } = useLocation();
  const navigate = useNavigate();
  return (
    <button type="button" onClick={() => navigate(-1)}>
      route {pathname}
      {search}
    </button>
  );
}

function mockSearchApi() {
  fetchMock.mockImplementation(async (input) => {
    const url = requestUrl(input);
    if (url.pathname === '/api/auth/me') return Response.json({}, { status: 401 });
    return Response.json({
      content: [{ resultType: 'media', id: 268, mediaType: 'movie', title: 'Batman', posterPath: null }],
      page: 1,
      totalPages: 1,
      totalElements: 1,
    });
  });
}

function mockSignedInNavbarApi(
  user: { role?: string; avatarUrl?: string; emailVerified?: boolean } = {},
  notifications: unknown[] = [],
) {
  fetchMock.mockImplementation(async (input) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return Response.json({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'duckfan',
        role: 'user',
        bio: '',
        avatarUrl: null,
        bannerUrl: null,
        ...user,
      });
    }

    if (url.pathname === '/api/notifications/unread-count') {
      return Response.json({ unreadCount: notifications.length });
    }

    if (url.pathname === '/api/notifications') {
      return Response.json({
        content: notifications,
        page: 0,
        size: 5,
        totalElements: notifications.length,
        totalPages: notifications.length ? 1 : 0,
        last: true,
        unreadCount: notifications.length,
      });
    }

    return Response.json({ content: [] });
  });
}

function mockSignedOutNavbarApi() {
  fetchMock.mockImplementation(async (input) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return Response.json({}, { status: 401 });
    }

    return Response.json({ content: [] });
  });
}
