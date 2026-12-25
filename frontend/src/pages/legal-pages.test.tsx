import { cleanup, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { renderApp } from '../renderApp';
import { emptyResponse, jsonResponse, requestUrl } from '../testUtils';

const fetchMock = vi.fn<typeof fetch>();

describe('legal pages and account controls', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('footer links to public legal pages', async () => {
    mockApi();

    renderApp('/about');

    expect(await screen.findByRole('heading', { name: 'About QuackTrack' })).toBeInTheDocument();
    const footer = screen.getByRole('contentinfo');

    expect(within(footer).getByRole('link', { name: 'About' })).toHaveAttribute('href', '/about');
    expect(within(footer).getByRole('link', { name: 'Terms' })).toHaveAttribute('href', '/terms');
    expect(within(footer).getByRole('link', { name: 'Privacy' })).toHaveAttribute('href', '/privacy');
  });

  test('public legal routes render the expected pages', async () => {
    mockApi();

    renderApp('/privacy');
    expect(await screen.findByRole('heading', { name: 'Privacy Policy' })).toBeInTheDocument();
    expect(screen.getByText('Effective date: December 25, 2026')).toBeInTheDocument();
    expect(screen.getByText(/Account deletion is immediate and does not have a waiting period/)).toBeInTheDocument();
    expect(screen.getAllByText(/qt_csrf/).length).toBeGreaterThan(0);
    expect(screen.getByText(/Cloudflare Workers helps render and cache public SEO\/social preview pages/)).toBeInTheDocument();
    expect(screen.getByText(/Discord provides the optional community\/support channel/)).toBeInTheDocument();
    expect(screen.getByText(/Bunny states that Bunny Fonts does not store personal data or logs/)).toBeInTheDocument();

    cleanup();
    fetchMock.mockReset();
    mockApi();

    renderApp('/terms');
    expect(await screen.findByRole('heading', { name: 'Terms of Service' })).toBeInTheDocument();
    expect(screen.getByText('Effective date: December 25, 2026')).toBeInTheDocument();
    expect(screen.getByText(/Account deletion is immediate and does not have a waiting period/)).toBeInTheDocument();
    expect(screen.getByText(/Cloudflare Workers for edge rendering/)).toBeInTheDocument();
    expect(screen.getByText(/Discord as an optional community\/support channel/)).toBeInTheDocument();
  });

  test('contact route renders email and Discord support channels', async () => {
    mockApi();

    renderApp('/contact');

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'support@quacktrack.tv' })).toHaveAttribute(
      'href',
      'mailto:support@quacktrack.tv',
    );
    const quackTrackLinks = screen.getAllByRole('link', { name: 'QuackTrack' });
    expect(
      quackTrackLinks.some((link) => link.getAttribute('href') === 'https://discord.gg/gtMWWYYV'),
    ).toBe(true);
  });

  test('signed-out navbar links to the contact page', async () => {
    const user = userEvent.setup();
    mockApi();

    renderApp('/browse');

    await user.click(await screen.findByRole('link', { name: 'Contact us' }));

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
  });

  test('signed-in account menu links to the contact page', async () => {
    const user = userEvent.setup();
    mockApi({ authenticated: true });

    renderApp('/browse');

    await user.click(await screen.findByRole('button', { name: 'DU' }));
    await user.click(screen.getByRole('menuitem', { name: 'Contact us' }));

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
  });

  test('signup requires age confirmation and terms acceptance before registering', async () => {
    const user = userEvent.setup();
    mockApi();

    renderApp('/signup');

    const form = await screen.findByRole('form', { name: 'Create account' });

    await user.type(await screen.findByLabelText('Email'), 'duck@example.com');
    await user.type(screen.getByLabelText(/Username/), 'Duck Fan');
    await user.type(screen.getByLabelText(/Password/), 'Password123!');
    await user.click(within(form).getByRole('button', { name: 'Sign up' }));

    expect(fetchMock.mock.calls.some(([input]) => requestUrl(input).pathname === '/api/auth/register')).toBe(false);

    await user.click(screen.getByLabelText('I confirm I am at least 16 years old.'));
    await user.click(screen.getByLabelText(/I agree to the Terms of Service/));
    await user.click(within(form).getByRole('button', { name: 'Sign up' }));

    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input, init]) => (
        requestUrl(input).pathname === '/api/auth/register' && init?.method === 'POST'
      ));
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toMatchObject({
        email: 'duck@example.com',
        username: 'Duck Fan',
        password: 'Password123!',
        ageConfirmed: true,
        acceptedTerms: true,
      });
    });
  });

  test('account settings requires a password before deleting the account', async () => {
    const user = userEvent.setup();
    mockApi({ authenticated: true });

    renderApp('/settings/account');

    expect(await screen.findByRole('heading', { name: 'Account settings' })).toBeInTheDocument();
    expect(screen.getByText(/Deletion starts immediately and does not have a waiting period/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Delete account' }));

    expect(screen.getByText('Enter your current password to delete your account.')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input, init]) => (
      requestUrl(input).pathname === '/api/auth/me' && init?.method === 'DELETE'
    ))).toBe(false);

    await user.type(screen.getByLabelText('Current password'), 'Password123!');
    await user.click(screen.getByRole('button', { name: 'Delete account' }));

    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input, init]) => (
        requestUrl(input).pathname === '/api/auth/me' && init?.method === 'DELETE'
      ));
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ password: 'Password123!' });
    });

    expect(await screen.findByRole('heading', { name: 'Discover movies and TV' })).toBeInTheDocument();
  });

  test('account settings requires authentication', async () => {
    mockApi();

    renderApp('/settings/account');

    expect(await screen.findByRole('heading', { name: 'Discover movies and TV' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Account settings' })).not.toBeInTheDocument();
  });
});

function mockApi(options: { authenticated?: boolean } = {}) {
  fetchMock.mockImplementation(async (input, init) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me' && init?.method === 'DELETE') {
      return emptyResponse();
    }

    if (url.pathname === '/api/auth/me') {
      if (!options.authenticated) {
        return jsonResponse({}, 401);
      }
      return jsonResponse({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'Duck Fan',
        bio: '',
        avatarUrl: null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/auth/register' && init?.method === 'POST') {
      return jsonResponse({
        id: 'user-1',
        email: 'duck@example.com',
        username: 'Duck Fan',
        bio: '',
        avatarUrl: null,
        bannerUrl: null,
      });
    }

    if (url.pathname === '/api/media/trending' || url.pathname === '/api/media/discover') {
      return jsonResponse({
        content: [],
        page: 0,
        size: 0,
        totalElements: 0,
        totalPages: 0,
        last: true,
      });
    }

    if (url.pathname === '/api/recommendations/browse') {
      return jsonResponse({
        recommendedForYou: [],
        peopleYouFollowWatched: [],
      });
    }

    throw new Error(`Unhandled request: ${url.pathname}${url.search}`);
  });
}
