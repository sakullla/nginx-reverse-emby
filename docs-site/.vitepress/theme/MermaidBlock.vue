<script setup>
import { computed, onMounted, ref, watch } from 'vue'
import { useData } from 'vitepress'

const props = defineProps({
  code: {
    type: String,
    required: true
  }
})

const { isDark } = useData()
const decoded = computed(() => {
  try {
    return decodeURIComponent(props.code)
  } catch {
    return props.code
  }
})

const svg = ref('')
const renderFailed = ref(false)
const uid = `nre-mmd-${Math.random().toString(36).slice(2, 10)}`

function loadMermaid() {
  if (typeof window === 'undefined') return Promise.resolve(null)
  if (!window.__nreMermaidPromise) {
    const url = 'https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs'
    window.__nreMermaidPromise = import(/* @vite-ignore */ url)
      .then((mod) => mod?.default || mod)
      .catch(() => null)
  }
  return window.__nreMermaidPromise
}

async function renderDiagram() {
  if (typeof window === 'undefined') return
  const mermaid = await loadMermaid()
  if (!mermaid || typeof mermaid.render !== 'function') {
    renderFailed.value = true
    return
  }
  try {
    mermaid.initialize({
      startOnLoad: false,
      securityLevel: 'loose',
      theme: isDark.value ? 'dark' : 'neutral',
      fontFamily: 'var(--vp-font-family-base)'
    })
    const renderId = `${uid}-${Date.now().toString(36)}`
    const result = await mermaid.render(renderId, decoded.value)
    svg.value = typeof result === 'string' ? result : result?.svg || ''
    renderFailed.value = !svg.value
  } catch {
    renderFailed.value = true
  }
}

onMounted(() => {
  renderDiagram()
})

watch(isDark, () => {
  renderDiagram()
})
</script>

<template>
  <div class="nre-mermaid-card" :class="{ 'is-rendered': !!svg && !renderFailed }">
    <div v-if="svg && !renderFailed" class="nre-mermaid-svg" v-html="svg" />
    <pre v-else class="nre-mermaid-fallback"><code>{{ decoded }}</code></pre>
  </div>
</template>

<style scoped>
.nre-mermaid-card {
  margin: 22px 0;
  padding: 20px 18px;
  border-radius: 14px;
  border: 1px solid var(--vp-c-divider);
  background: var(--vp-c-bg-soft);
  overflow-x: auto;
}

.nre-mermaid-svg {
  display: flex;
  justify-content: center;
  min-width: 0;
}

.nre-mermaid-svg :deep(svg) {
  max-width: 100%;
  height: auto;
}

.nre-mermaid-fallback {
  margin: 0;
  padding: 4px 6px;
  font-size: 13px;
  line-height: 1.65;
  color: var(--vp-c-text-2);
  background: transparent;
  overflow-x: auto;
}
</style>
