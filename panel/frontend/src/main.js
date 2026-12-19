import { createApp, defineAsyncComponent } from 'vue'
import { createPinia } from 'pinia'
import { VueQueryPlugin } from '@tanstack/vue-query'
import App from './App.vue'
import router from './router'
import { bindCredentialIdentityBoundary } from './api/identityBoundary'
import { createPanelQueryClient } from './api/queryClient'
import { bindAccessControlQueryClient } from './context/useAccessControl'
import { initLocale, prepareLocale } from './i18n'
import '@fontsource-variable/inter'
import '@fontsource-variable/jetbrains-mono'
import './styles/index.css'
import 'virtual:uno.css'

const activeLocale = initLocale()

const app = createApp(App)
const queryClient = createPanelQueryClient()

bindCredentialIdentityBoundary(queryClient)
bindAccessControlQueryClient(queryClient)

app.use(createPinia())
app.use(router)
app.component('apexchart', defineAsyncComponent(async () => {
  await Promise.all([
    import('apexcharts/area'),
    import('apexcharts/donut'),
    import('apexcharts/features/legend')
  ])
  return import('vue3-apexcharts/core')
}))
app.use(VueQueryPlugin, { queryClient })

// Only the active locale bundle (plus the en-US phrase dictionary when
// English is active) is fetched before the first render; the other locale
// loads when the user switches language.
prepareLocale(activeLocale)
  .catch((error) => {
    console.error('[i18n] failed to load the active locale', error)
  })
  .finally(() => {
    app.mount('#app')
  })
