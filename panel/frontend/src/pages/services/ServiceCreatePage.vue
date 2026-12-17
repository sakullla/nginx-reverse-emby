<template>
  <div class="service-create-page" data-testid="service-create-page">
    <PageHeader :title="t('serviceShell.create.title')" :description="t('serviceShell.create.description')">
      <template #eyebrow>
        <RouterLink class="service-create-page__back" :to="{ name: 'services' }">← {{ t('serviceShell.backToList') }}</RouterLink>
      </template>
    </PageHeader>

    <BaseCard :hover="false" padding="lg">
      <BaseStepper :steps="steps" :current="0" />
      <BaseCallout class="service-create-page__note" tone="info" :title="t('serviceShell.create.pendingTitle')">
        {{ t('serviceShell.create.pendingBody') }}
      </BaseCallout>
    </BaseCard>
  </div>
</template>

<script setup>
// Placeholder owned by the shell task; the creation wizard replaces this file.
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import PageHeader from '../../components/base/PageHeader.vue'
import BaseCard from '../../components/base/BaseCard.vue'
import BaseStepper from '../../components/base/BaseStepper.vue'
import BaseCallout from '../../components/base/BaseCallout.vue'
import { useI18n } from '../../i18n'

const { t } = useI18n()

const steps = computed(() => ['type', 'backend', 'entry', 'https', 'confirm'].map((id) => ({
  id,
  label: t(`serviceShell.create.steps.${id}`),
})))
</script>

<style scoped>
.service-create-page__back {
  color: var(--color-text-tertiary);
  text-decoration: none;
}

.service-create-page__back:hover {
  color: var(--color-text-primary);
}

.service-create-page__note {
  margin-top: var(--space-6);
}
</style>
