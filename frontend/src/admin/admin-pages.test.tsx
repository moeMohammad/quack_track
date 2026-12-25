import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { createTestQueryClient, emptyResponse, jsonResponse, requestUrl } from '../testUtils';
import { AdminAnnouncementsPage } from './AdminAnnouncementsPage';
import { AdminAuditPage } from './AdminAuditPage';
import { AdminReportsPage } from './AdminReportsPage';
import { AdminUsersPage } from './AdminUsersPage';

const fetchMock = vi.fn<typeof fetch>();

describe('admin pages', () => {
  beforeEach(() => {
    vi.stubGlobal('fetch', fetchMock);
  });

  afterEach(() => {
    fetchMock.mockReset();
  });

  test('requires a date for a custom suspension', async () => {
    const user = userEvent.setup();
    mockUsers();
    renderPage(<AdminUsersPage />);
    await lookUp(user, 'alice');

    const form = (await screen.findByRole('button', { name: 'Suspend' })).closest('form')!;
    await user.selectOptions(within(form).getByRole('combobox'), 'custom');
    await user.type(within(form).getByPlaceholderText('Reason'), 'spam');
    await user.click(within(form).getByRole('button', { name: 'Suspend' }));

    expect(form).toBeInvalid();
    expect(fetchMock.mock.calls.some(([, init]) => init?.method === 'POST')).toBe(false);
  });

  test('reports a missing account only for a 404', async () => {
    const user = userEvent.setup();
    mockUsers();
    renderPage(<AdminUsersPage />);

    await lookUp(user, 'nobody');
    expect(await screen.findByText('No exact account match.')).toBeInTheDocument();

    await lookUp(user, 'broken');
    expect(await screen.findByText(/Unexpected server error/)).toBeInTheDocument();
    expect(screen.queryByText('No exact account match.')).not.toBeInTheDocument();
  });

  test('starts with an empty reason when the selected user changes', async () => {
    const user = userEvent.setup();
    mockUsers();
    renderPage(<AdminUsersPage />);

    await lookUp(user, 'alice');
    await screen.findByRole('heading', { name: 'alice' });
    await lookUp(user, 'bob');
    await screen.findByRole('heading', { name: 'bob' });
    await user.type(screen.getAllByPlaceholderText('Reason')[2], 'reason for bob');
    await lookUp(user, 'alice');

    await screen.findByRole('heading', { name: 'alice' });
    expect(screen.queryByDisplayValue('reason for bob')).not.toBeInTheDocument();
  });

  test('pages through reports and calls only the open queue open', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (input) => {
      const page = Number(requestUrl(input).searchParams.get('page'));
      return jsonResponse({
        content: [reportGroup(`target-${page}`)],
        page,
        size: 20,
        totalElements: 21,
        totalPages: 2,
        last: page === 1,
      });
    });
    renderPage(<AdminReportsPage />);

    expect(await screen.findByText(/^3 open reports ·/)).toBeInTheDocument();
    expect(screen.getByText('21 reported targets')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Next' }));
    expect(await screen.findByText('target-1')).toBeInTheDocument();

    await user.selectOptions(screen.getByLabelText('Status'), 'dismissed');
    expect(await screen.findByText(/^3 reports ·/)).toBeInTheDocument();
    expect(screen.getByText('Page 1 of 2')).toBeInTheDocument();
  });

  test('sends one audit request for a typed filter', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async () =>
      jsonResponse({ content: [], page: 0, size: 25, totalElements: 0, totalPages: 0, last: true }),
    );
    renderPage(<AdminAuditPage />);

    await user.type(await screen.findByPlaceholderText('ban_user'), 'ban_user');

    const requested = () => fetchMock.mock.calls.map(([input]) => requestUrl(input).searchParams.get('actionType'));
    await waitFor(() => expect(requested()).toContain('ban_user'));
    expect(requested()).not.toContain('ban_us');
  });

  test('shows why unpublishing an announcement failed', async () => {
    const user = userEvent.setup();
    fetchMock.mockImplementation(async (_input, init) =>
      init?.method === 'POST'
        ? jsonResponse({ message: 'Too many requests' }, 429)
        : jsonResponse([{ id: 'a1', title: 'Wrong banner', body: 'Oops', placements: ['home'], status: 'published' }]),
    );
    renderPage(<AdminAnnouncementsPage />);

    await user.click(await screen.findByRole('button', { name: 'Unpublish' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Too many requests');
  });
});

function renderPage(page: ReactNode) {
  return render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter>{page}</MemoryRouter>
    </QueryClientProvider>,
  );
}

async function lookUp(user: ReturnType<typeof userEvent.setup>, identifier: string) {
  const input = screen.getByPlaceholderText('Exact username or email');
  await user.clear(input);
  await user.type(input, identifier);
  await user.click(screen.getByRole('button', { name: 'Search' }));
}

function mockUsers() {
  fetchMock.mockImplementation(async (input, init) => {
    if (init?.method === 'POST') return emptyResponse();
    const identifier = requestUrl(input).searchParams.get('identifier');
    if (identifier === 'nobody') return jsonResponse({ message: 'User not found' }, 404);
    if (identifier === 'broken') return jsonResponse({ message: 'Unexpected server error' }, 500);
    return jsonResponse({
      id: `id-${identifier}`,
      username: identifier,
      email: `${identifier}@example.com`,
      role: 'user',
      accountStatus: 'active',
      emailVerified: true,
      createdAt: '2026-04-22T18:00:00Z',
      suspendedUntil: null,
      banDeleteAfter: null,
      moderationReason: null,
      warningCount: 0,
      activeSessionCount: 0,
    });
  });
}

function reportGroup(targetId: string) {
  return {
    targetType: 'post',
    targetId,
    status: 'open',
    reportCount: 3,
    firstReportedAt: '2026-04-22T18:00:00Z',
    latestReportedAt: '2026-04-22T18:00:00Z',
    targetPreview: targetId,
    target: null,
    reports: [],
  };
}
