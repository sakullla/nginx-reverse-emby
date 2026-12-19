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
    exclude: [
      'src/components/traffic/trafficTrendHelpers.test.js',
      'src/context/agentSelection.test.mjs',
      'src/hooks/__tests__/useIdSearch.test.js',
      'src/pages/outboundProxyURL.test.js',
      'src/utils/agentFilter.test.js',
      'src/utils/agentMetrics.test.js',
      'src/utils/resolveResourceAgent.test.js',
      'src/utils/resourceCardStatus.test.js',
      'src/components/traffic/TrafficHistoryManager.test.js',
      'src/components/traffic/TrafficPolicyForm.test.js',
      'src/components/traffic/TrafficTrendChart.test.js',
      'src/utils/__tests__/scrollHighlight.test.js'
    ],
    include: [
      'src/components/**/*.test.{js,mjs}',
      'src/pages/**/*.test.js',
      'src/api/**/*.test.{js,mjs}',
      'src/composables/**/*.test.js',
      'src/constants/**/*.{test,spec}.{js,mjs}',
      'src/context/**/*.test.mjs',
      'src/hooks/**/*.{test,spec}.{js,mjs}',
      'src/i18n/**/*.test.{js,mjs}',
      'src/stores/**/*.test.js',
      'src/utils/**/*.{test,spec}.{js,mjs}',
      'scripts/capture/**/*.test.mjs'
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
