import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { createMatchMedia, createTestQueryClient, jsonResponse, requestUrl, showLibraryEntry } from '../testUtils';
import { ShowListTab } from './ShowListTab';

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock);
  vi.stubGlobal('matchMedia', createMatchMedia(false));
});

afterEach(() => {
  fetchMock.mockReset();
  vi.unstubAllGlobals();
});

test('offers a retry when the counts or a status list fail to load', async () => {
  const user = userEvent.setup();
  const failing = new Set(['counts', 'page']);
  fetchMock.mockImplementation(async (input) => {
    const endpoint = requestUrl(input).pathname.split('/').pop() as string;
    if (failing.has(endpoint)) {
      return jsonResponse({ message: 'Nope' }, 500);
    }
    if (endpoint === 'counts') {
      return jsonResponse({ all: 1, watching: 1, completed: 0, planning: 0, paused: 0, dropped: 0 });
    }
    return jsonResponse({ content: [showLibraryEntry()], page: 0, last: true });
  });
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter>
        <ShowListTab onNav={() => {}} username="duckfan" isSelf={false} />
      </MemoryRouter>
    </QueryClientProvider>,
  );

  expect(await screen.findByText("Couldn't load this show list.")).toBeInTheDocument();
  expect(screen.queryByText('No shows in this list yet')).not.toBeInTheDocument();

  failing.delete('counts');
  await user.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText("Couldn't load these titles.")).toBeInTheDocument();

  failing.delete('page');
  await user.click(screen.getByRole('button', { name: 'Try again' }));
  expect(await screen.findByText('Northwind')).toBeInTheDocument();
});

test.each([
  [true, 'No shows in your list yet', 1],
  [false, 'No shows in this list yet', 0],
])('offers Browse on an empty list only to its owner (owner: %s)', async (isSelf, label, browseButtons) => {
  fetchMock.mockImplementation(async () =>
    jsonResponse({ all: 0, watching: 0, completed: 0, planning: 0, paused: 0, dropped: 0 }),
  );
  render(
    <QueryClientProvider client={createTestQueryClient()}>
      <MemoryRouter>
        <ShowListTab onNav={() => {}} username="duckfan" isSelf={isSelf} />
      </MemoryRouter>
    </QueryClientProvider>,
  );

  expect(await screen.findByText(label)).toBeInTheDocument();
  expect(screen.queryAllByRole('button', { name: 'Browse catalog' })).toHaveLength(browseButtons);
});
