import { globSync, readFileSync } from 'node:fs';
import react from '@vitejs/plugin-react';
import type { Plugin } from 'vite';
import { defineConfig } from 'vitest/config';

const testFiles = 'src/**/*.test.{ts,tsx}';

// vi.mock() cannot replace a module that an earlier test file already loaded in
// the same worker, so files that use it keep their own module graph.
const moduleMockingTests = globSync(testFiles, { cwd: import.meta.dirname }).filter((file) =>
  /\bvi\.(mock|doMock)\(/.test(readFileSync(new URL(file, import.meta.url), 'utf8')),
);

// Every route waits for the signed-in user, so request it alongside the bundle
// instead of after it has run. apiFetch's identical request reuses the response.
function preloadSession(): Plugin {
  let apiBaseUrl = '';
  return {
    name: 'quacktrack:preload-session',
    configResolved(config) {
      apiBaseUrl = String(config.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '');
    },
    transformIndexHtml: () => [
      {
        tag: 'link',
        attrs: {
          rel: 'preload',
          as: 'fetch',
          href: `${apiBaseUrl}/api/auth/me`,
          crossorigin: 'use-credentials',
        },
        injectTo: 'head',
      },
    ],
  };
}

// https://vite.dev/config/
export default defineConfig({
  plugins: [react(), preloadSession()],
  build: {
    rolldownOptions: {
      output: {
        // `name.hash`, not Vite's `name-hash`: browsers may hold the app shell
        // cached under the old names (see public/assets/404.html).
        entryFileNames: 'assets/[name].[hash].js',
        chunkFileNames: 'assets/[name].[hash].js',
        codeSplitting: {
          // Libraries change far less often than the app, so keep them in files
          // that stay cached in visitors' browsers across deploys.
          groups: [
            {
              name: 'vendor',
              test: /node_modules[\\/](react|react-dom|scheduler|react-router|react-router-dom|@tanstack)[\\/]/,
            },
          ],
        },
      },
    },
  },
  server: {
    proxy: {
      '/api': {
        target: 'http://localhost:8080',
        changeOrigin: true,
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: './src/setupTests.ts',
    projects: [
      {
        extends: true,
        // Reusing workers across files cuts the suite's CPU time by over 40%.
        test: { name: 'shared', include: [testFiles], exclude: moduleMockingTests, isolate: false },
      },
      {
        extends: true,
        test: { name: 'isolated', include: moduleMockingTests },
      },
    ],
  },
});
