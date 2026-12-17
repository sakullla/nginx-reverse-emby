<template>
  <div class="help-entry">
    <BaseButton
      variant="secondary"
      size="sm"
      data-testid="help-entry-btn"
      :aria-expanded="drawerOpen ? 'true' : 'false'"
      aria-haspopup="dialog"
      @click="drawerOpen = true"
    >
      <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
        <circle cx="12" cy="12" r="10" />
        <path d="M9.09 9a3 3 0 0 1 5.83 1c0 2-3 3-3 3" />
        <line x1="12" y1="17" x2="12.01" y2="17" />
      </svg>
      <span>{{ t('help.buttonLabel') }}</span>
    </BaseButton>

    <HelpDrawer
      v-model="drawerOpen"
      :completed-steps="completedSteps"
      @reopen-onboarding="emit('reopen-onboarding')"
    />
  </div>
</template>

<script setup>
import { ref } from 'vue'
import BaseButton from '../base/BaseButton.vue'
import HelpDrawer from './HelpDrawer.vue'
import { useI18n } from '../../i18n'

defineProps({
  completedSteps: { type: Number, default: null }
})

const emit = defineEmits(['reopen-onboarding'])

const { t } = useI18n()
const drawerOpen = ref(false)
</script>

<style scoped>
.help-entry {
  display: inline-flex;
  align-items: center;
}
</style>
