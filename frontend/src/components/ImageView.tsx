import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { NodeViewWrapper, type ReactNodeViewProps } from '@tiptap/react'
import { CloudUpload, Download, ExternalLink, FolderOpen, ImageOff, Link2, RefreshCw, Trash2, Type, WandSparkles, ZoomIn } from 'lucide-react'
import { getAssetBase, isLocalSrc, isRemoteSrc, resolveDisplaySrc } from '../lib/assets'
import { clampMenuPosition } from '../lib/image-viewer'
import { resolveToast, toast } from '../lib/toast'
import { ImageLightbox } from './ImageLightbox'

/** 图片：支持双击 / 右键放大查看，悬停或选中时显示操作条 */
export function ImageView({ node, updateAttributes, deleteNode, selected, editor, extension, getPos }: ReactNodeViewProps) {
  const src = (node.attrs.src as string) || ''
  const alt = (node.attrs.alt as string) || ''
  const title = (node.attrs.title as string) || ''
  const [broken, setBroken] = useState(false)
  const [editingAlt, setEditingAlt] = useState(false)
  const [busy, setBusy] = useState(false)
  const [menu, setMenu] = useState<{ x: number; y: number } | null>(null)
  const [localPreview, setLocalPreview] = useState(false)
  const menuRef = useRef<HTMLDivElement>(null)
  useEffect(() => setBroken(false), [src])

  const api = window.markgo
  const docPath = getAssetBase()
  const local = isLocalSrc(src)
  const remote = isRemoteSrc(src)
  const editable = editor.isEditable
  const displaySrc = resolveDisplaySrc(src)

  // 右键菜单定位微调，确保不超出窗口可视区域
  useLayoutEffect(() => {
    if (!menu || !menuRef.current) return
    const rect = menuRef.current.getBoundingClientRect()
    const clamped = clampMenuPosition(menu.x, menu.y, rect.width, rect.height, window.innerWidth, window.innerHeight)
    if (clamped.x !== menu.x || clamped.y !== menu.y) {
      setMenu(clamped)
    }
  }, [menu])

  useEffect(() => {
    if (!menu) return
    const close = () => setMenu(null)
    const onMouseDown = (e: MouseEvent) => {
      if (menuRef.current && menuRef.current.contains(e.target as Node)) return
      setMenu(null)
    }
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') setMenu(null)
    }
    const onContext = (e: MouseEvent) => {
      if (menuRef.current && menuRef.current.contains(e.target as Node)) return
      setMenu(null)
    }
    window.addEventListener('mousedown', onMouseDown, true)
    window.addEventListener('contextmenu', onContext, true)
    window.addEventListener('scroll', close, true)
    window.addEventListener('blur', close)
    window.addEventListener('keydown', onKeyDown, true)
    return () => {
      window.removeEventListener('mousedown', onMouseDown, true)
      window.removeEventListener('contextmenu', onContext, true)
      window.removeEventListener('scroll', close, true)
      window.removeEventListener('blur', close)
      window.removeEventListener('keydown', onKeyDown, true)
    }
  }, [menu])

  const openPreview = () => {
    if (broken || !src) return
    const pos = getPos()
    const info = { pos: typeof pos === 'number' ? pos : undefined, src, alt, title }
    if (extension.options.onPreviewImage) {
      extension.options.onPreviewImage(info)
    } else {
      setLocalPreview(true)
    }
  }

  /** 执行一次图片地址替换，并给出进度提示 */
  const swap = async (pending: string, done: string, task: () => Promise<{ ok: boolean; urls: string[]; error?: string }>) => {
    setBusy(true)
    const tid = toast(pending, 'loading')
    try {
      const res = await task()
      if (!res.ok || !res.urls[0]) throw new Error(res.error || '操作失败')
      updateAttributes({ src: res.urls[0] })
      resolveToast(tid, done, 'success')
    } catch (err) {
      resolveToast(tid, (err as Error).message, 'error')
    } finally {
      setBusy(false)
    }
  }

  const upload = () => swap('正在上传到图床…', '已上传到图床，图片地址已替换', () => api.image.uploadToHost(src, docPath))
  const download = () => swap('正在下载图片…', '已保存到本地图片目录', () => api.image.download(src, docPath))
  const replace = async () => {
    const path = await api.fs.pickImage()
    if (path) swap('正在插入图片…', '图片已替换', () => api.image.uploadPaths([path], docPath))
  }
  const reveal = async () => {
    if (!(await api.image.reveal(src, docPath))) toast('找不到图片文件', 'error')
  }
  const copySrc = () => {
    navigator.clipboard.writeText(src)
    toast('已复制图片地址', 'success')
  }
  const editImage = () => {
    const pos = getPos()
    if (typeof pos === 'number') extension.options.onEditImage?.(pos)
  }

  const runMenuAction = (action: () => void) => {
    setMenu(null)
    action()
  }

  const onContextMenu = (e: React.MouseEvent) => {
    e.preventDefault()
    e.stopPropagation()
    setMenu(clampMenuPosition(e.clientX, e.clientY, 188, 280, window.innerWidth, window.innerHeight))
  }

  return (
    <NodeViewWrapper className={`image-block${selected ? ' selected' : ''}${busy ? ' busy' : ''}`}>
      <div className="image-frame" onContextMenu={onContextMenu}>
        {broken ? (
          <div className="image-broken" contentEditable={false}>
            <ImageOff size={18} />
            <span>图片无法显示</span>
            <code>{src}</code>
          </div>
        ) : (
          <img
            src={displaySrc}
            alt={alt}
            title={title || '双击或右键放大查看'}
            draggable={false}
            onDoubleClick={(e) => {
              e.preventDefault()
              e.stopPropagation()
              openPreview()
            }}
            onError={() => setBroken(true)}
          />
        )}
        <div className="image-toolbar" contentEditable={false} onMouseDown={(e) => e.preventDefault()}>
          {!broken && (
            <ToolBtn title="放大查看（双击图片）" onClick={openPreview}>
              <ZoomIn size={14} />
            </ToolBtn>
          )}
          {editable && local && (
            <ToolBtn title="上传到图床（PicGo），并替换为网络地址" onClick={upload} disabled={busy}>
              <CloudUpload size={14} />
              <span>上传</span>
            </ToolBtn>
          )}
          {editable && remote && (
            <ToolBtn title="下载到文档的本地图片目录" onClick={download} disabled={busy}>
              <Download size={14} />
              <span>存到本地</span>
            </ToolBtn>
          )}
          {editable && (
            <ToolBtn title="替换图片" onClick={replace} disabled={busy}>
              <RefreshCw size={14} />
            </ToolBtn>
          )}
          {editable && extension.options.onEditImage && (
            <ToolBtn title="AI 改图" disabled={busy} onClick={editImage}>
              <WandSparkles size={14} />
              <span>改图</span>
            </ToolBtn>
          )}
          {editable && (
            <ToolBtn title={alt ? `图片说明：${alt}` : '图片说明（alt）'} onClick={() => setEditingAlt(true)} active={editingAlt}>
              <Type size={14} />
            </ToolBtn>
          )}
          <ToolBtn title="复制图片地址" onClick={copySrc}>
            <Link2 size={14} />
          </ToolBtn>
          {local ? (
            <ToolBtn title="在文件夹中显示" onClick={reveal}>
              <FolderOpen size={14} />
            </ToolBtn>
          ) : remote ? (
            <ToolBtn title="在浏览器中打开" onClick={() => api.shell.openExternal(src)}>
              <ExternalLink size={14} />
            </ToolBtn>
          ) : null}
          {editable && (
            <>
              <span className="image-toolbar-sep" />
              <ToolBtn title="删除图片" onClick={deleteNode}>
                <Trash2 size={14} />
              </ToolBtn>
            </>
          )}
        </div>
      </div>
      {editingAlt && <AltInput initial={alt} onDone={(v) => (v !== null && updateAttributes({ alt: v }), setEditingAlt(false))} />}
      {menu &&
        createPortal(
          <div
            ref={menuRef}
            className="context-menu image-context-menu"
            role="menu"
            aria-label="图片操作菜单"
            style={{ top: menu.y, left: menu.x }}
            onMouseDown={(e) => e.stopPropagation()}
            onContextMenu={(e) => e.preventDefault()}
          >
            {!broken && (
              <>
                <button type="button" role="menuitem" onClick={() => runMenuAction(openPreview)}>
                  <ZoomIn size={14} />
                  <span>放大查看</span>
                </button>
                <div className="menu-sep" />
              </>
            )}
            {editable && local && (
              <button type="button" role="menuitem" disabled={busy} onClick={() => runMenuAction(upload)}>
                <CloudUpload size={14} />
                <span>上传到图床</span>
              </button>
            )}
            {editable && remote && (
              <button type="button" role="menuitem" disabled={busy} onClick={() => runMenuAction(download)}>
                <Download size={14} />
                <span>存到本地</span>
              </button>
            )}
            {editable && (
              <button type="button" role="menuitem" disabled={busy} onClick={() => runMenuAction(replace)}>
                <RefreshCw size={14} />
                <span>替换图片</span>
              </button>
            )}
            {editable && extension.options.onEditImage && (
              <button type="button" role="menuitem" disabled={busy} onClick={() => runMenuAction(editImage)}>
                <WandSparkles size={14} />
                <span>AI 改图</span>
              </button>
            )}
            {editable && (
              <button type="button" role="menuitem" onClick={() => runMenuAction(() => setEditingAlt(true))}>
                <Type size={14} />
                <span>编辑图片说明</span>
              </button>
            )}
            <button type="button" role="menuitem" onClick={() => runMenuAction(copySrc)}>
              <Link2 size={14} />
              <span>复制图片地址</span>
            </button>
            {local && (
              <button type="button" role="menuitem" onClick={() => runMenuAction(reveal)}>
                <FolderOpen size={14} />
                <span>在文件夹中显示</span>
              </button>
            )}
            {remote && (
              <button type="button" role="menuitem" onClick={() => runMenuAction(() => api.shell.openExternal(src))}>
                <ExternalLink size={14} />
                <span>在浏览器中打开</span>
              </button>
            )}
            {editable && (
              <>
                <div className="menu-sep" />
                <button type="button" role="menuitem" className="danger" onClick={() => runMenuAction(deleteNode)}>
                  <Trash2 size={14} />
                  <span>删除图片</span>
                </button>
              </>
            )}
          </div>,
          document.body
        )}
      {localPreview && (
        <ImageLightbox
          images={[{ src, displaySrc, alt, title }]}
          initialIndex={0}
          onClose={() => setLocalPreview(false)}
        />
      )}
    </NodeViewWrapper>
  )
}

function AltInput({ initial, onDone }: { initial: string; onDone(v: string | null): void }) {
  const [value, setValue] = useState(initial)
  const settled = useRef(false)
  const finish = (v: string | null) => {
    if (settled.current) return
    settled.current = true
    onDone(v)
  }
  return (
    <div className="image-caption editing" contentEditable={false}>
      <input
        autoFocus
        value={value}
        placeholder="图片说明（alt），图片无法显示时代替图片"
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') finish(value.trim())
          else if (e.key === 'Escape') finish(null)
        }}
        onBlur={() => finish(value.trim())}
      />
    </div>
  )
}

function ToolBtn(props: { title: string; onClick(): void; disabled?: boolean; active?: boolean; children: React.ReactNode }) {
  return (
    <button type="button" className={props.active ? 'active' : ''} title={props.title} disabled={props.disabled} onClick={props.onClick}>
      {props.children}
    </button>
  )
}
