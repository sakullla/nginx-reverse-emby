<template>
  <template v-for="(part, index) in parts" :key="index">
    <mark v-if="part.match">{{ part.text }}</mark>
    <template v-else-if="breakable">
      <template v-for="(text, i) in breakableUrl(part.text)" :key="i"><wbr v-if="i" />{{ text }}</template>
    </template>
    <template v-else>{{ part.text }}</template>
  </template>
</template>

<script setup>
import { computed } from 'vue'
import { breakableUrl } from '../../utils/breakableUrl.js'

const props = defineProps({
  value: { type: [String, Number], default: '' },
  query: { type: String, default: '' },
  breakable: Boolean
})

// Keep matches literal and render the log as text. Never let a repeated
// one-letter match create an unbounded number of DOM nodes for a long line.
const parts = computed(() => {
  const value = String(props.value ?? '')
  const term = props.query.trim()
  if (!term || term.length > 256) return [{ text: value }]
  const literal = term.replace(/[.*+?^$|[\]\\(){}]/g, '\\$&')
  const result = []
  let start = 0
  for (const match of value.matchAll(new RegExp(literal, 'giu'))) {
    if (match.index > start) result.push({ text: value.slice(start, match.index) })
    result.push({ text: match[0], match: true })
    start = match.index + match[0].length
    if (result.length >= 64) break
  }
  if (start < value.length) result.push({ text: value.slice(start) })
  return result
})
</script>

<style scoped>
mark {
  color: var(--color-warning-text);
  background: var(--color-warning-soft);
  border-radius: 2px;
  box-shadow: inset 0 -1px var(--color-warning-solid);
  font: inherit;
}
</style>
