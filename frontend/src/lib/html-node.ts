import { Node, findChildren } from '@tiptap/core'
import { Plugin, PluginKey, TextSelection } from '@tiptap/pm/state'
import { Decoration, DecorationSet } from '@tiptap/pm/view'
import type { Node as PMNode } from '@tiptap/pm/model'

/**
 * 原生 HTML 支持：
 * - HtmlBlock：Typora 风格块级 HTML 文本块（平时隐藏源码渲染预览，点击或光标进入展开高亮源码并同步预览，支持查找替换与原样回写）；
 * - HtmlInline：行内 HTML 原子节点（如 <kbd>、<span style>、徽章、行内注释等，双击弹出编辑，原样回写）。
 */

// CommonMark 第 6 类块级标签 + 常见媒体/矢量容器
const BLOCK_TAGS =
  'address|article|aside|audio|base|basefont|blockquote|body|caption|center|col|colgroup|dd|details|dialog|dir|div|dl|dt|fieldset|figcaption|figure|footer|form|frame|frameset|h[1-6]|head|header|hr|html|iframe|legend|li|link|main|menu|menuitem|meta|nav|noframes|ol|optgroup|option|p|param|search|section|summary|svg|table|tbody|td|tfoot|th|thead|title|tr|track|ul|video'
const BLOCK_OPEN_RE = new RegExp(`^ {0,3}<(${BLOCK_TAGS})(?=[\\s/>])`, 'i')
// marked 打断段落时传入的是去掉首字符的源码，只能认换行之后的位置
const BLOCK_START_RE = new RegExp(`\\n {0,3}<(?:${BLOCK_TAGS})(?=[\\s/>])`, 'i')

/** 回车快捷触发支持的容器标签（不含 <p>/<h1-6> 等普通文本标签，避免误触发） */
const ENTER_CONTAINER_TAGS = new Set([
  'address',
  'article',
  'aside',
  'audio',
  'blockquote',
  'center',
  'details',
  'dialog',
  'div',
  'dl',
  'fieldset',
  'figcaption',
  'figure',
  'footer',
  'form',
  'header',
  'iframe',
  'main',
  'nav',
  'ol',
  'section',
  'svg',
  'table',
  'ul',
  'video'
])

/** 常见标准 HTML / SVG 标签（区分真实 HTML 块与 <placeholder> 等非 HTML 尖括号文本） */
const STANDARD_HTML_TAGS = new Set([
  ...BLOCK_TAGS.split('|').filter((t) => t !== 'h[1-6]'),
  'h1',
  'h2',
  'h3',
  'h4',
  'h5',
  'h6',
  'a',
  'abbr',
  'acronym',
  'b',
  'bdi',
  'bdo',
  'big',
  'br',
  'button',
  'canvas',
  'cite',
  'code',
  'data',
  'datalist',
  'del',
  'dfn',
  'em',
  'embed',
  'font',
  'i',
  'img',
  'input',
  'ins',
  'kbd',
  'label',
  'map',
  'mark',
  'marquee',
  'math',
  'meter',
  'noscript',
  'object',
  'output',
  'picture',
  'pre',
  'progress',
  'q',
  'rp',
  'rt',
  'ruby',
  's',
  'samp',
  'script',
  'select',
  'small',
  'source',
  'span',
  'strike',
  'strong',
  'style',
  'sub',
  'sup',
  'template',
  'textarea',
  'time',
  'tt',
  'u',
  'var',
  'wbr'
])

// 编辑器已有对应格式的行内标签，继续解析为可编辑的标记
const MARK_TAGS = new Set(['br', 'sub', 'sup', 'mark', 's', 'del', 'strike', 'strong', 'b', 'em', 'i', 'u', 'code'])
const VOID_TAGS = new Set(['area', 'col', 'embed', 'hr', 'img', 'input', 'source', 'track', 'wbr'])
const ATTRS = `(?:\\s+[^\\s"'=<>\`/]+(?:\\s*=\\s*(?:"[^"]*"|'[^']*'|[^\\s"'=<>\`]+))?)*`
const INLINE_OPEN_RE = new RegExp(`^<([a-zA-Z][\\w-]*)${ATTRS}\\s*(/?)>`)

function skipQuoted(s: string, start: number): number {
  const q = s[start]
  for (let i = start + 1; i < s.length; i++) {
    if (s[i] === q) return i + 1
  }
  return s.length
}

function findTagEnd(s: string, open: number): number {
  for (let i = open + 1; i < s.length; i++) {
    const c = s[i]
    if (c === '"' || c === "'") i = skipQuoted(s, i) - 1
    else if (c === '>') return i + 1
  }
  return -1
}

