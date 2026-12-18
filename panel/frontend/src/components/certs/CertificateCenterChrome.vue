<template>
  <header class="cert-center">
    <PageHeader
      :title="title"
      :description="subtitle"
      class="cert-center__header"
    >
      <template v-if="$slots.actions" #actions>
        <slot name="actions" />
      </template>
    </PageHeader>

    <div class="cert-center__nav">
      <BaseTabs
        class="cert-center__tabs"
        :tabs="tabs"
        :model-value="activeDomain"
        @update:model-value="onDomainChange"
      />
      <InfoTip
        class="cert-center__hint"
        :label="t('infra.certCenter.hintLabel')"
        :content="activeDomain === 'public' ? t('infra.certCenter.publicHint') : t('infra.certCenter.internalHint')"
        placement="bottom"
      />
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BaseTabs from '../base/BaseTabs.vue'
import InfoTip from '../base/InfoTip.vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

// Certificate center page chrome: one compact header plus the public /
// internal domain tabs. The domain explanation lives behind an InfoTip.
const props = defineProps({
  domain: {
    type: String,
    required: true,
    validator: (value) => ['public', 'internal'].includes(value),
  },
  title: {
    type: String,
    required: true,
  },
  subtitle: {
    type: String,
    default: '',
  },
})

const router = useRouter()
const { t } = useI18n()

const tabs = computed(() => [
  { id: 'public', label: t('infra.certCenter.publicTab') },
  { id: 'internal', label: t('infra.certCenter.internalTab') },
])

const activeDomain = computed(() => props.domain)

function onDomainChange(next) {
  if (next === props.domain) return
  router.push(next === 'internal' ? '/pki' : '/certs')
}
</script>

<style scoped>
.cert-center {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  margin-bottom: var(--space-4);
}

.cert-center__header {
  margin-bottom: 0;
}

.cert-center__nav {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
}

.cert-center__tabs {
  flex: 1 1 auto;
  margin: 0;
  min-width: 0;
}

.cert-center__hint {
  flex-shrink: 0;
}
</style>
