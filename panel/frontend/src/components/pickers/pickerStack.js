// Open pickers, innermost last. A picker opened inside another picker's
// panel (the node filter of RelayListenerPicker) sits above its parent: the
// parent ignores pointer events inside it and stacks its layer below it.
const stack = []

export function pushPicker(entry) {
  removePicker(entry)
  stack.push(entry)
  return stack.length - 1
}

export function removePicker(entry) {
  const index = stack.indexOf(entry)
  if (index >= 0) stack.splice(index, 1)
}

/** True when target lies inside a picker opened after `entry`. */
export function insideNestedPicker(entry, target) {
  const index = stack.indexOf(entry)
  if (index < 0) return false
  for (let next = index + 1; next < stack.length; next += 1) {
    if (stack[next].contains(target)) return true
  }
  return false
}

/** Test helper. */
export function resetPickerStack() {
  stack.length = 0
}
