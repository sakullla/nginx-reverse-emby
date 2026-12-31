<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  detail: { type: Object, required: true }
})
const { t } = useI18n()

// These are constraints declared by the package. No target has been chosen
// at this point, so there is no node compatibility result to display.
const requirements = computed(() => {
  const versions = props.detail.manifest?.compatibility || {}
  const labels = []
  for (const scope of ['host', 'agent']) {
    const value = String(versions[scope] || '').trim()
    if (!value) continue
    const version = value === '*' ? t('plugins.requirements.anyVersion') : value
    labels.push(t('plugins.requirements.' + scope, { version }))
  }
  return labels.join(' · ') || t('plugins.requirements.unspecified')
})

const platforms = computed(() => {
  const targets = new Set()
  for (const artifact of props.detail.artifacts || []) {
    const os = String(artifact?.goos || artifact?.os || '').trim()
    const arch = String(artifact?.goarch || artifact?.arch || '').trim()
    if (artifact?.mode === 'wasm' || arch === 'wasm32' || arch === 'wasm') targets.add('WebAssembly')
    else if (os && arch) targets.add(os + '/' + arch)
  }
  return Array.from(targets).join(', ')
})
</script>

<template>
  <div class="plugin-requirements" data-test="plugin-requirements">
    <span class="plugin-requirements__label">{{ t('plugins.requirements.title') }}</span>
    <div>
      <span>{{ requirements }}</span>
      <span v-if="platforms" class="plugin-requirements__platform">{{ platforms }}</span>
    </div>
  </div>
</template>

<style scoped>
.plugin-requirements {
  display: grid;
  grid-template-columns: fit-content(35%) minmax(0, 1fr);
  align-items: baseline;
  gap: var(--space-3);
  font-size: var(--text-sm);
  line-height: 1.6;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}
.plugin-requirements__label { color: var(--color-text-secondary); }
.plugin-requirements__platform {
  display: block;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  color: var(--color-text-secondary);
}
</style>
