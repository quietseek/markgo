/**
 * 统一的整机 UI 颜色变量推导模块：
 * 由一组基础色板（背景、侧栏底色、正文色、强调色等）推导出 MarkGo 外壳所需的全部 :root CSS 变量，
 * 供内置主题与 Typora 主题共用。
 */

export type Rgb = [number, number, number]
export type CssDecl = [prop: string, value: string]

export interface UiPalette {
  bg?: string
  surface?: string
  surfaceMuted?: string
  surfaceHover?: string
  surfaceActive?: string
  text?: string
  accent?: string
  border?: string
  mark?: string
  selection?: string
  mono?: string
}

export interface DerivedUiTheme {
  dark: boolean
  bg: string
  decls: CssDecl[]
  selection?: string
}

const NAMED: Record<string, Rgb> = {
  white: [255, 255, 255],
  black: [0, 0, 0],
  gray: [128, 128, 128],
  grey: [128, 128, 128],
  silver: [192, 192, 192],
  whitesmoke: [245, 245, 245],
  snow: [255, 250, 250],
  ivory: [255, 255, 240],
  linen: [250, 240, 230],
  beige: [245, 245, 220],
  floralwhite: [255, 250, 240],
  ghostwhite: [248, 248, 255],
  oldlace: [253, 245, 230],
  seashell: [255, 245, 238],
  gainsboro: [220, 220, 220],
  lightgray: [211, 211, 211],
  lightgrey: [211, 211, 211],
  darkgray: [169, 169, 169],
  darkgrey: [169, 169, 169],
  dimgray: [105, 105, 105],
  dimgrey: [105, 105, 105],
  navy: [0, 0, 128],
  red: [255, 0, 0],
  blue: [0, 0, 255],
  green: [0, 128, 0]
}

function hslToRgb(h: number, s: number, l: number): Rgb {
  const k = (n: number) => (n + h / 30) % 12
  const a = s * Math.min(l, 1 - l)
  const f = (n: number) => l - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1))
  return [f(0) * 255, f(8) * 255, f(4) * 255].map(Math.round) as Rgb
}

export function parseColor(input: string): Rgb | null {
  const c = input.trim().toLowerCase()
  if (NAMED[c]) return NAMED[c]
  let m = /^#([0-9a-f]{3,8})$/.exec(c)
  if (m) {
    let h = m[1]
    if (h.length === 3 || h.length === 4) h = [...h].map((x) => x + x).join('')
    if (h.length !== 6 && h.length !== 8) return null
    if (h.length === 8 && parseInt(h.slice(6), 16) === 0) return null
    return [0, 2, 4].map((i) => parseInt(h.slice(i, i + 2), 16)) as Rgb
  }
  m = /^rgba?\(([^)]+)\)$/.exec(c)
  if (m) {
    const parts = m[1].split(/[\s,/]+/).filter(Boolean)
    if (parts.length >= 4 && parseFloat(parts[3]) === 0) return null
    const v = parts.slice(0, 3).map((p) => (p.endsWith('%') ? (parseFloat(p) * 255) / 100 : parseFloat(p)))
    return v.length === 3 && v.every((x) => !isNaN(x)) ? (v.map(Math.round) as Rgb) : null
  }
  m = /^hsla?\(([^)]+)\)$/.exec(c)
  if (m) {
    const [h, s, l] = m[1].split(/[\s,/]+/).filter(Boolean).map(parseFloat)
    return [h, s, l].every((x) => !isNaN(x)) ? hslToRgb(h, s / 100, l / 100) : null
  }
  return null
}