/** 从 src 开头已匹配的开始标签之后起，找到配对的结束标签末尾（跳过注释与引号属性，支持同名嵌套） */
function matchClose(src: string, tag: string, from: number): number {
  const target = tag.toLowerCase()
  let depth = 1
  let i = from
  while (i < src.length && depth > 0) {
    const lt = src.indexOf('<', i)
    if (lt < 0) return -1
    if (src.startsWith('<!--', lt)) {
      const end = src.indexOf('-->', lt + 4)
      if (end < 0) return -1
      i = end + 3
      continue
    }
    const m = /^<(\/?)([a-zA-Z][\w-]*)(?=[\s/>]|$)/.exec(src.slice(lt))
    if (!m) {
      i = lt + 1
      continue
    }
    const end = findTagEnd(src, lt)
    if (end < 0) return -1
    if (m[2].toLowerCase() === target) {
      if (m[1] === '/') depth--
      else if (!/\/\s*>$/.test(src.slice(lt, end))) depth++
    }
    i = end
  }
  return depth === 0 ? i : -1
}

/** 行内 HTML 片段：注释、自闭合 / 空元素，或带配对结束标签的完整元素 */
export function matchInlineHtml(src: string): string | undefined {
  if (src.startsWith('<!--')) {
    const end = src.indexOf('-->', 4)
    return end < 0 ? undefined : src.slice(0, end + 3)
  }
  const m = INLINE_OPEN_RE.exec(src)
  if (!m) return
  const tag = m[1].toLowerCase()
  if (MARK_TAGS.has(tag)) return
  if (m[2] || VOID_TAGS.has(tag)) return m[0]
  const end = matchClose(src, tag, m[0].length)
  if (end < 0) return
  // 只含文字的 <a> 仍按链接处理，便于编辑；包着图片等标签时（如徽章）保留原文
  if (tag === 'a' && !src.slice(m[0].length, end).replace(/<\/a\s*>$/i, '').includes('<')) return
  return src.slice(0, end)
}

/**
 * HTML 块中间有空行时（如 <details> 里写 Markdown、带空行的 <table>/<div>），CommonMark 会在空行处切开；
 * 这里把开始标签到配对结束标签整体作为一个块保留。若无匹配闭合标签则返回 undefined，交由 marked 按空行截断。
 */
export function matchHtmlBlock(src: string): string | undefined {
  const m = BLOCK_OPEN_RE.exec(src)
  if (!m) return
  const firstLt = src.indexOf('<')
  const firstEnd = findTagEnd(src, firstLt)
  if (firstEnd < 0 || /\/\s*>$/.test(src.slice(firstLt, firstEnd))) return
  const end = matchClose(src, m[1].toLowerCase(), firstEnd)
  if (end < 0) return
  const nl = src.indexOf('\n', end)
  const lineEnd = nl < 0 ? src.length : nl
  if (src.slice(end, lineEnd).replace(/<!--[\s\S]*?-->/g, '').trim()) return
  const raw = src.slice(0, nl < 0 ? src.length : nl + 1)
  return /\n[ \t]*\n/.test(raw.trimEnd()) ? raw : undefined
}

/** 判断一段块级 HTML token 是否为真实 HTML（排除 <placeholder> 等非 HTML 尖括号文本） */
export function isHtmlBlockContent(raw: string): boolean {
  const s = raw.trim()
  if (!s) return false
  if (s.startsWith('<!--') || s.startsWith('<!') || s.startsWith('<?')) return true
  const m = /^<\/?([a-zA-Z][\w-]*)(?=[\s/>]|$)/.exec(s)
  if (!m) return false
  const tag = m[1].toLowerCase()
  return STANDARD_HTML_TAGS.has(tag) || tag.includes('-')
}

/**
 * Typora 风格快捷输入：在独立段落输入 HTML 块标签后按 Enter 自动转为 HTML 块。
 * - 单独开标签（如 <div>、<details>、<!--）：转为 HTML 块并换行继续编辑源码；
 * - 完整单行块（如 <center>居中</center>、<img src="a.png" width="200" />、<!-- 注释 -->）：
 *   转为 HTML 块并跳至下一行，立即呈现渲染效果。
 */
