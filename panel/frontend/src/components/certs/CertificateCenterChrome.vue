<template>
  <header class="cert-center">
    <PageHeader
      :eyebrow="t('infra.certCenter.eyebrow')"
      :title="title"
      :description="subtitle"
      compact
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
      <BaseCallout
        class="cert-center__callout"
        tone="neutral"
        compact
      >
        {{ activeDomain === 'public' ? t('infra.certCenter.publicHint') : t('infra.certCenter.internalHint') }}
      </BaseCallout>
    </div>
  </header>
</template>

<script setup>
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import BaseCallout from '../base/BaseCallout.vue'
import BaseTabs from '../base/BaseTabs.vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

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
  flex-direction: column;
  gap: var(--space-2-5);
}

.cert-center__tabs {
  margin: 0;
}

.cert-center__callout {
  margin: 0;
}
</style>
