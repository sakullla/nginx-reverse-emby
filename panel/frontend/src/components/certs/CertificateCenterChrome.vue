<template>
  <PageHeader class="cert-center" :title="title" compact inline-actions>
    <template #badge>
      <InfoTip
        :label="t('infra.certCenter.hintLabel')"
        :learn-more-href="publicDomain ? DOC_LINKS.certificates : ''"
        placement="bottom"
      >
        {{ t(publicDomain ? 'infra.certCenter.publicHint' : 'infra.certCenter.internalHint') }}
        <span v-if="$slots.help" class="cert-center__shortcuts">
          <slot name="help" />
        </span>
        <RouterLink class="cert-center__switch" :to="publicDomain ? '/pki' : '/certs'">
          {{ t(publicDomain ? 'infra.certCenter.internalTab' : 'infra.certCenter.publicTab') }}
          <span class="i-ph-arrow-right" aria-hidden="true"></span>
        </RouterLink>
      </InfoTip>
    </template>
    <template v-if="$slots.actions" #actions>
      <slot name="actions" />
    </template>
  </PageHeader>
</template>

<script setup>
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { DOC_LINKS } from '../../constants/docLinks'
import InfoTip from '../base/InfoTip.vue'
import PageHeader from '../base/PageHeader.vue'
import { useI18n } from '../../i18n'

const props = defineProps({
  domain: {
    type: String,
    required: true,
    validator: value => ['public', 'internal'].includes(value)
  },
  title: { type: String, required: true }
})

const { t } = useI18n()
const publicDomain = computed(() => props.domain === 'public')
</script>

<style scoped>
.cert-center__shortcuts {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  margin-block: var(--space-2);
}

.cert-center__switch {
  display: flex;
  width: fit-content;
  align-items: center;
  gap: var(--space-1);
  margin-top: var(--space-2);
  padding-top: var(--space-2);
  border-top: 1px solid var(--color-border-subtle);
  color: var(--color-primary);
  text-decoration: none;
  font-weight: var(--font-medium);
}

.cert-center__switch:hover { text-decoration: underline; }
</style>
