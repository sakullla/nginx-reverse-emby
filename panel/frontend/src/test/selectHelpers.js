import { nextTick } from 'vue'

/**
 * Shared test helpers for interacting with teleported or inline BaseSelect
 * controls in Vitest / Vue Test Utils specs.
 */
export function findSelectTrigger(wrapper, selector = '.base-select__trigger') {
  const match = wrapper.find(selector)
  if (!match.exists()) {
    throw new Error(`BaseSelect trigger not found for selector: ${selector}`)
  }
  if (match.element.tagName === 'BUTTON') return match
  const nested = match.find('.base-select__trigger')
  if (nested.exists()) return nested
  return match
}

export function getSelectListbox(triggerOrWrapper) {
  const triggerEl = triggerOrWrapper?.element || triggerOrWrapper
  const controlsId = triggerEl?.getAttribute?.('aria-controls')
  if (controlsId) {
    return document.getElementById(controlsId)
  }
  return document.body.querySelector('[role="listbox"]')
}

export async function openSelect(wrapper, selector = '.base-select__trigger') {
  const trigger = findSelectTrigger(wrapper, selector)
  if (trigger.attributes('aria-expanded') !== 'true') {
    await trigger.trigger('click')
    await nextTick()
  }
  return getSelectListbox(trigger)
}

export async function getSelectOptions(wrapper, selector = '.base-select__trigger') {
  const listbox = await openSelect(wrapper, selector)
  if (!listbox) return []
  return Array.from(listbox.querySelectorAll('[role="option"]')).map((element) => ({
    value: element.getAttribute('data-value') ?? '',
    label: (element.textContent || '').trim(),
    selected: element.getAttribute('aria-selected') === 'true',
    disabled: element.getAttribute('aria-disabled') === 'true',
    element,
  }))
}

export async function selectOption(wrapper, selector, valueOrLabel) {
  const trigger = findSelectTrigger(wrapper, selector)
  const listbox = await openSelect(wrapper, selector)
  if (!listbox) {
    throw new Error(`BaseSelect listbox did not open for selector: ${selector}`)
  }
  const target = String(valueOrLabel)
  const options = Array.from(listbox.querySelectorAll('[role="option"]'))
  const hit = options.find((el) => el.getAttribute('data-value') === target)
    || options.find((el) => (el.textContent || '').trim() === target)
  if (!hit) {
    const available = options.map((el) => `${el.getAttribute('data-value')}:${(el.textContent || '').trim()}`).join(', ')
    throw new Error(`BaseSelect option "${target}" not found (available: ${available})`)
  }
  hit.click()
  await nextTick()
  return trigger
}

export function getSelectValue(wrapper, selector = '.base-select__trigger') {
  const trigger = findSelectTrigger(wrapper, selector)
  return trigger.attributes('data-value') ?? ''
}

export function getSelectLabel(wrapper, selector = '.base-select__trigger') {
  const trigger = findSelectTrigger(wrapper, selector)
  const valueEl = trigger.find('.base-select__value')
  return valueEl.exists() ? valueEl.text().trim() : trigger.text().trim()
}
