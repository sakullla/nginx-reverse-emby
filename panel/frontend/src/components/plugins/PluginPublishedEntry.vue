<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { publishedEntryHref } from '../../utils/pluginPresentation'
import { breakableUrl } from '../../utils/breakableUrl.js'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import BaseActionMenu from '../base/BaseActionMenu.vue'
import BaseButton from '../base/BaseButton.vue'
import ManualCopy from '../common/ManualCopy.vue'

const props = defineProps({
  entry: { type: Object, required: true },
  // Empty when there is only one node to serve it.
  agent: { type: String, default: '' },
  serviceId: { type: Number, default: 0 },
  editable: { type: Boolean, default: false },
  busy: { type: Boolean, default: false }
})
const emit = defineEmits(['edit', 'remove'])
const { t } = useI18n()
const href = computed(() => publishedEntryHref(props.entry.frontend_url))
const address = computed(() => href.value)
const unavailableLabel = computed(() => {
  const safe = sanitizePluginText(props.entry.frontend_url).trim()
  if (/^https?:\/\/[^\s/:@]+:\[REDACTED\]@[^\s/@?#]+$/i.test(safe)) return safe
  return t('plugins.list.missingAddress')
})
const menuItems = computed(() => [
  { id: 'edit', label: t('plugins.detail.editEntry'), disabled: props.busy },
  { id: 'remove', label: t('plugins.detail.deleteEntry'), tone: 'danger', disabled: props.busy }
])
const { copyable, state, copy } = useCopyFeedback(address)
</script>

<template>
  <li class="plugin-http-entry" data-test="plugin-published-entry">
    <div class="plugin-http-entry__main">
      <div class="plugin-http-entry__address">
        <a v-if="href" class="plugin-http-entry__url" :href="href" target="_blank" rel="noopener noreferrer">
          <template v-for="(part, index) in breakableUrl(address)" :key="index"><wbr v-if="index" />{{ part }}</template>
          <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
        </a>
        <strong v-else class="plugin-http-entry__url entry-warning">{{ unavailableLabel }}</strong>
        <BaseButton
          v-if="copyable"
          variant="ghost"
          size="sm"
          class="plugin-entry-icon"
          data-test="plugin-copy-entry"
          :title="state === 'copied' ? t('plugins.common.copied') : t('plugins.common.copyLink')"
          :aria-label="state === 'copied' ? t('plugins.detail.entryCopied') : t('plugins.common.copyLink')"
          @click="copy"
        >
          <span :class="state === 'copied' ? 'i-ph-check' : 'i-ph-copy'" aria-hidden="true"></span>
        </BaseButton>
      </div>
      <ManualCopy v-if="state === 'error'" :text="address" />
      <div class="plugin-http-entry__meta">
        <span v-if="!entry.enabled">{{ t('plugins.common.disabled') }}</span>
        <span v-else-if="!entry.accessible" class="entry-warning">{{ t('plugins.common.notAccessible') }}</span>
        <span v-if="agent">{{ t('plugins.common.nodePrefix', { name: agent }) }}</span>
        <RouterLink
          v-if="serviceId"
          :to="`/services/${serviceId}`"
          data-test="plugin-entry-service-link"
        >
          {{ t('plugins.common.servicePrefix', { id: serviceId }) }}
        </RouterLink>
      </div>
    </div>
    <BaseActionMenu
      v-if="editable"
      :items="menuItems"
      data-test="plugin-entry-menu"
      @select="emit($event.id, entry)"
    />
  </li>
</template>

<style scoped>
.plugin-http-entry {
  display: flex;
  align-items: center;
  gap: var(--space-3);
  justify-content: space-between;
  min-width: 0;
  padding-block: var(--space-3);
}

.plugin-http-entry + .plugin-http-entry { border-top: 1px solid var(--color-border-subtle); }
.plugin-http-entry__main { min-width: 0; overflow-wrap: break-word; word-break: normal; display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
.plugin-http-entry__address, .plugin-http-entry__meta {
  display: flex;
  align-items: center;
  min-width: 0;
  gap: var(--space-1);
}

.plugin-http-entry__url {
  min-width: 0;
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-medium);
  line-height: 1.55;
  text-decoration: none;
}

.plugin-http-entry__url span { vertical-align: -0.1em; color: var(--color-text-secondary); }
.plugin-http-entry__meta {
  gap: var(--space-1) var(--space-3);
  flex-wrap: wrap;
  color: var(--color-text-secondary);
  font-size: var(--text-sm);
  line-height: 1.5;
}
.plugin-http-entry__meta > * { min-width: 0; max-width: 100%; }

.plugin-http-entry__meta a { color: var(--color-primary); text-decoration: none; }
.plugin-http-entry a:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.plugin-http-entry .plugin-entry-icon { flex-shrink: 0; color: var(--color-text-secondary); padding-inline: var(--space-2); font-size: 1rem; }
.plugin-http-entry__address .plugin-entry-icon { margin-block: -0.25rem; }
.entry-warning { color: var(--color-warning-text); }
@media (max-width: 365px) {
  .plugin-http-entry__url { font-size: var(--text-sm); }
  .plugin-http-entry__url span { display: none; }
}
</style>
