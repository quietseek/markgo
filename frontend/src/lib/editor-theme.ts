/**
 * 把公众号排版主题（MarkNice 内联样式表）转换为作用于编辑器的 CSS，
 * 让 Tiptap 所见即所得直接呈现文章的最终版式。
 *
 * 发布管线中的结构改写（活力红的飘带标题、暖阳红的圆圈编号、琥珀橙的序号）
 * 无法改动 ProseMirror 管理的 DOM，这里用伪元素与 CSS 计数器近似实现。
 */
import { scaledStyle } from './render'
import { themes, tokenHeadingOptions } from './themes'
import { declText, deriveUiTheme, type UiPalette } from './ui-theme'

export const EDITOR_THEME_DEFAULT = 'default'
export const EDITOR_THEME_SYNC = 'sync'

const ROOT = '.mk-themed .ProseMirror'

export interface CompiledEditorTheme {
  css: string
  dark: boolean
  bg: string
}

/** 'sync' 跟随排版主题；'default' 或未知主题返回 null（使用原生编辑器样式） */
export function resolveEditorTheme(editorTheme: string, layoutTheme: string): string | null {
  const key = editorTheme === EDITOR_THEME_SYNC ? layoutTheme : editorTheme
  return themes[key] ? key : null
}

/** 内置主题整机外壳色板微调（与主题自身的纸面、正文、强调色保持协调） */
const BUILTIN_UI_PALETTES: Record<string, UiPalette> = {
  claude: { bg: '#fdfcf8', surface: '#f5f4ef', accent: '#d97757' },
  minimal: { bg: '#ffffff', surface: '#f9fafb', accent: '#111827' },
  night: { bg: '#0f1220', surface: '#15192c', surfaceMuted: '#171b2f', accent: '#7c8cff', border: '#2f3763' },
  simple: { bg: '#ffffff', surface: '#f6f8fc', accent: '#3e7bfa' },
  elegant: { bg: '#fff8ee', surface: '#f6ede0', accent: '#b08968' },
  vivid: { bg: '#ffffff', surface: '#fff6f5', accent: '#f1665d' },
  amber: { bg: '#fffdf9', surface: '#faf2e6', accent: '#c8722a' },
  green: { bg: '#fcfef9', surface: '#f2f7ec', accent: '#5a9a2e' },
  health: { bg: '#f4faf7', surface: '#eaf4ef', accent: '#0f8f67' },
  magazine: { bg: '#ffffff', surface: '#fdf5f5', accent: '#c23a3a' },
  retro: { bg: '#fbf6ec', surface: '#f2e8d5', accent: '#8b6a35' },
  ocean: { bg: '#f9fefe', surface: '#eef8f7', accent: '#0e9594' },
  tech: { bg: '#fbfdff', surface: '#f0f5fc', accent: '#1456c5' },
  newspaper: { bg: '#fcfbf9', surface: '#f3f2ee', accent: '#333333' },
  warmred: { bg: '#fffcfa', surface: '#f8efe8', accent: '#c0392b' }
}

function readStyleProp(style: string | undefined, prop: string): string | undefined {
  if (!style) return undefined
  const re = new RegExp(`(?:^|;)\\s*${prop}\\s*:\\s*([^;]+)`, 'i')
  return re.exec(style)?.[1]?.trim()
}

export function deriveEditorUiTheme(themeKey: string) {
  const theme = themes[themeKey]
  if (!theme) return null
  const preset = BUILTIN_UI_PALETTES[themeKey] ?? {}
  return deriveUiTheme({
    bg: preset.bg ?? readStyleProp(theme.section, 'background'),
    surface: preset.surface,
    surfaceMuted: preset.surfaceMuted ?? readStyleProp(theme.styles.pre, 'background'),
    text: preset.text ?? readStyleProp(theme.section, 'color') ?? readStyleProp(theme.styles.p, 'color'),
    accent: preset.accent ?? theme.accent ?? readStyleProp(theme.styles.a, 'color'),
    border: preset.border,
    mark: preset.mark ?? readStyleProp(theme.styles.mark, 'background')
  })
}

const decl = (style: string) =>
  style
    .split(';')
    .map((d) => d.trim())
    .filter(Boolean)
    .join(';\n  ')

const rule = (selectors: string[], style: string) => `${selectors.join(',\n')} {\n  ${decl(style)};\n}`

