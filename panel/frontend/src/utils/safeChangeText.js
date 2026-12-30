// Never include URL credentials, queries or fragments in previews of a
// configuration change or in the language used to describe a failed probe.
export function safeChangeText(value) {
  return String(value ?? '').trim().replace(/(https?:\/\/)[^/\s?#]+@/gi, '$1…@').replace(/[?#][^\s]*/g, '…')
}
