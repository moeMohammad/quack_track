import { describe, expect, test } from 'vitest';
import { CLIENT_BUILD_MARKER, markClientBuild } from './buildInfo';

describe('client build marker', () => {
  test('marks the document root with the current rollout id', () => {
    const root = document.createElement('html');

    markClientBuild(root);

    expect(root.dataset.qtClientBuild).toBe(CLIENT_BUILD_MARKER);
  });
});
