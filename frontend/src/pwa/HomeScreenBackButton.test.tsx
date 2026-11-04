import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { BrowserRouter, Link, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, test } from 'vitest';
import { HomeScreenBackButton } from './HomeScreenBackButton';

function CurrentPath() {
  return <output>{useLocation().pathname}</output>;
}

function renderInRouter() {
  render(
    <BrowserRouter>
      <HomeScreenBackButton />
      <Link to="/browse">Browse</Link>
      <CurrentPath />
    </BrowserRouter>,
  );
}

function setStandalone(standalone: boolean | undefined) {
  Object.defineProperty(window.navigator, 'standalone', { configurable: true, value: standalone });
}

describe('HomeScreenBackButton', () => {
  beforeEach(() => {
    window.history.replaceState(null, '', '/');
  });

  afterEach(() => {
    setStandalone(undefined);
  });

  test('stays hidden on the first screen of the app', () => {
    setStandalone(true);
    renderInRouter();

    expect(screen.queryByRole('button', { name: 'Go back' })).not.toBeInTheDocument();
  });

  test('returns to the previous screen in the Home Screen app', async () => {
    const user = userEvent.setup();
    setStandalone(true);
    renderInRouter();

    await user.click(screen.getByRole('link', { name: 'Browse' }));
    expect(screen.getByRole('status')).toHaveTextContent('/browse');

    await user.click(screen.getByRole('button', { name: 'Go back' }));

    expect(await screen.findByText('/')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Go back' })).not.toBeInTheDocument();
  });

  test('stays hidden in a browser tab, which has its own back button', async () => {
    const user = userEvent.setup();
    setStandalone(false);
    renderInRouter();

    await user.click(screen.getByRole('link', { name: 'Browse' }));

    expect(screen.queryByRole('button', { name: 'Go back' })).not.toBeInTheDocument();
  });
});
