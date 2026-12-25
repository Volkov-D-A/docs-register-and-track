import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    maxWorkers: 2,
    testTimeout: 30_000,
    setupFiles: ['./test/componentSetup.ts'],
    include: ['./test/components/**/*.test.tsx'],
    coverage: {
      provider: 'v8',
      include: ['src/**/*.{ts,tsx}'],
      exclude: ['src/**/*.d.ts'],
      reportsDirectory: '../build/release-evidence/frontend-coverage/components',
      reporter: ['text-summary', 'json-summary'],
    },
    restoreMocks: true,
    clearMocks: true,
  },
});
