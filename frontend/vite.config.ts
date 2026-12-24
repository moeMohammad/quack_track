import { globSync, readFileSync } from 'node:fs';
import react from '@vitejs/plugin-react';
import { loadEnv } from 'vite';
import { defineConfig } from 'vitest/config';

const testFiles = 'src/**/*.test.{ts,tsx}';

// vi.mock() cannot replace a module that an earlier test file already loaded in
// the same worker, so files that use it keep their own module graph.
const moduleMockingTests = globSync(testFiles, { cwd: import.meta.dirname }).filter((file) =>
  /\bvi\.(mock|doMock)\(/.test(readFileSync(new URL(file, import.meta.url), 'utf8')),
);

// https://vite.dev/config/
export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '');
  const apiTarget = (env.VITE_API_BASE_URL || 'http://localhost:8080').replace(/\/$/, '');

  return {
    plugins: [react()],
    server: {
      proxy: {
        '/api': {
          target: apiTarget,
          changeOrigin: true,
          configure: (proxy) => {
            proxy.on('proxyReq', (proxyReq, req) => {
              const country = req.headers['cf-ipcountry'];
              if (typeof country === 'string' && country) {
                proxyReq.setHeader('CF-IPCountry', country);
              }
            });
          },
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
  };
});
