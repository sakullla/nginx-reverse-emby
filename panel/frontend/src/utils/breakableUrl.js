import { softBreakParts } from './softBreak.js'

/**
 * Split a hostname/URL into segments that end at wrap-friendly punctuation
 * (`.`, `/`, `:` and similar), keeping short TLDs and 1-3 char tail segments
 * attached to their preceding segment so they do not wrap as orphan lines.
 * Render as text with `<wbr>` between segments; never via v-html, so the
 * value stays escaped.
 *
 * @param {unknown} value
 * @returns {string[]}
 */
export function breakableUrl(value) {
  return softBreakParts(value)
}
