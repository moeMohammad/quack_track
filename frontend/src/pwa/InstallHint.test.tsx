import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest';
import { InstallHint } from './InstallHint';

const IPHONE_SAFARI =
  'Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1';

function setDevice(userAgent: string, standalone: boolean | undefined) {
  Object.defineProperty(window.navigator, 'userAgent', { configurable: true, value: userAgent });
  Object.defineProperty(window.navigator, 'standalone', { configurable: true, value: standalone });
}

describe('InstallHint', () => {
  const browserUserAgent = window.navigator.userAgent;

  beforeEach(() => {
    localStorage.clear();
    setDevice(IPHONE_SAFARI, false);
  });

  afterEach(() => {
    setDevice(browserUserAgent, undefined);
    vi.restoreAllMocks();
  });

  test('shows the install steps in iPhone Safari', () => {
    render(<InstallHint />);

    expect(screen.getByRole('complementary', { name: 'Install QuackTrack' })).toHaveTextContent(
      "In Safari's Share menu, choose Add to Home Screen.",
    );
  });

  test('stays hidden once installed', () => {
    setDevice(IPHONE_SAFARI, true);
    render(<InstallHint />);

    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
  });

  test('stays dismissed on later visits', async () => {
    const user = userEvent.setup();
    const { unmount } = render(<InstallHint />);

    await user.click(screen.getByRole('button', { name: 'Dismiss' }));
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();

    unmount();
    render(<InstallHint />);
    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
  });

  test('still shows and dismisses when storage is unavailable', async () => {
    const user = userEvent.setup();
    const blocked = () => {
      throw new DOMException('Blocked', 'SecurityError');
    };
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(blocked);
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(blocked);
    render(<InstallHint />);

    await user.click(screen.getByRole('button', { name: 'Dismiss' }));

    expect(screen.queryByRole('complementary')).not.toBeInTheDocument();
  });
});
