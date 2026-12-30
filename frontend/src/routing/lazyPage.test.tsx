import { render, screen } from '@testing-library/react';
import { Suspense } from 'react';
import { expect, test, vi } from 'vitest';
import { ErrorBoundary } from '../components/ErrorBoundary';
import { lazyPage } from './lazyPage';

const Fallback = () => <p>Loading…</p>;
const Greeting = ({ name }: { name: string }) => <h1>Hello {name}</h1>;

test('shows the fallback until the page has loaded', async () => {
  const Page = lazyPage(async () => Greeting, Fallback);

  render(<Suspense fallback={<Fallback />}><Page name="duck" /></Suspense>);

  expect(screen.getByText('Loading…')).toBeInTheDocument();
  expect(await screen.findByRole('heading', { name: 'Hello duck' })).toBeInTheDocument();
});

test('a preloaded page renders at once, without a fallback', async () => {
  const Page = lazyPage(async () => Greeting, Fallback);
  await Page.preload();

  render(<Suspense fallback={<Fallback />}><Page name="duck" /></Suspense>);

  expect(screen.getByRole('heading', { name: 'Hello duck' })).toBeInTheDocument();
});

test('a page that fails to load reaches the error boundary', async () => {
  vi.spyOn(console, 'error').mockImplementation(() => {});
  const Page = lazyPage<object>(() => Promise.reject(new Error('missing chunk')), Fallback);

  render(<ErrorBoundary><Suspense fallback={<Fallback />}><Page /></Suspense></ErrorBoundary>);

  expect(await screen.findByRole('alert')).toHaveTextContent('Something went wrong');
  vi.restoreAllMocks();
});
