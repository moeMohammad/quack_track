import { QueryClientProvider } from '@tanstack/react-query';
import { act, renderHook, waitFor } from '@testing-library/react';
import type { ReactNode } from 'react';
import { afterEach, expect, test, vi } from 'vitest';
import { createTestQueryClient, emptyResponse, jsonResponse } from '../testUtils';
import { useLogin, useLogout } from './queryHooks';

afterEach(() => vi.unstubAllGlobals());

test.each([
  ['logging in', jsonResponse({ id: 'user-1' }), () => useLogin().mutate, { identifier: 'duck', password: 'secret' }],
  ['logging out', emptyResponse(), () => useLogout().mutate, undefined],
] as const)('%s refreshes viewer data and drops recommendations', async (_name, response, useMutate, input) => {
  vi.stubGlobal('fetch', vi.fn(async () => response));
  const client = createTestQueryClient();
  client.setQueryData(['user-profile', 'duck'], { isSelf: false });
  client.setQueryData(['recommendations', 'browse', 'user-2'], {});
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  const { result } = renderHook(useMutate as () => (value: unknown) => void, { wrapper });

  act(() => result.current(input));

  await waitFor(() => expect(client.getQueryState(['user-profile', 'duck'])?.isInvalidated).toBe(true));
  expect(client.getQueryState(['recommendations', 'browse', 'user-2'])).toBeUndefined();
  expect(client.getQueryState(['auth', 'me'])?.isInvalidated).toBe(false);
});
