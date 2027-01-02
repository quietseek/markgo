import { useCallback, useEffect, useState } from 'react'
import { FileText, Folder, Loader2, RotateCcw, Trash2 } from 'lucide-react'
import type { TrashItem } from '@shared/types'
import { Modal } from './Modal'
import { toast } from '../lib/toast'
import { confirmDialog } from '../lib/confirm'

interface Props {
  activeWorkspaceId?: string
  activeWorkspaceName?: string
  onRestored(): void
  onClose(): void
}

export function TrashDialog({ activeWorkspaceId, activeWorkspaceName, onRestored, onClose }: Props) {
  const trashApi = window.markgo.trash
  const [items, setItems] = useState<TrashItem[]>([])
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState<string | null>(null)

  const reload = useCallback(async () => {
    if (!trashApi) return
    setLoading(true)
    try {
      setItems(await trashApi.list())
    } catch (err) {
      toast((err as Error).message || '加载回收站失败', 'error')
    } finally {
      setLoading(false)
    }
  }, [trashApi])

  useEffect(() => {
    void reload()
  }, [reload])

  if (!trashApi) return null

  const handleRestore = async (item: TrashItem) => {
    setBusy(item.name)
    try {
      await trashApi.restore(item.name, activeWorkspaceId)
      toast(`已还原「${item.displayName}」到${activeWorkspaceName ? `「${activeWorkspaceName}」` : '当前知识库'}`, 'success')
      onRestored()
      await reload()
    } catch (err) {
      toast((err as Error).message || '还原失败', 'error')
    } finally {
      setBusy(null)
    }
  }

  const handleDelete = async (item: TrashItem) => {
    const ok = await confirmDialog({
      title: `彻底删除「${item.displayName}」？`,
      message: '彻底删除后无法恢复。',
      confirmText: '彻底删除',
      danger: true
    })
    if (!ok) return
    setBusy(item.name)
    try {
      await trashApi.remove(item.name)
      toast(`已彻底删除「${item.displayName}」`, 'success')
      await reload()
    } catch (err) {
      toast((err as Error).message || '删除失败', 'error')
    } finally {
      setBusy(null)
    }
  }

  const handleEmpty = async () => {
    const ok = await confirmDialog({
      title: '清空回收站？',
      message: `将永久删除回收站中的全部 ${items.length} 个项目，此操作不可撤销。`,
      confirmText: '清空',
      danger: true
    })
    if (!ok) return
    setBusy('__all__')
    try {
      await trashApi.empty()
      toast('回收站已清空', 'success')
      setItems([])
    } catch (err) {
      toast((err as Error).message || '清空失败', 'error')
    } finally {
      setBusy(null)
    }
  }

  return (
    <Modal title={`回收站${items.length ? `（${items.length}）` : ''}`} width={520} onClose={onClose}>
      <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 10, maxHeight: 400, overflowY: 'auto' }}>
        {loading && items.length === 0 ? (
          <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'center', gap: 8, padding: 28, color: 'var(--text-muted)' }}>
            <Loader2 size={15} className="spin" /> 加载中…
          </div>
        ) : items.length === 0 ? (
          <div className="sidebar-empty" style={{ padding: '28px 12px', textAlign: 'center' }}>
            回收站为空
          </div>
        ) : (
          items.map((item) => (
            <div key={item.name} className="int-card" style={{ padding: '8px 12px' }}>
              <div className="int-row" style={{ gap: 10 }}>
                {item.isDir ? <Folder size={16} style={{ flexShrink: 0, opacity: 0.75 }} /> : <FileText size={16} style={{ flexShrink: 0, opacity: 0.75 }} />}
                <div className="int-main">
                  <div className="int-name">{item.displayName}</div>
                  <div className="int-desc">删除于 {new Date(item.deletedAt).toLocaleString('zh-CN', { hour12: false })}</div>
                </div>
                <button
                  className="icon-btn sm"
                  title={`还原到${activeWorkspaceName ? `「${activeWorkspaceName}」` : '当前知识库'}`}
                  disabled={busy !== null}
                  onClick={() => void handleRestore(item)}
                >
                  <RotateCcw size={14} />
                </button>
                <button
                  className="icon-btn sm"
                  title="彻底删除"
                  disabled={busy !== null}
                  onClick={() => void handleDelete(item)}
                >
                  <Trash2 size={14} />
                </button>
              </div>
            </div>
          ))
        )}
      </div>
      <div className="modal-footer">
        {items.length > 0 && (
          <button className="btn danger" style={{ marginRight: 'auto' }} disabled={busy !== null} onClick={() => void handleEmpty()}>
            清空回收站
          </button>
        )}
        <button className="btn" onClick={onClose}>
          关闭
        </button>
      </div>
    </Modal>
  )
}
