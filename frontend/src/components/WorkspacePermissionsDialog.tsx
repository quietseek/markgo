import { useEffect, useState } from 'react'
import { Lock, Shield, Users } from 'lucide-react'
import type { TeamUser, Workspace, WorkspaceMember, WorkspacePermission } from '@shared/types'
import { Modal } from './Modal'
import { toast } from '../lib/toast'

interface Props {
  workspace: Workspace
  onClose(): void
  onSaved(updated: Workspace): void
}

export function WorkspacePermissionsDialog({ workspace, onClose, onSaved }: Props) {
  const api = window.markgo
  const isAdmin = api.auth?.role === 'admin'
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [visibility, setVisibility] = useState<'shared' | 'private'>(workspace.visibility || 'shared')
  const [ownerEmail, setOwnerEmail] = useState(workspace.ownerEmail || '')
  const [users, setUsers] = useState<TeamUser[]>([])
  const [perms, setPerms] = useState<Record<string, WorkspacePermission | ''>>({})

  useEffect(() => {
    let alive = true
    const load = async () => {
      if (!api.workspaces?.getPermissions) return
      setLoading(true)
      try {
        const res = await api.workspaces.getPermissions(workspace.id)
        if (!alive) return
        setVisibility(res.workspace.visibility || 'shared')
        setOwnerEmail(res.workspace.ownerEmail || '')
        setUsers(res.users || [])
        const map: Record<string, WorkspacePermission | ''> = {}
        for (const m of res.members || []) {
          map[m.email.toLowerCase()] = m.permission
        }
        setPerms(map)
      } catch (err) {
        if (alive) toast((err as Error).message || '加载权限设置失败', 'error')
      } finally {
        if (alive) setLoading(false)
      }
    }
    void load()
    return () => {
      alive = false
    }
  }, [api.workspaces, workspace.id])

  const save = async () => {
    if (!api.workspaces?.updatePermissions) return
    setSaving(true)
    try {
      const members: { email: string; permission: WorkspacePermission }[] = []
      for (const u of users) {
        const email = u.email.toLowerCase()
        if (u.role === 'admin' || email === ownerEmail.toLowerCase()) continue
        const p = perms[email]
        if (p === 'read' || p === 'write') {
          members.push({ email: u.email, permission: p })
        }
      }
      const updated = await api.workspaces.updatePermissions(workspace.id, {
        visibility,
        ownerEmail: isAdmin ? ownerEmail : undefined,
        members
      })
      toast(`已更新「${updated.name}」权限`, 'success')
      onSaved(updated)
      onClose()
    } catch (err) {
      toast((err as Error).message || '保存权限失败', 'error')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Modal title={`权限设置 · ${workspace.name}`} onClose={onClose} width={520}>
      {loading ? (
        <div style={{ padding: '24px 0', textAlign: 'center', color: 'var(--text-muted)', fontSize: 13 }}>正在加载权限配置…</div>
      ) : (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 16 }}>
          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--text-muted)' }}>可见范围</div>
            <div style={{ display: 'grid', gridTemplateColumns: '1fr 1fr', gap: 8 }}>
              <button
                type="button"
                className={`btn${visibility === 'shared' ? ' primary' : ''}`}
                style={{ justifyContent: 'flex-start', padding: '10px 12px', gap: 8 }}
                onClick={() => setVisibility('shared')}
              >
                <Users size={15} />
                <div style={{ textAlign: 'left' }}>
                  <div style={{ fontSize: 13, fontWeight: 600 }}>全员共享</div>
                  <div style={{ fontSize: 11, opacity: 0.8 }}>所有成员默认可读写</div>
                </div>
              </button>
              <button
                type="button"
                className={`btn${visibility === 'private' ? ' primary' : ''}`}
                style={{ justifyContent: 'flex-start', padding: '10px 12px', gap: 8 }}
                onClick={() => setVisibility('private')}
              >
                <Lock size={15} />
                <div style={{ textAlign: 'left' }}>
                  <div style={{ fontSize: 13, fontWeight: 600 }}>仅指定成员</div>
                  <div style={{ fontSize: 11, opacity: 0.8 }}>按成员分配只读 / 读写</div>
                </div>
              </button>
            </div>
          </div>

          {isAdmin && (
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 12 }}>
              <span style={{ fontSize: 13, color: 'var(--text)' }}>所有者</span>
              <select
                value={ownerEmail}
                onChange={(e) => setOwnerEmail(e.target.value)}
                style={{
                  minWidth: 220,
                  padding: '6px 8px',
                  borderRadius: 6,
                  border: '1px solid var(--border)',
                  background: 'var(--bg)',
                  color: 'var(--text)',
                  fontSize: 13
                }}
              >
                <option value="">无（由管理员统一管理）</option>
                {users.map((u) => (
                  <option key={u.email} value={u.email}>
                    {u.displayName ? `${u.displayName} (${u.email})` : u.email}
                  </option>
                ))}
              </select>
            </div>
          )}

          <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
            <div style={{ fontSize: 12, fontWeight: 600, color: 'var(--text-muted)' }}>成员权限</div>
            {users.length === 0 ? (
              <div style={{ fontSize: 12, color: 'var(--text-muted)', padding: '8px 0' }}>暂无团队成员，可在「设置 → 团队成员」中添加。</div>
            ) : (
              <div
                style={{
                  display: 'flex',
                  flexDirection: 'column',
                  maxHeight: 240,
                  overflowY: 'auto',
                  border: '1px solid var(--border)',
                  borderRadius: 8
                }}
              >
                {users.map((u, idx) => {
                  const email = u.email.toLowerCase()
                  const isUserAdmin = u.role === 'admin'
                  const isOwner = ownerEmail.toLowerCase() === email
                  const curPerm = perms[email] ?? ''
                  return (
                    <div
                      key={u.email}
                      style={{
                        display: 'flex',
                        alignItems: 'center',
                        justifyContent: 'space-between',
                        gap: 10,
                        padding: '8px 12px',
                        borderTop: idx > 0 ? '1px solid var(--border)' : undefined
                      }}
                    >
                      <div style={{ minWidth: 0, flex: 1 }}>
                        <div style={{ fontSize: 13, fontWeight: 500, overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                          {u.displayName || u.email}
                        </div>
                        {u.displayName && (
                          <div style={{ fontSize: 11, color: 'var(--text-muted)', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                            {u.email}
                          </div>
                        )}
                      </div>
                      {isUserAdmin ? (
                        <span style={{ display: 'inline-flex', alignItems: 'center', gap: 4, fontSize: 12, color: 'var(--text-muted)' }}>
                          <Shield size={13} /> 管理员（全部权限）
                        </span>
                      ) : isOwner ? (
                        <span style={{ fontSize: 12, color: 'var(--text-muted)' }}>所有者（可管理）</span>
                      ) : (
                        <select
                          value={visibility === 'shared' && curPerm === 'write' ? '' : curPerm}
                          onChange={(e) => {
                            const val = e.target.value as WorkspacePermission | ''
                            setPerms((prev) => ({ ...prev, [email]: val }))
                          }}
                          style={{
                            padding: '4px 8px',
                            borderRadius: 6,
                            border: '1px solid var(--border)',
                            background: 'var(--bg)',
                            color: 'var(--text)',
                            fontSize: 12
                          }}
                        >
                          {visibility === 'shared' ? (
                            <>
                              <option value="">默认读写</option>
                              <option value="read">仅只读</option>
                            </>
                          ) : (
                            <>
                              <option value="">无权限</option>
                              <option value="read">只读</option>
                              <option value="write">读写</option>
                            </>
                          )}
                        </select>
                      )}
                    </div>
                  )
                })}
              </div>
            )}
          </div>

          <div style={{ display: 'flex', justifyContent: 'flex-end', gap: 8, marginTop: 4 }}>
            <button type="button" className="btn" onClick={onClose} disabled={saving}>
              取消
            </button>
            <button type="button" className="btn primary" onClick={() => void save()} disabled={saving}>
              {saving ? '保存中…' : '保存权限'}
            </button>
          </div>
        </div>
      )}
    </Modal>
  )
}
