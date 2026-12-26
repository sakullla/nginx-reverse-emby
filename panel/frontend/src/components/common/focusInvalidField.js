import { nextTick } from 'vue'

// Keep the field and its explanation above the fixed actions on short screens.
export async function focusInvalidField(root) {
  await nextTick()
  const field = root?.querySelector('[aria-invalid="true"]')
  if (!field) return
  const group = field.closest('.form-group')
  const body = field.closest('.resource-form__body')
  const target = group && body && group.offsetHeight <= body.clientHeight ? group : field
  target.scrollIntoView?.({ block: 'center' })
  field.focus?.({ preventScroll: true })
  return field
}