export function matchHtmlBlockEnterTrigger(line: string): { text: string; exitAfter: boolean } | null {
  const trimmed = line.trim()
  if (!trimmed.startsWith('<')) return null
  if (trimmed === '<!--') return { text: '<!--\n', exitAfter: false }
  if (/^<!--[\s\S]*-->$/.test(trimmed)) return { text: trimmed, exitAfter: true }

  const open = /^<([a-zA-Z][\w-]*)(?=[\s/>]|$)/.exec(trimmed)
  if (!open) return null
  const tag = open[1].toLowerCase()

  if (ENTER_CONTAINER_TAGS.has(tag)) {
    const firstEnd = findTagEnd(trimmed, 0)
    if (firstEnd < 0) return null
    if (!/\/\s*>$/.test(trimmed.slice(0, firstEnd))) {
      const closeEnd = matchClose(trimmed, tag, firstEnd)
      if (closeEnd === trimmed.length) return { text: trimmed, exitAfter: true }
      if (firstEnd === trimmed.length) return { text: `${trimmed}\n`, exitAfter: false }
    }
    return null
  }

  if (tag === 'img' || tag === 'br' || tag === 'hr' || tag === 'video' || tag === 'audio' || tag === 'iframe') {
    const end = findTagEnd(trimmed, 0)
    if (end === trimmed.length) return { text: trimmed, exitAfter: true }
  }
  return null
}

// ---------- 源码高亮（复用 lowlight 的 xml 语法） ----------

interface LowlightLike {
  highlight(lang: string, code: string): { children?: unknown[]; value?: unknown[] }
  listLanguages(): string[]
}

interface HastNode {
  value?: string
  properties?: { className?: string[] }
  children?: HastNode[]
}

function flattenHast(nodes: HastNode[], className: string[] = []): { text: string; classes: string[] }[] {
  return nodes.flatMap((n) => {
    const classes = [...className, ...(n.properties?.className || [])]
    if (n.children) return flattenHast(n.children, classes)
    return { text: n.value || '', classes }
  })
}

function buildHtmlDecorations(doc: PMNode, name: string, lowlight: LowlightLike): DecorationSet {
  if (!lowlight.listLanguages().includes('xml')) return DecorationSet.empty
  const decorations: Decoration[] = []
  findChildren(doc, (n) => n.type.name === name).forEach((block) => {
    let from = block.pos + 1
    const res = lowlight.highlight('xml', block.node.textContent)
    const nodes = (res.children || res.value || []) as HastNode[]
    for (const part of flattenHast(nodes)) {
      const to = from + part.text.length
      if (part.classes.length && to > from) decorations.push(Decoration.inline(from, to, { class: part.classes.join(' ') }))
      from = to
    }
  })
  return DecorationSet.create(doc, decorations)
}

function htmlHighlightPlugin(name: string, lowlight: LowlightLike) {
  const key = new PluginKey<DecorationSet>('htmlBlockHighlight')
  return new Plugin<DecorationSet>({
    key,
    state: {
      init: (_, { doc }) => buildHtmlDecorations(doc, name, lowlight),
      apply(tr, prev, oldState, newState) {
        if (!tr.docChanged) return prev
        const oldName = oldState.selection.$head.parent.type.name
        const newName = newState.selection.$head.parent.type.name
        const oldCount = findChildren(oldState.doc, (n) => n.type.name === name).length
        const newCount = findChildren(newState.doc, (n) => n.type.name === name).length
        if (oldName === name || newName === name || oldCount !== newCount) {
          return buildHtmlDecorations(tr.doc, name, lowlight)
        }
        return prev.map(tr.mapping, tr.doc)
      }
    },
    props: {
      decorations: (state) => key.getState(state)
    }
  })
}

const trimHtml = (html: string) => html.replace(/\r\n/g, '\n').replace(/^\n+|\s+$/g, '')

export interface HtmlBlockOptions {
  /** 可选传入 lowlight 实例为源码编辑区提供 HTML 语法高亮 */
  lowlight: LowlightLike | null
}

declare module '@tiptap/core' {
  interface Commands<ReturnType> {
    htmlBlock: {
      /** 插入一个 HTML 块并把光标放入其中 */
      insertHtmlBlock: (html?: string) => ReturnType
      /** 退出当前 HTML 块，把光标移到后续段落（末尾时自动新建空段落） */
      exitHtmlBlock: () => ReturnType
    }
  }
}

