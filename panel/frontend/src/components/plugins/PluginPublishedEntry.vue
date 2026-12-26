<script setup>
import { computed } from 'vue'
import { useI18n } from '../../i18n'
import { sanitizePluginText } from '../../api/pluginSecurity'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import BaseButton from '../base/BaseButton.vue'
import ManualCopy from '../common/ManualCopy.vue'

const props = defineProps({
  entry: { type: Object, required: true },
  agent: { type: String, required: true },
  serviceId: { type: Number, default: 0 },
  editable: { type: Boolean, default: false },
  busy: { type: Boolean, default: false }
})
const emit = defineEmits(['edit', 'remove'])
const { t } = useI18n()
const address = computed(() => sanitizePluginText(props.entry.frontend_url).trim())
const href = computed(() => {
  if (!/^https?:\/\//i.test(address.value) || address.value.includes('[REDACTED]')) return ''
  try {
    const url = new URL(address.value)
    return url.username || url.password ? '' : address.value
  } catch {
    return ''
  }
})
const { copyable, state, copy } = useCopyFeedback(address)
</script>

<template>
  <li class="plugin-http-entry" data-test="plugin-published-entry">
    <div class="plugin-http-entry__main">
      <div class="plugin-http-entry__address">
        <a v-if="href" class="plugin-http-entry__url" :href="href" target="_blank" rel="noopener noreferrer">
          {{ address }}
          <span class="i-ph-arrow-square-out" aria-hidden="true"></span>
        </a>
        <strong v-else class="plugin-http-entry__url">{{ address || '—' }}</strong>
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
        <span v-else :class="entry.accessible ? 'entry-ok' : 'entry-warning'">
          {{ entry.accessible ? t('plugins.common.accessible') : t('plugins.common.notAccessible') }}
        </span>
        <span>{{ t('plugins.common.nodePrefix', { name: agent }) }}</span>
        <RouterLink
          v-if="serviceId"
          :to="`/services/${serviceId}`"
          data-test="plugin-entry-service-link"
        >
          {{ t('plugins.common.servicePrefix', { id: serviceId }) }}
        </RouterLink>
      </div>
    </div>
    <div v-if="editable" class="plugin-http-entry__actions">
      <BaseButton
        variant="ghost"
        size="sm"
        data-test="plugin-edit-entry"
        :disabled="busy"
        @click="emit('edit', entry)"
      >
        {{ t('plugins.detail.editEntry') }}
      </BaseButton>
      <BaseButton
        variant="ghost"
        size="sm"
        class="plugin-entry-icon plugin-entry-delete"
        data-test="plugin-delete-entry"
        :disabled="busy"
        :title="t('plugins.detail.deleteEntry')"
        :aria-label="t('plugins.detail.deleteEntry')"
        @click="emit('remove', entry)"
      >
        <span class="i-ph-trash" aria-hidden="true"></span>
      </BaseButton>
    </div>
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
.plugin-http-entry:last-child { padding-bottom: 0; }
.plugin-http-entry__main { min-width: 0; overflow-wrap: anywhere; display: grid; gap: var(--space-2); }
.plugin-http-entry__address, .plugin-http-entry__actions, .plugin-http-entry__meta {
  display: flex;
  align-items: center;
  gap: var(--space-1);
}

.plugin-http-entry__url {
  color: var(--color-text-primary);
  font-size: var(--text-base);
  font-weight: var(--font-semibold);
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

.plugin-http-entry__meta a { color: var(--color-primary); text-decoration: none; }
.plugin-http-entry a:hover { color: var(--color-primary); text-decoration: underline; text-underline-offset: 3px; }
.plugin-http-entry__actions { flex: none; }
.plugin-http-entry .plugin-entry-icon { color: var(--color-text-secondary); padding-inline: var(--space-2); font-size: 1rem; }
.plugin-http-entry__address .plugin-entry-icon { margin-block: -0.25rem; }
.plugin-http-entry .plugin-entry-delete:hover { color: var(--color-danger); }
.entry-ok { color: var(--color-success); }
.entry-warning { color: var(--color-warning); }

@container plugin-content (max-width: 540px) {
  .plugin-http-entry { display: grid; grid-template-columns: minmax(0, 1fr); gap: var(--space-1); }
  .plugin-http-entry__address { justify-content: space-between; }
  .plugin-http-entry__actions { justify-content: flex-end; }
  .plugin-http-entry__meta { font-size: var(--text-xs); }
}
</style>
