<template>
  <AgentProvider>
    <ThemeProvider>
      <RouterView />
    </ThemeProvider>
  </AgentProvider>
  <!-- 全局消息提醒组件 -->
  <StatusMessage />
</template>

<script setup>
import { onBeforeUnmount, onMounted, watch } from 'vue'
import { useRouter, useRoute } from 'vue-router'
import { AgentProvider } from './context/AgentContext.js'
import { ThemeProvider } from './context/ThemeContext.js'
import { useAuthState } from './context/useAuthState.js'
import { installDocumentI18n } from './i18n/domTranslator.js'
import StatusMessage from './components/StatusMessage.vue'

const router = useRouter()
const route = useRoute()
const { hasToken } = useAuthState()

let stopDomI18n = null
onMounted(() => {
  stopDomI18n = installDocumentI18n(document.body)
})
onBeforeUnmount(() => {
  stopDomI18n?.()
  stopDomI18n = null
})

// If token is cleared (401, logout), redirect to login immediately
watch(hasToken, (authenticated) => {
  if (!authenticated && route.name !== 'login') {
    const returnTo = route.fullPath
    router.replace(returnTo ? { name: 'login', query: { return: returnTo } } : { name: 'login' })
  }
})
</script>
