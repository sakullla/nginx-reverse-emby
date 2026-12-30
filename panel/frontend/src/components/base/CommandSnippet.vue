<template>
  <div
    class="cmd-snippet"
    :class="{
      'cmd-snippet--compact': compact,
      'cmd-snippet--sensitive': sensitive,
      'cmd-snippet--wrap': wrap,
    }"
    data-testid="command-snippet"
  >
    <div v-if="label && !sensitive" class="cmd-snippet__header">
      <span class="cmd-snippet__label">{{ label }}</span>
    </div>
    <div class="cmd-snippet__row">
      <div v-if="sensitive" class="cmd-snippet__target">
        <span class="i-ph-terminal-window" aria-hidden="true"></span>
        <span>{{ label }}</span>
      </div>
      <template v-else>
        <span v-if="prompt" class="cmd-snippet__prompt" aria-hidden="true">{{ prompt }}</span>
        <code class="cmd-snippet__code" :title="command">{{ command }}</code>
      </template>
      <button
        type="button"
        class="cmd-snippet__copy"
        :class="{ 'cmd-snippet__copy--copied': state === 'copied' }"
        :aria-label="buttonLabel"
        :title="buttonLabel"
        :disabled="!copyable"
        :data-state="state"
        data-testid="command-snippet-copy"
        @click="handleCopy"
      >
        <span :class="state === 'copied' ? 'i-ph-check-bold' : 'i-ph-copy'" aria-hidden="true"></span>
        <span v-if="!compact" class="cmd-snippet__copy-text">
          {{ state === 'copied' ? t('ui.copy.copied') : sensitive ? t('ui.copy.copyCommand') : t('ui.copy.copy') }}
        </span>
      </button>
    </div>
    <template v-if="sensitive">
      <div class="cmd-snippet__privacy">
        <span>{{ privacyHint || t('ui.copy.commandPrivacy') }}</span>
        <button
          type="button"
          class="cmd-snippet__toggle"
          :aria-expanded="revealed"
          :aria-controls="revealed ? codeId : undefined"
          data-testid="command-snippet-toggle"
          @click="toggleReveal"
        >
          <span :class="revealed ? 'i-ph-eye-slash' : 'i-ph-eye'" aria-hidden="true"></span>
          {{ t(revealed ? 'ui.copy.hideCommand' : 'ui.copy.showCommand') }}
        </button>
      </div>
      <div v-if="revealed" :id="codeId" class="cmd-snippet__expanded">
        <span v-if="prompt" class="cmd-snippet__prompt" aria-hidden="true">{{ prompt }}</span>
        <code
          ref="code"
          class="cmd-snippet__code"
          tabindex="0"
          @focus="selectCommand"
          @keydown.ctrl.a.prevent="selectCommand"
          @keydown.meta.a.prevent="selectCommand"
        >{{ command }}</code>
      </div>
    </template>
    <span :class="sensitive && state === 'error' ? 'cmd-snippet__error' : 'visually-hidden'" aria-live="polite">{{ announcement }}</span>
  </div>
</template>

<script setup>
import { computed, nextTick, ref, useId, watch } from 'vue'
import { useCopyFeedback } from '../../composables/useCopyFeedback'
import { useI18n } from '../../i18n'

const props = defineProps({
  command: { type: String, required: true },
  label: { type: String, default: '' },
  prompt: { type: String, default: '$' },
  compact: { type: Boolean, default: false },
  sensitive: Boolean,
  privacyHint: { type: String, default: '' },
  beforeCopy: { type: Function, default: null },
  wrap: { type: Boolean, default: false },
})

const emit = defineEmits(['copied', 'error'])
const { t } = useI18n()

const codeId = 'command-' + useId()
const code = ref(null)
const revealed = ref(false)
const text = computed(() => String(props.command || ''))
const { state, copyable, copy } = useCopyFeedback(text)
watch(text, () => { revealed.value = false }, { flush: 'sync' })

const buttonLabel = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  if (props.sensitive) return t('ui.copy.copyCommand')
  return props.label ? t('ui.copy.copyNamed', { name: props.label }) : t('ui.copy.copy')
})
const announcement = computed(() => {
  if (state.value === 'copied') return t('ui.copy.copied')
  if (state.value === 'error') return t(props.sensitive && !revealed.value ? 'ui.copy.revealToCopy' : 'ui.copy.failed')
  return ''
})

function selectCommand() {
  if (code.value) window.getSelection()?.selectAllChildren(code.value)
}

async function toggleReveal() {
  if (!revealed.value && props.beforeCopy?.() === false) return
  revealed.value = !revealed.value
  if (!revealed.value || state.value !== 'error') return
  await nextTick()
  code.value?.focus()
}

async function handleCopy() {
  if (props.beforeCopy?.() === false) return
  const result = await copy()
  if (!result) return
  if (result.ok) {
    // Enrollment commands stay out of attributes, event payloads and logs.
    if (props.sensitive) emit('copied')
    else emit('copied', result.value)
  } else {
    if (props.sensitive) emit('error')
    else emit('error', result.error)
    if (revealed.value) code.value?.focus()
  }
}
</script>

<style scoped>
.cmd-snippet {
  display: flex;
  flex-direction: column;
  min-width: 0;
  max-width: 100%;
  border: 1px solid var(--color-border-subtle);
  border-radius: var(--radius-lg);
  background: var(--color-bg-subtle);
  overflow: hidden;
  box-sizing: border-box;
}

.cmd-snippet__header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: var(--space-1-5) var(--space-3);
  border-bottom: 1px solid var(--color-border-subtle);
  background: transparent;
}

.cmd-snippet__label {
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  color: var(--color-text-tertiary);
}

