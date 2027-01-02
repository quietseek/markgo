import { useEffect, useRef, useState } from 'react'
import { FileText, Folder, Loader2, Search } from 'lucide-react'
import type { SearchHit } from '@shared/types'
import { Modal } from './Modal'

interface Props {
  activeWorkspace?: string
  hasMultipleWorkspaces: boolean
  onSelect(hit: SearchHit): void
  onClose(): void
}

export function QuickSearchDialog({ activeWorkspace, hasMultipleWorkspaces, onSelect, onClose }: Props) {
  const [query, setQuery] = useState('')
  const [scope, setScope] = useState<'all' | 'current'>(hasMultipleWorkspaces ? 'all' : 'current')
  const [hits, setHits] = useState<SearchHit[]>([])
  const [loading, setLoading] = useState(false)
  const [selected, setSelected] = useState(0)
  const inputRef = useRef<HTMLInputElement>(null)

  useEffect(() => {
    inputRef.current?.focus()
  }, [])

  useEffect(() => {
    const searchFn = window.markgo.search
    if (!searchFn) return
    let cancelled = false
    const timer = window.setTimeout(async () => {
      setLoading(true)
      try {
        const res = await searchFn(query.trim(), scope, activeWorkspace)
        if (!cancelled) {
          setHits(res)
          setSelected(0)
        }
      } catch {
        if (!cancelled) setHits([])
      } finally {
        if (!cancelled) setLoading(false)
      }
    }, query.trim() ? 140 : 0)
    return () => {
      cancelled = true
      window.clearTimeout(timer)
    }
  }, [query, scope, activeWorkspace])

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      setSelected((i) => (hits.length ? (i + 1) % hits.length : 0))
    } else if (e.key === 'ArrowUp') {
      e.preventDefault()
      setSelected((i) => (hits.length ? (i - 1 + hits.length) % hits.length : 0))
    } else if (e.key === 'Enter' && hits[selected]) {
      e.preventDefault()
      onSelect(hits[selected])
    }
  }

  return (
    <Modal title="快速搜索笔记" width={580} onClose={onClose}>
      <div className="modal-body" style={{ display: 'flex', flexDirection: 'column', gap: 12, paddingTop: 12 }} onKeyDown={handleKeyDown}>
        <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
          <div style={{ position: 'relative', flex: 1 }}>
            <Search size={15} style={{ position: 'absolute', left: 10, top: '50%', transform: 'translateY(-50%)', opacity: 0.55 }} />
            <input
              ref={inputRef}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder="输入文件名或正文关键词…"
              style={{
                width: '100%',
                padding: '8px 32px 8px 32px',
                borderRadius: 8,
                border: '1px solid var(--border-strong, var(--border))',
                background: 'var(--bg)',
                color: 'var(--text-strong)',
                fontSize: 13.5
              }}
            />
            {loading && (
              <Loader2 size={14} className="spin" style={{ position: 'absolute', right: 10, top: '50%', marginTop: -7, opacity: 0.6 }} />
            )}
          </div>
          {hasMultipleWorkspaces && (
            <div className="segmented" style={{ flexShrink: 0 }}>
              <button type="button" className={scope === 'all' ? 'active' : ''} onClick={() => setScope('all')}>
                全部知识库
              </button>
              <button type="button" className={scope === 'current' ? 'active' : ''} onClick={() => setScope('current')}>
                当前知识库
              </button>
            </div>
          )}
        </div>

        <div style={{ maxHeight: 360, overflowY: 'auto', display: 'flex', flexDirection: 'column', gap: 4 }}>
          {!loading && hits.length === 0 && (
            <div className="sidebar-empty" style={{ padding: '28px 12px', textAlign: 'center' }}>
              {query.trim() ? '未找到匹配的笔记' : '暂无笔记'}
            </div>
          )}
          {hits.map((hit, i) => {
            const active = i === selected
            return (
              <button
                key={hit.path}
                type="button"
                onMouseEnter={() => setSelected(i)}
                onClick={() => onSelect(hit)}
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  alignItems: 'stretch',
                  gap: 4,
                  padding: '9px 12px',
                  borderRadius: 8,
                  border: '1px solid',
                  borderColor: active ? 'var(--border-strong, var(--border))' : 'transparent',
                  background: active ? 'var(--surface-active)' : 'transparent',
                  color: 'inherit',
                  textAlign: 'left',
                  cursor: 'pointer'
                }}
              >
                <div style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                  <FileText size={14} style={{ flexShrink: 0, opacity: 0.7 }} />
                  <span style={{ fontWeight: 600, fontSize: 13, color: 'var(--text-strong)', flex: 1, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                    {hit.name}
                  </span>
                  {hasMultipleWorkspaces && (
                    <span
                      style={{
                        display: 'inline-flex',
                        alignItems: 'center',
                        gap: 4,
                        fontSize: 11,
                        padding: '1px 6px',
                        borderRadius: 4,
                        background: 'var(--surface)',
                        color: 'var(--text-muted)',
                        flexShrink: 0
                      }}
                    >
                      <Folder size={11} />
                      {hit.workspaceName}
                    </span>
                  )}
                </div>
                {hit.snippet ? (
                  <div style={{ fontSize: 12, color: 'var(--text-muted)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap', paddingLeft: 22 }}>
                    {hit.line ? `L${hit.line} · ` : ''}
                    {hit.snippet}
                  </div>
                ) : (
                  <div style={{ fontSize: 11.5, color: 'var(--text-muted)', paddingLeft: 22 }}>
                    {hit.relPath}
                  </div>
                )}
              </button>
            )
          })}
        </div>
      </div>
    </Modal>
  )
}
