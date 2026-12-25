import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { renderApp } from '../renderApp';
import { emptyResponse, jsonResponse, requestUrl } from '../testUtils';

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

    renderApp('/login');

    const link = await screen.findByRole('link', { name: 'Forgot Password?' });
    expect(link).toHaveAttribute('href', '/forgot-password');
  });

  test('forgot password form posts a registered email and shows success', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderApp('/forgot-password');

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

  test('forgot password form shows why the request was refused', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderApp('/forgot-password');

    await user.type(await screen.findByLabelText('Email'), 'limited@example.com');
    await user.click(screen.getByRole('button', { name: 'Send reset link' }));

    expect(await screen.findByText('Too many requests. Please try again later.')).toBeInTheDocument();
  });

  test('reset password form validates password mismatch client-side', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderApp('/reset-password?token=abc123');

    await user.type(await screen.findByLabelText('New Password'), 'NewPassword123!');
    await user.type(screen.getByLabelText('Confirm Password'), 'OtherPassword123!');
    await user.click(screen.getByRole('button', { name: 'Reset password' }));

    expect(await screen.findByText('Passwords do not match.')).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([input]) => requestUrl(input).pathname === '/api/auth/reset-password')).toBe(false);
  });

  test.each([
    ['/reset-password?token=abc123', 'New Password', 'Reset password'],
    ['/signup', 'Password', 'Sign up'],
  ])('%s checks the full password rule before sending it', async (route, passwordLabel, submitLabel) => {
    const user = userEvent.setup();
    mockAuthApi();
    renderApp(route);

    await user.type(await screen.findByLabelText(new RegExp(`^${passwordLabel}`)), 'duckduckgo');
    for (const [label, value] of [['Email', 'duck@example.com'], ['Username', 'duckfan'], ['Confirm Password', 'duckduckgo']]) {
      const field = screen.queryByLabelText(new RegExp(`^${label}`));
      if (field) await user.type(field, value);
    }
    await user.click(screen.getByRole('button', { name: submitLabel }));

    expect(await screen.findByText(/^Password must be 8-120 characters with uppercase/)).toBeInTheDocument();
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false);
  });

  test('successful password reset redirects to login success state', async () => {
    const user = userEvent.setup();
    mockAuthApi();

    renderApp('/reset-password?token=abc123');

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

function mockAuthApi() {
  fetchMock.mockImplementation(async (input, init) => {
    const url = requestUrl(input);

    if (url.pathname === '/api/auth/me') {
      return jsonResponse({}, 401);
    }

    if (url.pathname === '/api/auth/forgot-password' && init?.method === 'POST') {
      const body = JSON.parse(String(init.body)) as { email: string };
      if (body.email === 'limited@example.com') {
        return jsonResponse(
          {
            status: 429,
            error: 'Too Many Requests',
            message: 'Too many requests. Please try again later.',
            timestamp: '2026-04-25T00:00:00Z',
          },
          429,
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
