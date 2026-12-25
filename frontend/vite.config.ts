import { globSync, readFileSync } from 'node:fs';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vitest/config';

const testFiles = 'src/**/*.test.{ts,tsx}';

// vi.mock() cannot replace a module that an earlier test file already loaded in
// the same worker, so files that use it keep their own module graph.
const moduleMockingTests = globSync(testFiles, { cwd: import.meta.dirname }).filter((file) =>
  /\bvi\.(mock|doMock)\(/.test(readFileSync(new URL(file, import.meta.url), 'utf8')),
);

// https://vite.dev/config/
export default defineConfig({
  plugins: [react()],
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
