<template>
  <SectionCard class="authority" :title="t('infra.pki.authoritiesTitle')">
    <template #actions>
      <BaseButton variant="secondary" size="sm" @click="$emit('rotate-ca')">{{ t('infra.pki.rotateCaBtn') }}</BaseButton>
      <BaseButton variant="ghost" size="sm" class="authority__emergency" @click="$emit('emergency-ca')">
        {{ t('infra.pki.emergencyCaBtn') }}
      </BaseButton>
    </template>
    <slot />
    <ul v-if="authorities.length" class="authority__list" :aria-label="t('infra.pki.authoritiesAria')">
      <li v-for="authority in authorities" :key="authority.id" data-test="authority-row">
        <details>
          <summary>
            <strong>{{ t('infra.pki.authorityGeneration', { generation: authority.generation }) }}</strong>
            <PkiStatusBadge :status="authority.status" :label="authorityStatusLabel(authority.status)" />
            <span class="authority__date">{{ t('infra.pki.authorityValidUntil', { date: formatDay(authority.not_after) }) }}</span>
            <span class="i-ph-caret-down" aria-hidden="true"></span>
          </summary>
          <dl class="authority__facts">
            <dt>ID</dt>
            <dd><code>{{ authority.id }}</code></dd>
            <template v-if="authority.fingerprint_sha256">
              <dt>{{ t('infra.pki.identityTechFingerprint') }}</dt>
              <dd>
                <code>{{ authority.fingerprint_sha256 }}</code>
                <CopyButton :value="authority.fingerprint_sha256" :label="t('infra.pki.copyFingerprint')" />
              </dd>
            </template>
            <dt>{{ t('infra.pki.identityTechValidity') }}</dt>
            <dd>{{ formatDate(authority.not_before) }} → {{ formatDate(authority.not_after) }}</dd>
          </dl>
        </details>
      </li>
    </ul>
    <p v-else class="authority__empty">{{ t('infra.pki.authoritiesEmpty') }}</p>
  </SectionCard>
</template>

<script setup>
import BaseButton from '../base/BaseButton.vue'
import SectionCard from '../base/SectionCard.vue'
import CopyButton from '../common/CopyButton.vue'
import PkiStatusBadge from './PkiStatusBadge.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  authorities: { type: Array, default: () => [] },
  authorityStatusLabel: { type: Function, required: true },
  formatDate: { type: Function, required: true }
})

defineEmits(['rotate-ca', 'emergency-ca'])
const { locale, t } = useI18n()

function formatDay(value) {
  if (!value) return '—'
  const parsed = new Date(value)
  if (Number.isNaN(parsed.getTime())) return props.formatDate(value)
  return parsed.toLocaleDateString(locale.value)
}
</script>

<style scoped>
.authority .authority__emergency { color: var(--color-danger-text); }
.authority__list { margin: 0; padding: 0; list-style: none; }
.authority__list li { border-top: 1px solid var(--color-border-subtle); }
.authority summary {
  display: grid;
  align-items: center;
  grid-template-columns: minmax(7rem, 1fr) 1fr auto 1rem;
  gap: var(--space-2);
  padding-block: var(--space-3);
  font-size: var(--text-sm);
  cursor: pointer;
  list-style: none;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}

.authority summary:hover { color: var(--color-primary); }
.authority summary::-webkit-details-marker { display: none; }
.authority summary strong { font-weight: var(--font-semibold); }
.authority details[open] .i-ph-caret-down { transform: rotate(180deg); }
.authority__empty, .authority__date {
  margin: 0;
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.authority__facts {
  display: grid;
  grid-template-columns: auto minmax(0, 1fr);
  gap: var(--space-2) var(--space-4);
  margin: 0 0 var(--space-3);
  font-size: var(--text-sm);
  color: var(--color-text-secondary);
}
.authority__facts dd {
  display: flex;
  align-items: center;
  gap: var(--space-1);
  margin: 0;
  color: var(--color-text-primary);
  overflow-wrap: anywhere;
}
.authority__facts code { font-size: var(--text-xs); }
@media (max-width: 520px) {
  .authority summary { grid-template-columns: 1fr auto 1rem; }
  .authority__date { grid-area: 2 / 1 / auto / -1; font-size: var(--text-xs); }
  .authority__facts { gap: var(--space-2); }
}
</style>
