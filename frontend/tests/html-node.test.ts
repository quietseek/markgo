import { describe, expect, it } from 'vitest'
import { Editor } from '@tiptap/core'
import StarterKit from '@tiptap/starter-kit'
import { Markdown } from '@tiptap/markdown'
import Image from '@tiptap/extension-image'
import { common, createLowlight } from 'lowlight'
import { Subscript, Superscript } from '../src/lib/sub-sup'
import { HtmlBlock, HtmlInline, matchHtmlBlock, matchHtmlBlockEnterTrigger, matchInlineHtml } from '../src/lib/html-node'
import { renderHtmlBlock, renderHtmlBlockPreview, sanitizeHtml } from '../src/lib/sanitize'
import { Search, getSearch, replaceCurrent, setSearch } from '../src/lib/editor-ext'
import { WELCOME_MD } from '../src/lib/welcome'

const lowlight = createLowlight(common)

const make = (md: string) =>
  new Editor({
    extensions: [StarterKit, Markdown, Image, Subscript, Superscript, HtmlBlock.configure({ lowlight }), HtmlInline, Search],
    content: md,
    contentType: 'markdown'
  })
const types = (ed: Editor) => (ed.getJSON().content || []).map((n) => n.type)

describe('native html', () => {
  it('keeps html blocks verbatim', () => {
    const md = '# T\n\n<div align="center">\n  <img src="logo.png" width="20"> hi\n</div>\n\n正文'
    const ed = make(md)
    expect(types(ed)).toEqual(['heading', 'htmlBlock', 'paragraph'])
    expect(ed.getMarkdown()).toBe(md)
    ed.destroy()
  })

  it('keeps a block spanning blank lines as one node', () => {
    const md = '<details>\n<summary>更多</summary>\n\n**内容**\n\n</details>\n\n后文'
    const ed = make(md)
    expect(types(ed)).toEqual(['htmlBlock', 'paragraph'])
    expect(ed.getMarkdown()).toBe(md)
    const html = renderHtmlBlock(ed.state.doc.child(0).textContent)
    expect(html).toContain('<summary>更多</summary>')
    expect(html).toContain('<strong>内容</strong>')
    ed.destroy()
  })

  it('keeps inline html and comments', () => {
    const md = '按 <kbd>Ctrl</kbd> 和 <span style="color:red">红 <b>字</b></span> <!-- note --> 结束'
    const ed = make(md)
    const inline = ed.getJSON().content![0].content!.filter((n) => n.type === 'htmlInline')
    expect(inline.map((n) => (n as { attrs: { html: string } }).attrs.html)).toEqual(['<kbd>Ctrl</kbd>', '<span style="color:red">红 <b>字</b></span>', '<!-- note -->'])
    expect(ed.getMarkdown()).toBe(md)
    ed.destroy()
  })

  it('keeps badges and standalone images with attributes', () => {
    const md = '<a href="https://x.com"><img src="badge.svg" alt="b"></a> 文字 <img src="i.png" width="16">'
    const ed = make(md)
    expect(ed.getMarkdown()).toBe(md)
    ed.destroy()
  })

  it('leaves editable formatting tags and autolinks alone', () => {
    expect(matchInlineHtml('<sup>b c</sup>')).toBeUndefined()
    expect(matchInlineHtml('<a href="x">text</a>')).toBeUndefined()
    expect(matchInlineHtml('<https://a.com>')).toBeUndefined()
    expect(matchInlineHtml('<span>unclosed')).toBeUndefined()
    expect(matchInlineHtml('<span a="1>2">x<span>y</span></span>tail')).toBe('<span a="1>2">x<span>y</span></span>')
    const ed = make('a<sup>b c</sup> 与 <b>粗</b>')
    expect(ed.getHTML()).toContain('<sup>b c</sup>')
    expect(ed.getHTML()).toContain('<strong>粗</strong>')
    ed.destroy()
  })

  it('does not treat html inside code as html', () => {
    const md = '`<div>x</div>`\n\n```html\n<div>\n\n</div>\n```'
    const ed = make(md)
    expect(types(ed)).toEqual(['paragraph', 'codeBlock'])
    expect(ed.getMarkdown()).toBe(md)
    ed.destroy()
  })

  it('lets an html block interrupt a paragraph only at line start', () => {
    const ed = make('段落 <div>不是块</div>\n<details>\n<summary>s</summary>\n\n内容\n\n</details>')
    expect(types(ed)).toEqual(['paragraph', 'htmlBlock'])
    expect(ed.getJSON().content![0].content!.some((n) => n.type === 'htmlInline')).toBe(true)
    ed.destroy()
  })

  it('does not let an unclosed tag swallow subsequent markdown blocks', () => {
    const md = '<div>\n第一行\n\n# 后续标题\n\n普通正文'
    expect(matchHtmlBlock(md)).toBeUndefined()
    const ed = make(md)
    expect(types(ed)).toEqual(['htmlBlock', 'heading', 'paragraph'])
    expect(ed.getMarkdown()).toContain('# 后续标题')
    ed.destroy()
  })

  it('supports nested identical container tags and quoted closing tags', () => {
    const nested = '<div title="</div>">\n  <div>\n\n    <p>内层</p>\n\n  </div>\n</div>'
    expect(matchHtmlBlock(`${nested}\n\n后续段落`)).toBe(`${nested}\n`)
  })

  it('inserts, exits, and deletes empty htmlBlock cleanly', () => {
    const ed = make('第一段')
    ed.commands.insertHtmlBlock('<center>hi</center>')
    expect(ed.state.doc.child(1).type.name).toBe('htmlBlock')
    expect(ed.isActive('htmlBlock')).toBe(true)

    ed.commands.exitHtmlBlock()
    expect(ed.isActive('htmlBlock')).toBe(false)
    expect(ed.isActive('paragraph')).toBe(true)

    ed.commands.insertHtmlBlock('')
    expect(ed.isActive('htmlBlock')).toBe(true)
    ed.commands.keyboardShortcut('Backspace')
    expect(ed.isActive('htmlBlock')).toBe(false)
    expect(ed.isActive('paragraph')).toBe(true)
    ed.destroy()
  })

  it('matches Typora-style Enter triggers accurately', () => {
    expect(matchHtmlBlockEnterTrigger('<div>')).toEqual({ text: '<div>\n', exitAfter: false })
    expect(matchHtmlBlockEnterTrigger('<details open>')).toEqual({ text: '<details open>\n', exitAfter: false })
    expect(matchHtmlBlockEnterTrigger('<!--')).toEqual({ text: '<!--\n', exitAfter: false })
    expect(matchHtmlBlockEnterTrigger('<center>居中</center>')).toEqual({ text: '<center>居中</center>', exitAfter: true })
    expect(matchHtmlBlockEnterTrigger('<!-- 备注 -->')).toEqual({ text: '<!-- 备注 -->', exitAfter: true })
    expect(matchHtmlBlockEnterTrigger('<img src="a.png" width="200" />')).toEqual({ text: '<img src="a.png" width="200" />', exitAfter: true })
    expect(matchHtmlBlockEnterTrigger('普通文字')).toBeNull()
    expect(matchHtmlBlockEnterTrigger('<span>行内</span>')).toBeNull()
  })

  it('works with find & replace inside HtmlBlock source', async () => {
    const ed = make('<div align="center">hello</div>')
    setSearch(ed, 'hello', false)
    expect(getSearch(ed.state).matches).toHaveLength(1)
    replaceCurrent(ed, 'world')
    expect(ed.getMarkdown().trim()).toBe('<div align="center">world</div>')
    await new Promise((r) => setTimeout(r, 100))
    ed.destroy()
  })

  it('strips scripts and handlers when rendering', () => {
    const out = sanitizeHtml('<img src="x.png" onerror="alert(1)"><script>alert(1)</script><a href="javascript:alert(1)">l</a><style>body{}</style>')
    expect(out).not.toMatch(/onerror|script|javascript|style/)
  })

  it('rewrites local assets, sandboxes iframes, and classifies comments / blocked / empty previews', () => {
    const imgRes = renderHtmlBlockPreview(
      '<div align="center"><img src="assets/a.png" width="320" style="zoom:50%" /></div>',
      (src) => `/mg-asset/${src}`
    )
    expect(imgRes.kind).toBe('rendered')
    expect(imgRes.html).toContain('src="/mg-asset/assets/a.png"')
    expect(imgRes.html).toContain('zoom:50%')

    const safeFrame = renderHtmlBlockPreview('<iframe src="https://example.com/embed"></iframe>')
    expect(safeFrame.kind).toBe('rendered')
    expect(safeFrame.html).toContain('sandbox="allow-scripts allow-popups allow-presentation"')

    expect(renderHtmlBlockPreview('<iframe src="javascript:alert(1)"></iframe>').kind).toBe('blocked')
    expect(renderHtmlBlockPreview('<script>alert(1)</script>').kind).toBe('blocked')
    expect(renderHtmlBlockPreview('<!-- 仅注释 -->').kind).toBe('comment')
    expect(renderHtmlBlockPreview('<a id="top"></a>').kind).toBe('comment')
    expect(renderHtmlBlockPreview('   ').kind).toBe('empty')
  })

  it('parses HTML examples in the welcome document into htmlBlock and htmlInline nodes', () => {
    const ed = make(WELCOME_MD)
    const blockCount = types(ed).filter((t) => t === 'htmlBlock').length
    let inlineCount = 0
    ed.state.doc.descendants((n) => {
      if (n.type.name === 'htmlInline') inlineCount++
    })
    expect(blockCount).toBeGreaterThanOrEqual(3)
    expect(inlineCount).toBeGreaterThanOrEqual(3)
    expect(ed.getMarkdown()).toContain('<details>')
    expect(ed.getMarkdown()).toContain('<td rowspan="2">原生 HTML</td>')
    ed.destroy()
  })
})
