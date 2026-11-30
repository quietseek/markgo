import { markdownToHtml } from './render'
import { resolveDisplaySrc } from './assets'

export interface SanitizeOptions {
  blankLinks?: boolean
  /** 是否允许外部 https:// iframe（强制附加 sandbox） */
  allowIframe?: boolean
  /** 改写本地资源地址（默认走 /mg-asset/） */
  resolveSrc?: (src: string | null | undefined) => string
}

export interface HtmlPreviewResult {
  html: string
  kind: 'rendered' | 'comment' | 'blocked' | 'empty'
  label: string
}

const BASE_BLOCKED_TAGS = ['script', 'style', 'frame', 'frameset', 'object', 'embed', 'applet', 'link', 'meta', 'base', 'head', 'html', 'body', 'title']
const URL_ATTRS = new Set(['href', 'src', 'xlink:href', 'poster', 'action', 'formaction'])
const ASSET_SRC_TAGS = new Set(['img', 'source', 'video', 'audio'])
const VISUAL_TAGS = 'img,svg,hr,br,video,audio,iframe,canvas,input,button,select,textarea,table,progress,meter,details,picture'
const UNSAFE_URL_RE = /^(?:javascript|vbscript):|^data:text\/html/i
const STYLE_VISUAL_RE = /(?:^|;)\s*(?:height|min-height|padding|border|background)/i

function isUnsafeUrl(value: string): boolean {
  // eslint-disable-next-line no-control-regex
  const cleaned = value.replace(/[\u0000-\u0020]+/g, '')
  return UNSAFE_URL_RE.test(cleaned)
}

function sanitizeStyleValue(style: string): string {
  return style
    .replace(/expression\s*\([^)]*\)/gi, '')
    .replace(/url\(\s*(['"]?)\s*(?:javascript|vbscript):[^)]*\)/gi, '')
    .replace(/(^|;)\s*position\s*:\s*fixed\b/gi, '$1position:relative')
}

function dedent(text: string): string {
  const lines = text.replace(/^\r?\n+|\r?\n+$/g, '').split(/\r?\n/)
  const indents = lines.filter((l) => l.trim()).map((l) => l.match(/^[ \t]*/)?.[0].length ?? 0)
  const min = indents.length ? Math.min(...indents) : 0
  return lines.map((l) => l.slice(min)).join('\n')
}

function sanitizeTree(root: Element, opts: SanitizeOptions): string[] {
  const resolveSrc = opts.resolveSrc ?? resolveDisplaySrc
  const blocked: string[] = []
  const blockedTags = opts.allowIframe ? BASE_BLOCKED_TAGS : [...BASE_BLOCKED_TAGS, 'iframe', 'form']

  root.querySelectorAll(blockedTags.join(',')).forEach((el) => {
    blocked.push(el.tagName.toLowerCase())
    el.remove()
  })

  root.querySelectorAll('*').forEach((el) => {
    const tag = el.tagName.toLowerCase()
    if (tag === 'iframe') {
      const src = (el.getAttribute('src') || '').trim()
      if (!/^https?:\/\//i.test(src)) {
        blocked.push('iframe')
        el.remove()
        return
      }
      el.setAttribute('sandbox', 'allow-scripts allow-popups allow-presentation')
      el.removeAttribute('srcdoc')
    }

    for (const attr of [...el.attributes]) {
      const name = attr.name.toLowerCase()
      if (name.startsWith('on') || name === 'srcdoc') {
        el.removeAttribute(attr.name)
        continue
      }
      if (URL_ATTRS.has(name)) {
        if (name === 'action' || name === 'formaction' || isUnsafeUrl(attr.value)) {
          el.removeAttribute(attr.name)
          continue
        }
        if ((name === 'src' && ASSET_SRC_TAGS.has(tag)) || (name === 'poster' && tag === 'video')) {
          el.setAttribute(attr.name, resolveSrc(attr.value))
        }
      } else if (name === 'style') {
        el.setAttribute(attr.name, sanitizeStyleValue(attr.value))
      }
    }

    if (opts.blankLinks && tag === 'a' && el.hasAttribute('href')) {
      el.setAttribute('target', '_blank')
      el.setAttribute('rel', 'noopener noreferrer')
    }
  })

  return blocked
}

/** 渲染 <details> 内部用空行隔开的 Markdown 文本（兼容 GitHub / Typora 常见写法，同时避免把缩进 HTML 误判为代码块） */
function renderMarkdownInsideDetails(doc: Document, root: Element, opts: SanitizeOptions) {
  root.querySelectorAll('details').forEach((details) => {
    for (const child of [...details.childNodes]) {
      if (child.nodeType !== 3) continue
      const raw = child.nodeValue || ''
      if (!raw.trim()) continue
      const frag = doc.createElement('div')
      frag.innerHTML = markdownToHtml(dedent(raw))
      sanitizeTree(frag, opts)
      child.replaceWith(...frag.childNodes)
    }
  })
}

function hasVisualOutput(root: Element): boolean {
  if ((root.textContent || '').trim()) return true
  if (root.querySelector(VISUAL_TAGS)) return true
  return Array.from(root.querySelectorAll('[style]')).some((el) => STYLE_VISUAL_RE.test(el.getAttribute('style') || ''))
}

/** 移除脚本、样式表、内嵌页面与事件属性，本地图片/媒体走 /mg-asset/ 地址 */
export function sanitizeHtml(html: string, opts: SanitizeOptions = {}): string {
  const doc = new DOMParser().parseFromString(`<div>${html}</div>`, 'text/html')
  const root = doc.body.firstElementChild!
  sanitizeTree(root, opts)
  return root.innerHTML
}

/** 渲染 Agent 输出的 Markdown */
export function renderAgentMarkdown(md: string): string {
  return sanitizeHtml(markdownToHtml(md), { blankLinks: true })
}

/**
 * 渲染文档中的原生 HTML 块，并返回结构化预览状态：
 * - 支持本地图片/媒体改写、外部 https iframe 沙箱化以及 <details> 内的 Markdown；
 * - 注释、无可见内容或仅含被拦截标签时返回友好占位提示。
 */
export function renderHtmlBlockPreview(raw: string, resolveSrc: (src: string | null | undefined) => string = resolveDisplaySrc): HtmlPreviewResult {
  const trimmed = raw.trim()
  if (!trimmed) return { html: '', kind: 'empty', label: '空 HTML 块' }

  const opts: SanitizeOptions = { allowIframe: true, resolveSrc }
  const doc = new DOMParser().parseFromString(`<div data-root="">${trimmed}</div>`, 'text/html')
  const root = doc.body.firstElementChild!
  const blocked = sanitizeTree(root, opts)
  renderMarkdownInsideDetails(doc, root, opts)

  const nodes = [...root.childNodes].filter((n) => n.nodeType !== 3 || (n.nodeValue || '').trim() !== '')
  if (nodes.length > 0 && nodes.every((n) => n.nodeType === 8)) {
    return { html: '', kind: 'comment', label: trimmed }
  }

  if (hasVisualOutput(root)) {
    return { html: root.innerHTML, kind: 'rendered', label: '' }
  }

  if (blocked.length) {
    const tags = [...new Set(blocked)].map((t) => `<${t}>`).join('、')
    return { html: '', kind: 'blocked', label: `已跳过 ${tags} 标签（点击编辑源码）` }
  }

  return { html: '', kind: 'comment', label: trimmed }
}

/** 渲染文档中的原生 HTML 块为净化后的 HTML 字符串 */
export function renderHtmlBlock(raw: string): string {
  return renderHtmlBlockPreview(raw).html
}
