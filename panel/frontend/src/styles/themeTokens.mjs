// Token parsing and WCAG contrast helpers for styles/themes.css.
// Used by the token tests (context/ThemeContext.test.mjs); pure functions,
// no DOM and no file access, so they never enter the app bundle by import.
export const AA = 4.5

function blockBody(css, selector) {
  const start = css.indexOf(`${selector} {`)
  if (start < 0) throw new Error(`missing block ${selector}`)
  const open = css.indexOf('{', start)
  const close = css.indexOf('\n}', open)
  return css.slice(open + 1, close)
}

function declarations(body) {
  const out = {}
  const re = /(--[a-z0-9-]+)\s*:\s*([^;]+);/gi
  let match
  while ((match = re.exec(body))) out[match[1]] = match[2].trim()
  return out
}

/**
 * Parse themes.css into token maps. `tokens(scheme, accent)` merges the base
 * block, the scheme block and the accent block like the cascade does.
 */
export function parseThemeTokens(source) {
  // Windows checkouts (core.autocrlf) turn themes.css into CRLF; the block
  // lookups below match on '\n', so normalise line endings first.
  const css = String(source).replace(/\r\n?/g, '\n')
  const base = declarations(blockBody(css, '[data-theme]'))
  const schemes = {
    light: declarations(blockBody(css, '[data-theme="light"]')),
    dark: declarations(blockBody(css, '[data-theme="dark"]'))
  }
  const accentBlock = (scheme, accent) => declarations(
    blockBody(css, `[data-theme="${scheme}"][data-accent="${accent}"],\n:where([data-accent="${accent}"]) [data-theme="${scheme}"]`)
  )
  return {
    accentBlock,
    tokens: (scheme, accent) => ({ ...base, ...schemes[scheme], ...(accent ? accentBlock(scheme, accent) : {}) })
  }
}

export function resolve(map, value, depth = 0) {
  if (depth > 10) throw new Error(`var() cycle at ${value}`)
  const v = String(value).trim()
  const ref = /^var\((--[a-z0-9-]+)(?:\s*,\s*(.+))?\)$/i.exec(v)
  if (!ref) return v
  const next = map[ref[1]] ?? ref[2]
  if (next == null) throw new Error(`unresolved ${ref[1]}`)
  return resolve(map, next, depth + 1)
}

export function parseColor(value) {
  const v = value.trim().toLowerCase()
  let m = /^#([0-9a-f]{6})$/.exec(v)
  if (m) return { rgb: [0, 2, 4].map((i) => parseInt(m[1].slice(i, i + 2), 16)), a: 1 }
  m = /^#([0-9a-f]{3})$/.exec(v)
  if (m) return { rgb: m[1].split('').map((c) => parseInt(c + c, 16)), a: 1 }
  m = /^rgba?\(\s*([\d.]+)[,\s]+([\d.]+)[,\s]+([\d.]+)(?:\s*[,/]\s*([\d.]+))?\s*\)$/.exec(v)
  if (m) return { rgb: [Number(m[1]), Number(m[2]), Number(m[3])], a: m[4] == null ? 1 : Number(m[4]) }
  throw new Error(`unsupported colour ${value}`)
}

function over(fg, bg) {
  if (fg.a >= 1) return fg.rgb
  return fg.rgb.map((c, i) => c * fg.a + bg[i] * (1 - fg.a))
}

function luminance(rgb) {
  const [r, g, b] = rgb.map((c) => {
    const s = c / 255
    return s <= 0.03928 ? s / 12.92 : ((s + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function ratio(a, b) {
  const la = luminance(a)
  const lb = luminance(b)
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** Opaque RGB of a token, composited over `under` (an opaque token) when translucent. */
export function rgbOf(map, token, under = '--color-bg-surface') {
  const color = parseColor(resolve(map, `var(${token})`))
  if (color.a >= 1) return color.rgb
  return over(color, rgbOf(map, under))
}

export function contrast(map, fgToken, bgToken, under) {
  return ratio(rgbOf(map, fgToken, under), rgbOf(map, bgToken, under))
}

/** Extract every colour stop (#rgb, #rrggbb, rgb(), rgba()) from a CSS gradient string. */
export function extractGradientColors(value) {
  const matches = String(value).match(/#[0-9a-f]{6}\b|#[0-9a-f]{3}\b|rgba?\([^)]+\)/gi) || []
  return matches.map((raw) => ({ raw, ...parseColor(raw) }))
}