.cmd-snippet__row {
  display: flex;
  align-items: center;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2) var(--space-2) var(--space-2) var(--space-3);
}

.cmd-snippet--compact .cmd-snippet__row {
  padding: var(--space-1) var(--space-1-5) var(--space-1) var(--space-2-5);
}

.cmd-snippet__prompt {
  color: var(--color-primary);
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  font-weight: var(--font-semibold);
  user-select: none;
  flex-shrink: 0;
}

.cmd-snippet__code {
  flex: 1 1 auto;
  min-width: 0;
  overflow-x: auto;
  white-space: nowrap;
  font-family: var(--font-mono);
  font-size: var(--text-xs);
  line-height: 1.5;
  color: var(--color-text-primary);
  scrollbar-width: thin;
  user-select: all;
}

.cmd-snippet--wrap .cmd-snippet__row {
  align-items: flex-start;
}

.cmd-snippet--wrap .cmd-snippet__prompt {
  line-height: 1.5;
  padding-top: 0.25rem;
}

.cmd-snippet--wrap .cmd-snippet__code {
  white-space: pre-wrap;
  word-break: break-all;
  overflow-x: visible;
  padding: 0.25rem 0;
}

.cmd-snippet__copy {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: var(--space-1);
  min-height: 1.75rem;
  padding: 0 var(--space-2);
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: var(--text-xs);
  font-weight: var(--font-medium);
  cursor: pointer;
  flex-shrink: 0;
  transition:
    background-color var(--duration-fast) var(--ease-default),
    border-color var(--duration-fast) var(--ease-default),
    color var(--duration-fast) var(--ease-default);
}

.cmd-snippet--compact .cmd-snippet__copy {
  width: 1.75rem;
  padding: 0;
}

.cmd-snippet__copy:hover:not(:disabled) {
  background: var(--color-bg-hover);
  color: var(--color-text-primary);
}

.cmd-snippet__copy:focus-visible {
  outline: none;
  box-shadow: var(--shadow-focus);
}

.cmd-snippet__copy--copied,
.cmd-snippet__copy--copied:hover:not(:disabled) {
  border-color: var(--color-success-border);
  background: var(--color-success-soft);
  color: var(--color-success-text);
}

.cmd-snippet__copy:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

/* Commands with secrets keep one fixed, neutral dark surface in every theme. */
.cmd-snippet--sensitive {
  container: snippet / inline-size;
  background: #1d1d1c;
  border-color: #3a3a37;
  color: #f0f0ed;
}
.cmd-snippet--sensitive .cmd-snippet__row {
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4) var(--space-2);
  flex-wrap: wrap;
}
.cmd-snippet__target {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  font: var(--font-medium) var(--text-sm) var(--font-mono);
  min-width: 0;
  overflow-wrap: anywhere;
}
.cmd-snippet__target > [aria-hidden] { color: #aeaea8; font-size: 1.25rem; flex-shrink: 0; }
.cmd-snippet--sensitive .cmd-snippet__copy {
  min-height: 2.375rem;
  padding: var(--space-1-5) var(--space-3);
  gap: var(--space-1-5);
  background: #ededea;
  color: #1c1c1a;
  font-size: var(--text-sm);
  font-weight: var(--font-semibold);
  border: 0;
  border-radius: var(--radius-control);
}
.cmd-snippet--sensitive .cmd-snippet__copy:hover:not(:disabled) { color: #1c1c1a; background: #ffffff; }
.cmd-snippet--sensitive .cmd-snippet__copy--copied,
.cmd-snippet--sensitive .cmd-snippet__copy--copied:hover:not(:disabled) { background: #c9ecd6; color: #0f4a2d; }
.cmd-snippet__privacy, .cmd-snippet__error {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: var(--space-1) var(--space-2);
  flex-wrap: wrap;
  min-width: 0;
  padding: 0 var(--space-4) var(--space-2);
  font-size: var(--text-xs);
  color: #c6c6c1;
}
.cmd-snippet__toggle {
  display: inline-flex;
  align-items: center;
  gap: var(--space-1-5);
  margin-left: auto;
  min-height: 2rem;
  color: #e4e4df;
  font: inherit;
  font-weight: var(--font-medium);
  padding: 0;
  background: transparent;
  border: 0;
  border-radius: var(--radius-sm);
  cursor: pointer;
}
.cmd-snippet__toggle:hover { color: #fff; text-decoration: underline; text-underline-offset: 3px; }
.cmd-snippet--sensitive :is(button, code):focus-visible { outline: 2px solid #f0f0ed; outline-offset: 2px; }
.cmd-snippet__error { color: #eeb45c; }
.cmd-snippet__expanded {
  display: flex;
  align-items: flex-start;
  gap: var(--space-2);
  min-width: 0;
  padding: var(--space-2) var(--space-4) var(--space-3);
  border-top: 1px solid #3a3a37;
  background: #161615;
}
.cmd-snippet__expanded .cmd-snippet__prompt { color: #a0a09a; }
.cmd-snippet__expanded .cmd-snippet__code {
  color: #f0f0ed;
  overflow-wrap: anywhere;
  word-break: normal;
  white-space: pre-wrap;
}
@container snippet (width < 24rem) {
  .cmd-snippet--sensitive .cmd-snippet__row { padding: var(--space-3); }
  .cmd-snippet__privacy, .cmd-snippet__error, .cmd-snippet__expanded { padding-inline: var(--space-3); }
  .cmd-snippet--sensitive .cmd-snippet__copy { flex-grow: 1; }
  .cmd-snippet__toggle { min-height: 2.25rem; }
}
@container snippet (width < 19rem) {
  .cmd-snippet--sensitive .cmd-snippet__copy { flex-basis: 100%; }
}
</style>
