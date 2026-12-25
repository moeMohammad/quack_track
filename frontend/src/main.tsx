import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { BrowserRouter } from 'react-router-dom';
import './index.css';
import { markReload } from './api/challengeRecovery';
import App from './App.tsx';
import { ErrorBoundary } from './components/ErrorBoundary';
import { markClientBuild } from './buildInfo';

// After a deploy, hashed chunk URLs referenced by a stale index.html can go
// missing (the SPA fallback then serves cached HTML under them), so dynamic
// imports throw and the page renders blank until the user refreshes. Reload
// once to pick up the new build; the sessionStorage stamp prevents a loop
// when the failure is persistent.
window.addEventListener('vite:preloadError', (event) => {
  if (!markReload('chunk-reload-at')) {
    return;
  }
  event.preventDefault();
  window.location.reload();
});

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
      staleTime: 30_000,
      gcTime: 10 * 60_000,
    },
  },
});

markClientBuild();

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <ErrorBoundary>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <App />
        </BrowserRouter>
      </QueryClientProvider>
    </ErrorBoundary>
  </StrictMode>,
);