/** 从 background 等简写中取出第一个能识别的颜色（支持渐变末尾底色） */
export function findColor(value: string): Rgb | null {
  const whole = parseColor(value)
  if (whole) return whole
  // 去掉 linear-gradient(...) 等函数体，优先识别末尾的纯色背景
  const withoutGrad = value.replace(/(?:repeating-)?(?:linear|radial|conic)-gradient\([^)]*(?:\([^)]*\)[^)]*)*\)/gi, ' ')
  for (const token of withoutGrad.match(/#[0-9a-f]{3,8}\b|(?:rgba?|hsla?)\([^)]*\)|\b[a-z]+\b/gi) || []) {
    const c = parseColor(token)
    if (c) return c
  }
  for (const token of value.match(/#[0-9a-f]{3,8}\b|(?:rgba?|hsla?)\([^)]*\)|\b[a-z]+\b/gi) || []) {
    const c = parseColor(token)
    if (c) return c
  }
  return null
}

export const hex = (c: Rgb) => '#' + c.map((x) => Math.round(Math.max(0, Math.min(255, x))).toString(16).padStart(2, '0')).join('')
export const mix = (a: Rgb, b: Rgb, t: number): Rgb => [0, 1, 2].map((i) => a[i] + (b[i] - a[i]) * t) as Rgb

export function luminance(c: Rgb): number {
  const [r, g, b] = c.map((x) => {
    const v = x / 255
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

export function deriveUiTheme(palette: UiPalette): DerivedUiTheme {
  const color = (v?: string) => (v ? findColor(v) : null)
  const bg = color(palette.bg) ?? ([255, 255, 255] as Rgb)
  const dark = luminance(bg) < 0.18
  const text = color(palette.text) ?? ((dark ? [221, 221, 221] : [51, 51, 51]) as Rgb)
  const extreme: Rgb = dark ? [255, 255, 255] : [0, 0, 0]
  const surface = color(palette.surface) ?? mix(bg, text, 0.035)
  const surfaceMuted = color(palette.surfaceMuted) ?? mix(bg, text, 0.045)
  const surfaceHover = color(palette.surfaceHover) ?? mix(surface, text, 0.07)
  const surfaceActive = color(palette.surfaceActive) ?? mix(surface, text, 0.12)
  const border = color(palette.border) ?? mix(bg, text, 0.08)
  const borderStrong = color(palette.border) ? mix(border, text, 0.14) : mix(bg, text, 0.14)
  const mark = color(palette.mark)

  const bgHex = hex(bg)
  const decls: CssDecl[] = [
    ['--bg', bgHex],
    ['--surface', hex(surface)],
    ['--surface-muted', hex(surfaceMuted)],
    ['--surface-hover', hex(surfaceHover)],
    ['--surface-active', hex(surfaceActive)],
    ['--text', hex(text)],
    ['--text-strong', hex(mix(text, extreme, 0.35))],
    ['--text-muted', hex(mix(text, bg, 0.42))],
    ['--ghost', hex(mix(text, bg, 0.62))],
    ['--border', hex(border)],
    ['--border-strong', hex(borderStrong)],
    ['--mark', mark ? hex(mark) : dark ? '#5c4d12' : '#fff1a8'],
    [
      '--shadow',
      dark
        ? '0 12px 32px rgba(0, 0, 0, 0.45), 0 2px 6px rgba(0, 0, 0, 0.3)'
        : '0 12px 32px rgba(15, 17, 21, 0.12), 0 2px 6px rgba(15, 17, 21, 0.06)'
    ],
    ['color-scheme', dark ? 'dark' : 'light']
  ]

  const accent = color(palette.accent)
  if (accent) {
    const fg: Rgb = luminance(accent) > 0.45 ? [17, 17, 17] : [255, 255, 255]
    decls.push(['--primary', hex(accent)], ['--primary-hover', hex(mix(accent, extreme, 0.12))], ['--primary-fg', hex(fg)])
  } else {
    const strong = mix(text, extreme, 0.35)
    decls.push(['--primary', hex(strong)], ['--primary-hover', hex(mix(strong, extreme, 0.2))], ['--primary-fg', bgHex])
  }

  if (palette.mono) decls.push(['--mono', palette.mono])

  const selection = palette.selection?.trim() || undefined
  return { dark, bg: bgHex, decls, selection }
}

export const declText = (decls: CssDecl[]) => decls.map(([p, v]) => `${p}: ${v}`).join('; ')