export const HtmlBlock = Node.create<HtmlBlockOptions>({
  name: 'htmlBlock',
  group: 'block',
  content: 'text*',
  marks: '',
  code: true,
  defining: true,
  isolating: true,

  addOptions() {
    return { lowlight: null }
  },

  parseHTML() {
    return [{ tag: 'div[data-html-block]', priority: 60, contentElement: 'code', preserveWhitespace: 'full' }]
  },

  renderHTML() {
    return ['div', { 'data-html-block': '' }, ['pre', ['code', 0]]]
  },

  markdownTokenName: 'html',
  markdownTokenizer: {
    name: 'htmlBlockSpan',
    level: 'block',
    start: (src: string) => {
      const i = src.search(BLOCK_START_RE)
      return i < 0 ? -1 : i + 1
    },
    tokenize(src) {
      const raw = matchHtmlBlock(src)
      if (raw) return { type: 'html', raw, text: raw, block: true }
    }
  },

  parseMarkdown(token, helpers) {
    if (!token.block) return []
    const html = trimHtml(String(token.text || token.raw || ''))
    if (!isHtmlBlockContent(html)) return []
    return helpers.createNode('htmlBlock', undefined, [helpers.createTextNode(html)])
  },

  renderMarkdown(node) {
    const text = (node.content || []).map((c) => c.text || '').join('')
    return text.replace(/\n+$/, '')
  },

  addProseMirrorPlugins() {
    return this.options.lowlight ? [htmlHighlightPlugin(this.name, this.options.lowlight)] : []
  },

  addCommands() {
    return {
      insertHtmlBlock:
        (html = '') =>
        ({ state, tr, dispatch }) => {
          const { $from } = state.selection
          const node = this.type.create(null, html ? state.schema.text(html) : undefined)
          const replaceEmptyParagraph = $from.parent.type.name === 'paragraph' && !$from.parent.content.size && $from.depth === 1
          if (dispatch) {
            const insertPos = replaceEmptyParagraph ? $from.before() : $from.after(1)
            if (replaceEmptyParagraph) tr.replaceWith($from.before(), $from.after(), node)
            else tr.insert(insertPos, node)
            tr.setSelection(TextSelection.create(tr.doc, insertPos + 1 + html.length))
          }
          return true
        },
      exitHtmlBlock:
        () =>
        ({ state, tr, dispatch }) => {
          const { $from } = state.selection
          if ($from.parent.type.name !== this.name) return false
          const after = $from.after()
          const next = state.doc.nodeAt(after)
          if (dispatch) {
            if (next && next.isTextblock) {
              tr.setSelection(TextSelection.near(tr.doc.resolve(after + 1), 1))
            } else {
              const p = state.schema.nodes.paragraph?.create()
              if (p) {
                tr.insert(after, p)
                tr.setSelection(TextSelection.create(tr.doc, after + 1))
              }
            }
          }
          return true
        }
    }
  },

  addKeyboardShortcuts() {
    return {
      Escape: () => this.editor.commands.exitHtmlBlock(),
      'Mod-Enter': () => this.editor.commands.exitHtmlBlock(),
      Tab: () => {
        if (!this.editor.isActive(this.name)) return false
        return this.editor.commands.insertContent('  ')
      },
      Backspace: () => {
        const { empty, $from } = this.editor.state.selection
        if (!empty || $from.parent.type.name !== this.name) return false
        if ($from.parent.content.size === 0) return this.editor.commands.setNode('paragraph')
        return $from.parentOffset === 0
      },
      ArrowDown: () => {
        const { empty, $from } = this.editor.state.selection
        if (!empty || $from.parent.type.name !== this.name) return false
        if ($from.parentOffset < $from.parent.content.size) return false
        if ($from.after() < this.editor.state.doc.content.size) return false
        return this.editor.commands.exitHtmlBlock()
      },
      ArrowUp: () => {
        const { empty, $from } = this.editor.state.selection
        if (!empty || $from.parent.type.name !== this.name) return false
        if ($from.parentOffset > 0 || $from.before() > 0) return false
        const p = this.editor.state.schema.nodes.paragraph?.create()
        if (!p) return false
        return this.editor
          .chain()
          .command(({ tr }) => {
            tr.insert(0, p)
            tr.setSelection(TextSelection.create(tr.doc, 1))
            return true
          })
          .run()
      }
    }
  }
})

export const HtmlInline = Node.create({
  name: 'htmlInline',
  group: 'inline',
  inline: true,
  atom: true,
  selectable: true,

  addAttributes() {
    return { html: { default: '', rendered: false } }
  },

  parseHTML() {
    return [{ tag: 'span[data-html-inline]', priority: 60, getAttrs: (el) => ({ html: (el as HTMLElement).getAttribute('data-html-inline') || '' }) }]
  },

  renderHTML({ node }) {
    return ['span', { 'data-html-inline': node.attrs.html }]
  },

  markdownTokenizer: {
    name: 'htmlInline',
    level: 'inline',
    start: (src: string) => src.indexOf('<'),
    tokenize(src) {
      const raw = matchInlineHtml(src)
      if (raw) return { type: 'htmlInline', raw, text: raw }
    }
  },

  parseMarkdown: (token) => ({ type: 'htmlInline', attrs: { html: token.raw } }),

  renderMarkdown: (node) => (node.attrs?.html as string) || ''
})
