import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import UnoCSS from 'unocss/vite'

export default defineConfig({
  plugins: [
    vue(),
    UnoCSS()
  ],
  test: {
    environment: 'jsdom',
    pool: 'vmThreads',
    setupFiles: ['./src/test/setup.js', './src/i18n/testSetup.js'],
    include: [
      'src/**/*.{test,spec}.{js,mjs}',
      'scripts/**/*.{test,spec}.{js,mjs}',
      '*.{test,spec}.{js,mjs}'
    ]
  },
  build: {
    outDir: 'dist',
    assetsDir: 'assets',
    emptyOutDir: true,
    chunkSizeWarningLimit: 550,
    rolldownOptions: {
      output: {
        codeSplitting: {
          // Pack each startup phase with its static dependencies. The common
          // shell is shared by all authenticated routes, including deep links.
          groups: [
            { name: 'bootstrap', test: /\/src\/(?:main|api\/runtime)\.js$/, priority: 30 },
            { name: 'shell', test: /\/components\/layout\/AppShell\.vue$/, priority: 20 },
            { name: 'dashboard', test: /\/pages\/DashboardPage\.vue$/, priority: 10 },
            { name: 'charts', test: /\/node_modules\/(?:vue3-)?apexcharts\// }
          ]
        }
      }
    }
  },
  server: {
    port: 5173,
    proxy: {
      '/panel-api': {
        target: 'http://localhost:18081',
        changeOrigin: true,
        rewrite: (path) => path.replace(/^\/panel-api/, '/api')
      }
    }
  }
})
