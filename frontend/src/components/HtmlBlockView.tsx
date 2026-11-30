import { useEffect, useMemo, useState } from 'react'
import { NodeViewContent, NodeViewWrapper, type Editor, type ReactNodeViewProps } from '@tiptap/react'
import { Braces, Check, CodeXml, Copy, Eye, PenLine, Trash2 } from 'lucide-react'
import { formatCode } from '../lib/format-code'
import { renderHtmlBlockPreview } from '../lib/sanitize'
import { toast } from '../lib/toast'

const isMac = typeof navigator !== 'undefined' && /Mac/.test(navigator.platform)
const INTERACTIVE_SELECTOR = 'summary, button, input, select, textarea, label, video, audio'

/** 光标是否位于当前 HTML 块内部 */
function useCaretInside(editor: Editor, getPos: () => number | undefined) {
  const [inside, setInside] = useState(false)
  useEffect(() => {
    const check = () => {
      const pos = getPos()
      const n = typeof pos === 'number' ? editor.state.doc.nodeAt(pos) : null
      const { from, to } = editor.state.selection
      setInside(!!n && pos != null && from > pos && to < pos + n.nodeSize)
    }
    check()
    editor.on('selectionUpdate', check)
    editor.on('focus', check)
    return () => {
      editor.off('selectionUpdate', check)
      editor.off('focus', check)
    }
  }, [editor, getPos])
  return inside
}

/**
 * Typora 风格 HTML 块视图：
 * - 离开时隐藏源码，直接渲染净化后的 HTML（含本地图片、details 折叠、HTML 表格、注释提示）；
 * - 光标移入或点击预览区时展开带语法高亮的 HTML 源码编辑框，下方同步实时预览；
 * - 按 Esc / ⌘↵ 或移出光标后收起源码，恢复所见即所得呈现。
 */
export function HtmlBlockView({ node, editor, getPos, deleteNode }: ReactNodeViewProps) {
  const [copied, setCopied] = useState(false)
  const code = node.textContent
  const caretInside = useCaretInside(editor, getPos)
  const showSource = editor.isEditable && (caretInside || !code.trim())

  const preview = useMemo(() => renderHtmlBlockPreview(code), [code])
  const markup = useMemo(() => ({ __html: preview.html }), [preview.html])

  const enterEdit = () => {
    if (!editor.isEditable) return
    const pos = getPos()
    if (typeof pos === 'number') {
      editor.chain().focus().setTextSelection(pos + 1 + node.content.size).run()
    }
  }

  const exitEdit = () => {
    editor.chain().focus().exitHtmlBlock().run()
  }

  const copy = () => {
    navigator.clipboard.writeText(code)
    setCopied(true)
    setTimeout(() => setCopied(false), 1200)
  }

  const format = async () => {
    if (!code.trim()) return
    try {
      const out = await formatCode(code, 'html')
      const pos = getPos()
      if (out === code || typeof pos !== 'number' || editor.state.doc.nodeAt(pos)?.textContent !== code) return
      const current = editor.state.doc.nodeAt(pos)!
      editor
        .chain()
        .command(({ tr, state }) => {
          const from = pos + 1
          const to = from + current.content.size
          if (out) tr.replaceWith(from, to, state.schema.text(out))
          else tr.delete(from, to)
          return true
        })
        .run()
    } catch (err) {
      toast(`无法格式化 HTML：${(err as Error).message.split('\n')[0]}`, 'error')
    }
  }

  const onPreviewClick = (e: React.MouseEvent<HTMLDivElement>) => {
    const target = e.target as HTMLElement | null
    // 链接不在应用窗口内跳转，按住 ⌘ / Ctrl 时交给系统浏览器打开
    const anchor = target?.closest('a')
    if (anchor) {
      e.preventDefault()
      const href = anchor.getAttribute('href')
      if ((e.metaKey || e.ctrlKey) && href && /^https?:/i.test(href)) {
        window.open(href, '_blank')
        return
      }
    }
    if (!editor.isEditable) return
    if (target?.closest(INTERACTIVE_SELECTOR)) return
    if (window.getSelection()?.toString()) return
    enterEdit()
  }

  const classes = [
    'html-block',
    showSource ? 'editing' : '',
    preview.kind === 'comment' ? 'is-comment' : '',
    preview.kind === 'blocked' ? 'is-blocked' : '',
    preview.kind === 'empty' ? 'is-empty-html' : ''
  ]
    .filter(Boolean)
    .join(' ')

  return (
    <NodeViewWrapper className={classes} data-html-block="">
      <div className="html-block-editor" aria-hidden={!showSource}>
        <div className="html-block-head" contentEditable={false}>
          <span className="html-block-badge">
            <CodeXml size={12} />
            HTML
          </span>
          <span className="html-block-hint">{isMac ? '⌘↵' : 'Ctrl+↵'} 或 Esc 预览</span>
          <span className="html-block-head-actions">
            {editor.isEditable && (
              <button type="button" title="格式化 HTML" onMouseDown={(e) => e.preventDefault()} onClick={format}>
                <Braces size={13} />
              </button>
            )}
            <button type="button" title="复制 HTML" onMouseDown={(e) => e.preventDefault()} onClick={copy}>
              {copied ? <Check size={13} /> : <Copy size={13} />}
            </button>
            {editor.isEditable && (
              <button type="button" title="完成编辑" onMouseDown={(e) => e.preventDefault()} onClick={exitEdit}>
                <Eye size={13} />
              </button>
            )}
            {editor.isEditable && (
              <button type="button" title="删除 HTML 块" onMouseDown={(e) => e.preventDefault()} onClick={() => deleteNode()}>
                <Trash2 size={13} />
              </button>
            )}
          </span>
        </div>
        <pre className="html-block-source">
          <NodeViewContent<'code'> as="code" className="language-html" />
        </pre>
      </div>

      {!showSource && (
        <div className="html-block-hover-actions" contentEditable={false}>
          {editor.isEditable && (
            <button type="button" title="编辑 HTML 源码" onMouseDown={(e) => e.preventDefault()} onClick={enterEdit}>
              <PenLine size={12} />
              <span>HTML</span>
            </button>
          )}
          <button type="button" title="复制 HTML" onMouseDown={(e) => e.preventDefault()} onClick={copy}>
            {copied ? <Check size={12} /> : <Copy size={12} />}
          </button>
          {editor.isEditable && (
            <button type="button" title="删除 HTML 块" onMouseDown={(e) => e.preventDefault()} onClick={() => deleteNode()}>
              <Trash2 size={12} />
            </button>
          )}
        </div>
      )}

      {preview.kind === 'rendered' ? (
        <div className="html-block-preview" contentEditable={false} onClick={onPreviewClick} dangerouslySetInnerHTML={markup} />
      ) : preview.kind === 'comment' ? (
        <div className="html-block-comment" contentEditable={false} onClick={enterEdit} title="点击编辑 HTML 源码">
          {preview.label}
        </div>
      ) : preview.kind === 'blocked' ? (
        <div className="html-block-blocked" contentEditable={false} onClick={enterEdit} title="点击编辑 HTML 源码">
          {preview.label}
        </div>
      ) : !showSource ? (
        <div className="html-block-empty" contentEditable={false} onClick={enterEdit}>
          空 HTML 块（点击编辑）
        </div>
      ) : null}
    </NodeViewWrapper>
  )
}
