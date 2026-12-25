import { QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { createTestQueryClient } from '../testUtils';
import type { UserProfile } from './api';
import { useSetFollowing } from './queryHooks';

const key = ['user-profile', 'modfan'];

afterEach(() => vi.unstubAllGlobals());

test.each([
  { follow: true, method: 'POST', status: 200 },
  { follow: true, method: 'POST', status: 500 },
  { follow: false, method: 'DELETE', status: 200 },
  { follow: false, method: 'DELETE', status: 500 },
])('setting following to $follow updates the profile at once and settles on a $status', async ({ follow, method, status }) => {
  let respond!: (response: Response) => void;
  const fetchMock = vi.fn<typeof fetch>(() => new Promise<Response>((resolve) => { respond = resolve; }));
  vi.stubGlobal('fetch', fetchMock);
  const before = { username: 'ModFan', isFollowing: !follow, followersCount: 4 } as UserProfile;
  const saved = { ...before, isFollowing: follow, followersCount: 9 };
  const client = createTestQueryClient();
  client.setQueryData(key, before);
  client.setQueryData(['auth', 'me'], { username: 'Viewer' });
  const refreshed = [['users', 'modfan', 'followers'], ['users', 'viewer', 'following'], ['user-profile', 'viewer']];
  refreshed.forEach((queryKey) => client.setQueryData(queryKey, []));
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(() => useSetFollowing('ModFan'), { wrapper });

  act(() => result.current.mutate(follow));

  await waitFor(() => expect(fetchMock).toHaveBeenCalledOnce());
  expect(fetchMock.mock.calls[0]).toEqual([expect.stringMatching(/\/api\/users\/ModFan\/follow$/), expect.objectContaining({ method })]);
  expect(client.getQueryData(key)).toEqual({ ...before, isFollowing: follow, followersCount: follow ? 5 : 3 });

  respond(Response.json(status === 200 ? saved : { message: 'Nope' }, { status }));

  await waitFor(() => expect(result.current.isPending).toBe(false));
  expect(client.getQueryData(key)).toEqual(status === 200 ? saved : before);
  refreshed.forEach((queryKey) => expect(client.getQueryState(queryKey)?.isInvalidated).toBe(status === 200));
});
