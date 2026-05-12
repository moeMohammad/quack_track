import { afterEach, describe, expect, test, vi } from 'vitest';
import { shareOrCopyUrl, nativeShareUrl, shareUrl } from './share';

describe('shareUrl', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    delete (navigator as unknown as Record<string, unknown>).share;
    delete (navigator as unknown as Record<string, unknown>).clipboard;
    delete (document as unknown as Record<string, unknown>).execCommand;
  });

  test('falls back to clipboard when native share fails', async () => {
    const share = vi.fn().mockRejectedValue(new Error('share unavailable'));
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    await shareUrl('Post by reviewer', '/posts/post-1');

    expect(writeText).toHaveBeenCalledWith('http://localhost:3000/posts/post-1');
  });

  test('uses native share when available', async () => {
    const share = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });

    await expect(shareUrl('Post by reviewer', '/posts/post-1')).resolves.toBe(true);

    expect(share).toHaveBeenCalledWith({
      title: 'Post by reviewer',
      url: 'http://localhost:3000/posts/post-1',
    });
  });

  test('reports native share as unavailable when unsupported', async () => {
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });

    await expect(nativeShareUrl('Post by reviewer', '/posts/post-1')).resolves.toBe(false);
  });

  test('reports copied when falling back to clipboard', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    await expect(shareOrCopyUrl('Post by reviewer', '/posts/post-1')).resolves.toBe('copied');

    expect(writeText).toHaveBeenCalledWith('http://localhost:3000/posts/post-1');
  });

  test('falls back to clipboard when native share aborts without sharing', async () => {
    const share = vi.fn().mockRejectedValue(new DOMException('Share failed', 'AbortError'));
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'share', { configurable: true, value: share });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    await shareUrl('Post by reviewer', '/posts/post-1');

    expect(writeText).toHaveBeenCalledWith('http://localhost:3000/posts/post-1');
  });

  test('falls back to a temporary selection when clipboard is unavailable', async () => {
    const execCommand = vi.fn().mockReturnValue(true);
    Object.defineProperty(navigator, 'share', { configurable: true, value: undefined });
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: undefined });
    Object.defineProperty(document, 'execCommand', { configurable: true, value: execCommand });

    await shareUrl('Post by reviewer', '/posts/post-1');

    expect(execCommand).toHaveBeenCalledWith('copy');
  });
});
