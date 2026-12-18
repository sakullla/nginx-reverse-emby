import { useViewToggle } from '../../composables/useViewToggle'

// Shared helpers for the declarative filter fields used by the certificate,
// Relay listener and egress lists. A field looks like
//   { key, label, type: 'chip' | 'select' | 'multi', options: [{ value, label }] }
// where chip/select hold one string value ('' = no filter) and multi holds an
// array of values.

export function filterBaseline(field) {
  if (field?.type === 'multi') return []
  return field?.defaultValue ?? ''
}

export function isFilterActive(field, value) {
  if (field?.type === 'multi') return Array.isArray(value) && value.length > 0
  if (value === undefined || value === null) return false
  return String(value) !== String(filterBaseline(field))
}

function optionLabel(field, value) {
  const match = (field?.options || []).find((option) => String(option.value) === String(value))
  return match?.label || String(value)
}

// Active conditions as FilterToolbar chips: one chip per field, multi values
// joined. `separator` joins the field label and its values.
export function buildFilterChips(fields, values, { separator = '：', joiner = '、' } = {}) {
  const chips = []
  for (const field of fields || []) {
    const value = values?.[field.key]
    if (!isFilterActive(field, value)) continue
    const list = Array.isArray(value) ? value : [value]
    chips.push({
      key: field.key,
      label: `${field.label}${separator}${list.map((item) => optionLabel(field, item)).join(joiner)}`
    })
  }
  return chips
}

// Locale punctuation for chip labels and "active filters" sentences.
export function filterPunctuation(locale) {
  const english = String(locale || '').toLowerCase().startsWith('en')
  return english
    ? { separator: ': ', joiner: ', ', clause: '; ' }
    : { separator: '：', joiner: '、', clause: '；' }
}

// Lists default to compact rows; a stored card/list choice is kept.
export function useListFirstView(pageKey) {
  let stored = null
  try {
    stored = window.localStorage.getItem(`view:${pageKey}`)
  } catch {
    stored = null
  }
  const { view } = useViewToggle(pageKey)
  if (stored == null) view.value = 'list'
  return { view }
}
