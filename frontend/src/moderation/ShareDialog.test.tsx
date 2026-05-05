import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, describe, expect, test, vi } from 'vitest';
import { ShareDialog } from './ShareDialog';

describe('ShareDialog', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    delete (navigator as unknown as Record<string, unknown>).clipboard;
    delete (document as unknown as Record<string, unknown>).execCommand;
  });

  test('offers email, WhatsApp, and copy actions for a share URL', async () => {
    const user = userEvent.setup();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: { writeText } });

    render(
      <ShareDialog
        title="Share review"
        shareTitle="Review by viewer"
        url="/reviews/review-1"
        onClose={() => {}}
      />,
    );

    const dialog = screen.getByRole('dialog', { name: 'Share review' });
    expect(within(dialog).getByRole('link', { name: 'Email' })).toHaveAttribute(
      'href',
      expect.stringContaining('mailto:?subject=Review%20by%20viewer'),
    );
    expect(within(dialog).getByRole('link', { name: 'WhatsApp' })).toHaveAttribute(
      'href',
      expect.stringContaining('https://wa.me/?text=Review%20by%20viewer%20http%3A%2F%2Flocalhost%3A3000%2Freviews%2Freview-1'),
    );
    expect(within(dialog).getByDisplayValue('http://localhost:3000/reviews/review-1')).toBeInTheDocument();

    await user.click(within(dialog).getByRole('button', { name: 'Copy link' }));

    expect(writeText).toHaveBeenCalledWith('http://localhost:3000/reviews/review-1');
    await waitFor(() => {
      expect(within(dialog).getByRole('button', { name: 'Copied' })).toBeInTheDocument();
    });
  });
});
