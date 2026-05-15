import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import App from '../App';

const fetchMock = vi.fn<typeof fetch>();

describe('legal pages and account controls', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('footer links to public legal pages and omits API', async () => {
    mockApi();

    renderAt('/about');

    expect(await screen.findByRole('heading', { name: 'About QuackTrack' })).toBeInTheDocument();
    const footer = screen.getByRole('contentinfo');

    expect(within(footer).getByRole('link', { name: 'About' })).toHaveAttribute('href', '/about');
    expect(within(footer).getByRole('link', { name: 'Terms' })).toHaveAttribute('href', '/terms');
    expect(within(footer).getByRole('link', { name: 'Privacy' })).toHaveAttribute('href', '/privacy');
    expect(within(footer).queryByText('API')).not.toBeInTheDocument();
  });

  test('public legal routes render the expected pages', async () => {
    mockApi();

    renderAt('/privacy');
    expect(await screen.findByRole('heading', { name: 'Privacy Policy' })).toBeInTheDocument();
    expect(screen.getByText('Effective date: May 10, 2026')).toBeInTheDocument();
    expect(screen.getByText(/Account deletion is immediate and does not have a waiting period/)).toBeInTheDocument();
    expect(screen.getAllByText(/qt_csrf/).length).toBeGreaterThan(0);
    expect(screen.getByText(/Cloudflare Workers helps render and cache public SEO\/social preview pages/)).toBeInTheDocument();
    expect(screen.getByText(/Discord provides the optional community\/support channel/)).toBeInTheDocument();
    expect(screen.getByText(/Bunny states that Bunny Fonts does not store personal data or logs/)).toBeInTheDocument();
    expect(screen.queryByText(/Google\s+Fonts/)).not.toBeInTheDocument();

    cleanup();
    fetchMock.mockReset();
    mockApi();

    renderAt('/terms');
    expect(await screen.findByRole('heading', { name: 'Terms of Service' })).toBeInTheDocument();
    expect(screen.getByText('Effective date: May 10, 2026')).toBeInTheDocument();
    expect(screen.getByText(/Account deletion is immediate and does not have a waiting period/)).toBeInTheDocument();
    expect(screen.getByText(/Cloudflare Workers for edge rendering/)).toBeInTheDocument();
    expect(screen.getByText(/Discord as an optional community\/support channel/)).toBeInTheDocument();
    expect(screen.queryByText(/Google\s+Fonts/)).not.toBeInTheDocument();
  });

  test('contact route renders email and Discord support channels', async () => {
    mockApi();

    renderAt('/contact');

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'support@quacktrack.tv' })).toHaveAttribute(
      'href',
      'mailto:support@quacktrack.tv',
    );
    expect(screen.getByRole('link', { name: 'QuackTrack' })).toHaveAttribute(
      'href',
      'https://discord.gg/gtMWWYYV',
    );
  });

  test('signed-out navbar links to the contact page', async () => {
    const user = userEvent.setup();
    mockApi();

    renderAt('/browse');

    await user.click(await screen.findByRole('button', { name: 'Contact us' }));

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
  });

  test('signed-in account menu links to the contact page', async () => {
    const user = userEvent.setup();
    mockApi({ authenticated: true });

    renderAt('/browse');

    await user.click(await screen.findByRole('button', { name: 'DU' }));
    await user.click(screen.getByRole('menuitem', { name: 'Contact us' }));

    expect(await screen.findByRole('heading', { name: 'Contact us' })).toBeInTheDocument();
  });

  test('signup requires age confirmation and terms acceptance before registering', async () => {
    const user = userEvent.setup();
    mockApi();

    renderAt('/signup');

    const form = await screen.findByRole('form', { name: 'Create account' });

    await user.type(await screen.findByLabelText('Email'), 'duck@example.com');
    await user.type(screen.getByLabelText(/Username/), 'Duck Fan');
    await user.type(screen.getByLabelText(/^Password/), 'Password123!');
    await user.type(screen.getByLabelText('Confirm Password'), 'Password123!');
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

  test('signup validates password confirmation client-side', async () => {
    const user = userEvent.setup();
    mockApi();

    renderAt('/signup');

    const form = await screen.findByRole('form', { name: 'Create account' });

    await user.type(await screen.findByLabelText('Email'), 'duck@example.com');
    await user.type(screen.getByLabelText(/Username/), 'Duck Fan');
    await user.type(screen.getByLabelText(/^Password/), 'Password123!');
    await user.type(screen.getByLabelText('Confirm Password'), 'Different123!');
    await user.click(screen.getByLabelText('I confirm I am at least 16 years old.'));
    await user.click(screen.getByLabelText(/I agree to the Terms of Service/));
    await user.click(within(form).getByRole('button', { name: 'Sign up' }));

    expect(await screen.findByText('Passwords do not match.')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input]) => requestUrl(input).pathname === '/api/auth/register')).toBe(false);
  });

  test('account settings requires a password before deleting the account', async () => {
    const user = userEvent.setup();
    mockApi({ authenticated: true });

    renderAt('/settings/account');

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

    renderAt('/settings/account');

    expect(await screen.findByRole('heading', { name: 'Discover movies and TV' })).toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Account settings' })).not.toBeInTheDocument();
  });
});

function renderAt(route: string) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={[route]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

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

function requestUrl(input: RequestInfo | URL) {
  const requestUrl =
    typeof input === 'string'
      ? input
      : input instanceof URL
        ? input.toString()
        : input.url;
  return new URL(requestUrl, 'http://localhost');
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

function emptyResponse() {
  return Promise.resolve(new Response(null, { status: 204 }));
}
