<template>
  <span :class="iconClass" aria-hidden="true"></span>
</template>

<script setup>
import { computed } from 'vue'

// Keep Phosphor icon class names statically inside a .vue SFC so UnoCSS
// extracts them during dev and production builds (plain .js files are skipped).
const CHANNEL_TYPE_ICONS = {
  webhook: 'i-ph-webhooks-logo',
  telegram: 'i-ph-paper-plane-tilt',
  smtp: 'i-ph-envelope-simple',
  bark: 'i-ph-bell-ringing'
}

const WEBHOOK_PRESET_ICONS = {
  generic: 'i-ph-code',
  feishu: 'i-ph-chats-circle',
  dingtalk: 'i-ph-paper-plane-right',
  wecom: 'i-ph-chat-teardrop-text',
  discord: 'i-ph-discord-logo',
  slack: 'i-ph-slack-logo',
  ntfy: 'i-ph-bell-simple-ringing'
}

const props = defineProps({
  type: { type: String, default: '' },
  preset: { type: String, default: '' }
})

const iconClass = computed(() => {
  if (props.preset) {
    return WEBHOOK_PRESET_ICONS[props.preset] || 'i-ph-code'
  }
  return CHANNEL_TYPE_ICONS[props.type] || 'i-ph-bell'
})
</script>
