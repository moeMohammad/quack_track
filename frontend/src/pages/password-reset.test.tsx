import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import App from '../App';

const fetchMock = vi.fn<typeof fetch>();

describe('password reset flow', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('login page links to the forgot password page', async () => {
    mockAuthApi();

    renderAt('/login');

    const link = await screen.findByRole('link', { name: 'Forgot Password?' });
    expect(link).toHaveAttribute('href', '/forgot-password');
  });

  test('forgot password form posts a registered email and shows success', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderAt('/forgot-password');

    await user.type(await screen.findByLabelText('Email'), 'duck@example.com');
    await user.click(screen.getByRole('button', { name: 'Send reset link' }));

    expect(await screen.findByText('Check your email for a password reset link.')).toBeInTheDocument();
    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input);
        return url.pathname === '/api/auth/forgot-password' && init?.method === 'POST';
      });
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({ email: 'duck@example.com' });
    });
  });

  test('forgot password form shows not found for an unregistered email', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderAt('/forgot-password');

    await user.type(await screen.findByLabelText('Email'), 'missing@example.com');
    await user.click(screen.getByRole('button', { name: 'Send reset link' }));

    expect(await screen.findByText('Email not found')).toBeInTheDocument();
  });

  test('reset password form validates password mismatch client-side', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderAt('/reset-password?token=abc123');

    await user.type(await screen.findByLabelText('New Password'), 'NewPassword123!');
    await user.type(screen.getByLabelText('Confirm Password'), 'OtherPassword123!');
    await user.click(screen.getByRole('button', { name: 'Reset password' }));

    expect(await screen.findByText('Passwords do not match.')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input]) => requestUrl(input).pathname === '/api/auth/reset-password')).toBe(false);
  });

  test('successful password reset redirects to login success state', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderAt('/reset-password?token=abc123');

    await user.type(await screen.findByLabelText('New Password'), 'NewPassword123!');
    await user.type(screen.getByLabelText('Confirm Password'), 'NewPassword123!');
    await user.click(screen.getByRole('button', { name: 'Reset password' }));

    expect(await screen.findByText('Password reset. You can log in with your new password.')).toBeInTheDocument();
    await waitFor(() => {
      const call = fetchMock.mock.calls.find(([input, init]) => {
        const url = requestUrl(input);
        return url.pathname === '/api/auth/reset-password' && init?.method === 'POST';
      });
      expect(call).toBeTruthy();
      expect(JSON.parse(String(call?.[1]?.body))).toEqual({
        token: 'abc123',
        newPassword: 'NewPassword123!',
        confirmPassword: 'NewPassword123!',
      });
    });
  });
});

function renderAt(route: string) {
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
      <MemoryRouter initialEntries={[route]}>
        <App />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

function mockAuthApi() {
  fetchMock.mockImplementation(async (input, init) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return jsonResponse({}, 401);
    }

    if (url.pathname === '/api/auth/forgot-password' && init?.method === 'POST') {
      const body = JSON.parse(String(init.body)) as { email: string };
      if (body.email === 'missing@example.com') {
        return jsonResponse(
          {
            status: 404,
            error: 'Not Found',
            message: 'Email not found',
            timestamp: '2026-04-25T00:00:00Z',
          },
          404,
        );
      }
      return emptyResponse();
    }

    if (url.pathname === '/api/auth/reset-password' && init?.method === 'POST') {
      return emptyResponse();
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
