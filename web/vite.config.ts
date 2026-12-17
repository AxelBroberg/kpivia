// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/// <reference types="vitest/config" />
import { fileURLToPath, URL } from 'node:url'

import tailwindcss from '@tailwindcss/vite'
import { tanstackRouter } from '@tanstack/router-plugin/vite'
import react from '@vitejs/plugin-react'
import { defineConfig, type Plugin } from 'vite'

// The Go server (`kpivia serve`, see the Makefile) listens here in development.
const apiTarget = process.env.KPIVIA_DEV_API_URL ?? 'http://127.0.0.1:8080'

/**
 * sonner injects its stylesheet with a runtime <style> element, which the
 * `style-src 'self'` Content-Security-Policy blocks. Its CSS is imported as a
 * normal stylesheet instead (src/components/ui/sonner.tsx); this turns the
 * injection into a no-op. Fails the build if sonner changes shape.
 */
function sonnerWithoutInlineStyles(): Plugin {
  const signature = 'function __insertCSS(code) {'
  return {
    name: 'kpivia:sonner-without-inline-styles',
    transform(code, id) {
      if (!/[\\/]sonner[\\/]dist[\\/]index\.m?js$/.test(id)) return null
      if (!code.includes(signature)) {
        this.error('sonner no longer defines __insertCSS; review the CSP workaround')
      }
      return { code: code.replace(signature, `${signature} return;`), map: null }
    },
  }
}

export default defineConfig({
  plugins: [
    // Must come before the React plugin.
    tanstackRouter({
      target: 'react',
      autoCodeSplitting: true,
      routeFileIgnorePattern: '\\.test\\.tsx?$',
    }),
    react(),
    tailwindcss(),
    sonnerWithoutInlineStyles(),
  ],
  resolve: {
    alias: {
      '@': fileURLToPath(new URL('./src', import.meta.url)),
      // Runtime <style> injection is blocked by the CSP; see the module.
      'react-style-singleton': fileURLToPath(
        new URL('./src/lib/csp/style-singleton.ts', import.meta.url),
      ),
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    proxy: {
      '/api': { target: apiTarget, changeOrigin: false },
      '/healthz': { target: apiTarget, changeOrigin: false },
      '/readyz': { target: apiTarget, changeOrigin: false },
    },
  },
  build: {
    outDir: 'dist',
    emptyOutDir: true,
    // Hashed files land in dist/assets/, which the Go server caches as immutable.
    assetsDir: 'assets',
    // Source maps are not shipped inside the binary.
    sourcemap: false,
    // The browser starts a request per script, and a cold load of the login page
    // used to make ~95 of them. The public demo sits behind a Cloudflare rate limit
    // that counts requests, so a normal page load must stay far below it: merge the
    // many tiny shared modules (icons, UI primitives, router, query) into a few chunks.
    // Libraries that only lazy routes use (charts, editors) are deliberately not
    // listed, so they stay out of the initial load.
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            {
              name: 'vendor-react',
              test: /node_modules[\\/](react|react-dom|scheduler)[\\/]/,
              priority: 40,
            },
            { name: 'vendor-tanstack', test: /node_modules[\\/]@tanstack[\\/]/, priority: 30 },
            {
              name: 'vendor-ui',
              test: /node_modules[\\/](@radix-ui|radix-ui|lucide-react|class-variance-authority|clsx|tailwind-merge|sonner|aria-hidden|react-remove-scroll[^\\/]*|use-callback-ref|use-sidecar|get-nonce)[\\/]/,
              priority: 20,
            },
            // The route definitions themselves (a few hundred bytes each); the page
            // components behind them stay separate and load on navigation.
            { name: 'routes', test: /src[\\/]routes[\\/][^?]*$/, priority: 10 },
          ],
        },
      },
    },
  },
  test: {
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    css: false,
    // Playwright specs run with `pnpm test:e2e`, not here.
    exclude: ['e2e/**', 'node_modules/**'],
    restoreMocks: true,
  },
})
