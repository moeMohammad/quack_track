import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactElement } from 'react';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { CalendarSection } from './CalendarSection';
import { ExportSection } from './ExportSection';
import { ImportSection } from './ImportSection';

const fetchMock = vi.fn<typeof fetch>();
const json = (body: unknown, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });
const pathOf = (input: RequestInfo | URL) => new URL(String(input), 'http://localhost').pathname;

function renderWithClient(element: ReactElement) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(<QueryClientProvider client={client}>{element}</QueryClientProvider>);
}

function mockApi(handler: (path: string, init?: RequestInit) => Response | undefined) {
  fetchMock.mockImplementation(async (input, init) => {
    const path = pathOf(input);
    return handler(path, init) ?? json({ message: 'Not found' }, 404);
  });
}

beforeEach(() => {
  vi.stubGlobal('fetch', fetchMock);
});

afterEach(() => {
  fetchMock.mockReset();
  vi.restoreAllMocks();
});

describe('ImportSection', () => {
  const chooseFile = async (name: string, text: string) => {
    const user = userEvent.setup({ applyAccept: false });
    await user.upload(screen.getByLabelText('Choose export files'), new File([text], name));
    return user;
  };

  test('previews a file, imports it, and lists what it could not find', async () => {
    mockApi((path, init) => {
      if (path !== '/api/library/import') return undefined;
      const { items } = JSON.parse(String(init?.body)) as { items: Array<{ title: string }> };
      expect(items.map((item) => item.title)).toEqual(['Heat', 'Obscure Film']);
      return json({
        results: [
          { outcome: 'imported', title: 'Heat' },
          { outcome: 'unmatched', title: 'Obscure Film' },
        ],
      });
    });
    renderWithClient(<ImportSection />);

    const user = await chooseFile('watched.csv', 'Date,Name,Year,Letterboxd URI\n2021-01-01,Heat,1995,u\n2021-01-02,Obscure Film,1999,u\n');
    expect(await screen.findByText(/Found 2 titles from Letterboxd/)).toBeInTheDocument();
    expect(fetchMock).not.toHaveBeenCalled();

    await user.click(screen.getByRole('button', { name: 'Start import' }));

    expect(await screen.findByRole('status')).toHaveTextContent('1 added, 0 already in your library, 1 not found');
    await user.click(screen.getByText("Show titles we couldn't find"));
    expect(screen.getByText('Obscure Film')).toBeVisible();
  });

  test('explains an unrecognized file without calling the API', async () => {
    renderWithClient(<ImportSection />);

    await chooseFile('budget.csv', 'month,amount\nJan,10\n');

    expect(await screen.findByRole('alert')).toHaveTextContent("couldn't recognize this file");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  test('says a stopped import is safe to run again', async () => {
    mockApi(() => json({ message: 'Service is down.' }, 400));
    renderWithClient(<ImportSection />);
    const user = await chooseFile('watched.csv', 'Date,Name,Year\n2021-01-01,Heat,1995\n');

    await user.click(await screen.findByRole('button', { name: 'Start import' }));

    expect(await screen.findByRole('alert', {}, { timeout: 5000 })).toHaveTextContent('run the same file again');
  }, 10000);
});

describe('ExportSection', () => {
  test('downloads the export as a file', async () => {
    mockApi((path) => (path === '/api/auth/me/export' ? json({ format: 'quacktrack-export' }) : undefined));
    const createObjectURL = vi.fn(() => 'blob:export');
    const revokeObjectURL = vi.fn();
    vi.stubGlobal('URL', Object.assign(URL, { createObjectURL, revokeObjectURL }));
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {});
    renderWithClient(<ExportSection />);

    await userEvent.click(screen.getByRole('button', { name: 'Download my data' }));

    await waitFor(() => expect(click).toHaveBeenCalledOnce());
    const blob = (createObjectURL.mock.calls as unknown as Array<[Blob]>)[0][0];
    expect(await blob.text()).toContain('quacktrack-export');
    expect(revokeObjectURL).toHaveBeenCalledWith('blob:export');
  });

  test('shows why a download failed', async () => {
    mockApi((path) => (path === '/api/auth/me/export' ? json({ message: 'Too many requests.' }, 429) : undefined));
    renderWithClient(<ExportSection />);

    await userEvent.click(screen.getByRole('button', { name: 'Download my data' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Too many requests.');
  });
});

describe('CalendarSection', () => {
  function mockFeed(initiallyEnabled: boolean) {
    let enabled = initiallyEnabled;
    mockApi((path, init) => {
      if (path !== '/api/library/calendar-feed') return undefined;
      if (init?.method === 'POST') {
        enabled = true;
        return json({ path: '/api/calendar/secret.ics' });
      }
      if (init?.method === 'DELETE') {
        enabled = false;
        return new Response(null, { status: 204 });
      }
      return json({ enabled, createdAt: null });
    });
  }

  test('shows the link once and offers a calendar app shortcut', async () => {
    mockFeed(false);
    renderWithClient(<CalendarSection />);

    await userEvent.click(await screen.findByRole('button', { name: 'Create calendar link' }));

    const link = await screen.findByLabelText('Your private calendar link');
    expect((link as HTMLInputElement).value).toMatch(/\/api\/calendar\/secret\.ics$/);
    expect(screen.getByRole('link', { name: 'Open in calendar app' }).getAttribute('href')).toMatch(/^webcal:/);
    expect(screen.getByText(/treat it like a password/)).toBeInTheDocument();
  });

  test('explains that an existing link cannot be shown again', async () => {
    mockFeed(true);
    renderWithClient(<CalendarSection />);

    expect(await screen.findByText(/can't show it again/)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Replace link' })).toBeInTheDocument();
  });

  test('does not offer a new link until the status is known', async () => {
    mockApi(() => json({ message: 'Down' }, 500));
    renderWithClient(<CalendarSection />);

    expect(await screen.findByText('Could not load your calendar link status.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Create calendar link' })).toBeDisabled();

    mockFeed(true);
    await userEvent.click(screen.getByRole('button', { name: 'Try again' }));

    expect(await screen.findByRole('button', { name: 'Replace link' })).toBeEnabled();
  });

  test('replacing the link clears an earlier turn off error, and a blocked copy says so', async () => {
    mockApi((_path, init) => {
      if (init?.method === 'DELETE') return json({ message: 'Could not turn off' }, 500);
      if (init?.method === 'POST') return json({ path: '/api/calendar/secret.ics' });
      return json({ enabled: true, createdAt: null });
    });
    renderWithClient(<CalendarSection />);
    const user = userEvent.setup();
    vi.spyOn(navigator.clipboard, 'writeText').mockRejectedValue(new Error('denied'));

    await user.click(await screen.findByRole('button', { name: 'Turn off' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not turn off');
    await user.click(screen.getByRole('button', { name: 'Replace link' }));

    await user.click(await screen.findByRole('button', { name: 'Copy link' }));
    expect(await screen.findByRole('alert')).toHaveTextContent('Could not copy the link.');
  });

  test('turns the feed off', async () => {
    mockFeed(true);
    renderWithClient(<CalendarSection />);

    await userEvent.click(await screen.findByRole('button', { name: 'Turn off' }));

    expect(await screen.findByRole('button', { name: 'Create calendar link' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Turn off' })).not.toBeInTheDocument();
  });
});
