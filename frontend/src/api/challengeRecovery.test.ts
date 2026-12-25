import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { recoverFromExpiredClearance } from './challengeRecovery';

function stubProbe(response: () => Promise<Response>) {
  const fetchMock = vi.fn(response);
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

const challenged = async () => new Response(null, { status: 403, headers: { 'cf-mitigated': 'challenge' } });

describe('recoverFromExpiredClearance', () => {
  beforeEach(() => {
    sessionStorage.clear();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.useRealTimers();
    document.body.innerHTML = '';
  });

  test('reloads when a same-origin request is challenged', async () => {
    const fetchMock = stubProbe(challenged);
    const reload = vi.fn();

    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(true);

    expect(fetchMock).toHaveBeenCalledWith('/favicon.svg', { method: 'HEAD', cache: 'no-store' });
    expect(reload).toHaveBeenCalledOnce();
  });

  test('leaves ordinary failures alone', async () => {
    const reload = vi.fn();

    stubProbe(async () => new Response(null, { status: 200 }));
    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(false);

    stubProbe(async () => {
      throw new TypeError('Failed to fetch');
    });
    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(false);

    expect(reload).not.toHaveBeenCalled();
  });

  test('does not reload again until the cooldown has passed', async () => {
    vi.useFakeTimers();
    stubProbe(challenged);
    const reload = vi.fn();

    await recoverFromExpiredClearance(reload);
    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(true);
    expect(reload).toHaveBeenCalledOnce();

    vi.advanceTimersByTime(60_000);
    await recoverFromExpiredClearance(reload);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  test('keeps the page when the visitor is typing a draft', async () => {
    stubProbe(challenged);
    const reload = vi.fn();
    const draft = document.createElement('textarea');
    draft.value = 'Half-written review';
    document.body.append(draft);
    draft.focus();

    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(true);

    expect(reload).not.toHaveBeenCalled();
  });

  test('keeps the page when a draft is left behind by clicking Submit', async () => {
    stubProbe(challenged);
    const reload = vi.fn();
    const draft = document.createElement('textarea');
    draft.value = 'Finished review';
    const submit = document.createElement('button');
    document.body.append(draft, submit);
    submit.focus();

    await expect(recoverFromExpiredClearance(reload)).resolves.toBe(true);

    expect(reload).not.toHaveBeenCalled();
  });

  test('shares one probe between concurrent failures', async () => {
    const fetchMock = stubProbe(challenged);
    const reload = vi.fn();

    await Promise.all([recoverFromExpiredClearance(reload), recoverFromExpiredClearance(reload)]);

    expect(fetchMock).toHaveBeenCalledOnce();
    expect(reload).toHaveBeenCalledOnce();
  });
});