export function buildEditorThemeCss(themeKey: string, fontOffset = 0, spacingOffset = 0): string {
  const theme = themes[themeKey]
  if (!theme) return ''
  const scale = (s: string) => scaledStyle(s, fontOffset, spacingOffset)
  const css: string[] = []

  // 整机已应用主题变量，编辑区直接融入背景；主题自带纹理/底色（如健康绿网格）仍保留
  css.push(
    rule([ROOT], 'background:transparent;color:var(--text);caret-color:var(--text-strong);padding:24px 24px 48px;border-radius:8px;min-height:60vh'),
    rule([ROOT], scale(theme.section)),
    // 主题未定义的元素与发布效果一致：继承正文颜色
    rule([`${ROOT} strong`, `${ROOT} b`, `${ROOT} em`, `${ROOT} a`], 'color:inherit')
  )

  for (const [selector, style] of Object.entries(theme.styles)) {
    const selectors = selector.split(',').map((s) => `${ROOT} ${s.trim()}`)
    css.push(rule(selectors, scale(style)))
  }

  // 与发布管线一致的修正
  css.push(
    rule(
      [`${ROOT} pre code`],
      'background:none;padding:0;border-radius:0;font-size:inherit;font-family:Menlo,Consolas,monospace;white-space:inherit;color:inherit'
    ),
    // 编辑器中列表项、表格单元格内容包在 <p> 里，去掉段落外边距以贴近发布效果
    rule([`${ROOT} li > p`, `${ROOT} td > p`, `${ROOT} th > p`], 'margin:0'),
    rule([`${ROOT} ul[data-type='taskList']`], 'list-style:none;padding-left:0.2em'),
    rule([`${ROOT} a`], 'text-decoration-thickness:auto')
  )

  css.push(...decorations(themeKey, scale))
  return css.join('\n\n')
}

/** 编译内置主题为整机生效样式（:root 外壳变量 + 编辑区排版规则） */
export function compileEditorTheme(themeKey: string, fontOffset = 0, spacingOffset = 0): CompiledEditorTheme | null {
  const ui = deriveEditorUiTheme(themeKey)
  if (!ui) return null
  const bodyCss = buildEditorThemeCss(themeKey, fontOffset, spacingOffset)
  const rootRule = `:root[data-editor-theme][data-theme] {\n  ${declText(ui.decls)};\n}`
  return {
    css: `${rootRule}\n\n${bodyCss}`,
    dark: ui.dark,
    bg: ui.bg
  }
}

function decorations(themeKey: string, scale: (s: string) => string): string[] {
  const theme = themes[themeKey]
  const out: string[] = []

  if (theme.headingVariant === 'ribbon') {
    // 飘带标题：色块标签 + 右侧斜角，标签下方一条主题色线
    const line = theme.headingLine || theme.accent
    for (const tag of ['h1', 'h2']) {
      const o = tokenHeadingOptions(tag.toUpperCase())
      out.push(
        rule(
          [`${ROOT} ${tag}`],
          scale(
            `position:relative;display:block;width:fit-content;max-width:88%;margin:${o.margin};padding:${o.bgPadding};background:${theme.headingBg || theme.accent};border:0;border-radius:${o.bgRadius}px ${o.bgRadius}px 0 0;box-shadow:0 2px 0 0 ${line};color:${theme.headingText || '#ffffff'};font-size:${o.fontSize}px;line-height:${o.lineHeight};font-weight:${o.fontWeight}`
          )
        ),
        rule(
          [`${ROOT} ${tag}::after`],
          `content:'';position:absolute;right:-${o.tailWidth}px;bottom:0;width:0;height:0;border-left:${o.tailWidth}px solid ${theme.headingTailBg || '#e5e7eb'};border-top:${o.tailHeight}px solid transparent`
        )
      )
    }
  }

  if (themeKey === 'amber') {
    // 标题色块居中；有序列表使用彩色“1、”序号
    out.push(
      rule([`${ROOT} h1`, `${ROOT} h2`], 'display:table;margin-left:auto;margin-right:auto'),
      rule([`${ROOT} ol`], 'list-style:none;padding-left:0;counter-reset:mk-ol'),
      rule([`${ROOT} ol > li`], 'counter-increment:mk-ol'),
      rule([`${ROOT} ol > li > p:first-child::before`], "content:counter(mk-ol) '、';color:#c8722a;font-weight:700")
    )
  }

  if (themeKey === 'warmred') {
    // 章节标题（二级标题）居中，上方显示圆圈编号 01、02…
    out.push(
      rule([ROOT], 'counter-reset:mk-h2'),
      rule([`${ROOT} h1`], 'text-align:center'),
      rule([`${ROOT} h2`], 'counter-increment:mk-h2;display:table;margin-left:auto;margin-right:auto;margin-top:64px'),
      rule(
        [`${ROOT} h2::before`],
        "content:counter(mk-h2, decimal-leading-zero);display:block;box-sizing:border-box;width:52px;height:52px;margin:0 auto 8px;line-height:48px;border:2px solid #c0392b;border-radius:50%;color:#c0392b;font-size:24px;font-weight:900;text-align:center;font-family:'DIN Alternate','Impact','Arial Black',sans-serif;letter-spacing:1px"
      )
    )
  }

  return out
}
