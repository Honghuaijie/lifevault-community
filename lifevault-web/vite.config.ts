import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, process.cwd(), '')
  const proxyTarget = env.VITE_DEV_API_PROXY || 'http://127.0.0.1:10005'

  return {
    plugins: [
      vue(),
      VitePWA({
        registerType: 'autoUpdate',
        includeAssets: ['icon.svg'],
        manifest: {
          name: 'LifeVault 人生影像档案',
          short_name: 'LifeVault',
          lang: 'zh-CN',
          description: '私密的人生影像档案',
          theme_color: '#172033',
          background_color: '#f5f7fb',
          display: 'standalone',
          start_url: '/',
          icons: [{ src: '/icon.svg', sizes: 'any', type: 'image/svg+xml', purpose: 'any maskable' }]
        },
        workbox: {
          navigateFallback: '/index.html',
          navigateFallbackDenylist: [/^\/v1(?:\/|$)/, /^\/api(?:\/|$)/, /^\/runtime-config\.js$/],
          cleanupOutdatedCaches: true,
          runtimeCaching: [],
          globIgnores: ['**/runtime-config.js'],
          globPatterns: ['**/*.{js,css,html,svg,ico,png,webmanifest}']
        }
      })
    ],
    server: {
      proxy: {
        '/v1': {
          target: proxyTarget,
          changeOrigin: true
        }
      }
    }
  }
})
