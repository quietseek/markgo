import { useEffect, useState } from 'react'
import { Loader2, Lock, Shield, Users } from 'lucide-react'
import type { TeamUser, Workspace, WorkspacePermission } from '@shared/types'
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
      <div className="modal-body perm-dialog-body">
        {loading ? (
          <div className="perm-loading">
            <Loader2 size={15} className="spin" /> 正在加载权限配置…
          </div>
        ) : (
          <>
            <div className="perm-section">
              <div className="perm-label">可见范围</div>
              <div className="perm-vis-grid">
                <button
                  type="button"
                  className={`perm-vis-card${visibility === 'shared' ? ' active' : ''}`}
                  onClick={() => setVisibility('shared')}
                >
                  <Users size={16} className="perm-vis-icon" />
                  <div className="perm-vis-text">
                    <div className="perm-vis-title">全员共享</div>
                    <div className="perm-vis-desc">所有成员默认可读写</div>
                  </div>
                </button>
                <button
                  type="button"
                  className={`perm-vis-card${visibility === 'private' ? ' active' : ''}`}
                  onClick={() => setVisibility('private')}
                >
                  <Lock size={16} className="perm-vis-icon" />
                  <div className="perm-vis-text">
                    <div className="perm-vis-title">仅指定成员</div>
                    <div className="perm-vis-desc">按成员分配只读 / 读写</div>
                  </div>
                </button>
              </div>
            </div>

            {isAdmin && (
              <div className="perm-owner-row">
                <span className="perm-label" style={{ margin: 0 }}>所有者</span>
                <select className="perm-select perm-owner-select" value={ownerEmail} onChange={(e) => setOwnerEmail(e.target.value)}>
                  <option value="">无（由管理员统一管理）</option>
                  {users.map((u) => (
                    <option key={u.email} value={u.email}>
                      {u.displayName ? `${u.displayName} (${u.email})` : u.email}
                    </option>
                  ))}
                </select>
              </div>
            )}

            <div className="perm-section">
              <div className="perm-label">成员权限</div>
              {users.length === 0 ? (
                <div className="perm-empty">暂无团队成员，可在「设置 → 团队成员」中添加。</div>
              ) : (
                <div className="perm-member-list">
                  {users.map((u) => {
                    const email = u.email.toLowerCase()
                    const isUserAdmin = u.role === 'admin'
                    const isOwner = ownerEmail.toLowerCase() === email
                    const curPerm = perms[email] ?? ''
                    return (
                      <div key={u.email} className="perm-member-row">
                        <div className="perm-member-info">
                          <div className="perm-member-name">{u.displayName || u.email}</div>
                          {u.displayName && <div className="perm-member-email">{u.email}</div>}
                        </div>
                        {isUserAdmin ? (
                          <span className="perm-role-badge">
                            <Shield size={13} /> 管理员（全部权限）
                          </span>
                        ) : isOwner ? (
                          <span className="perm-role-badge">所有者（可管理）</span>
                        ) : (
                          <select
                            className="perm-select"
                            value={visibility === 'shared' && curPerm === 'write' ? '' : curPerm}
                            onChange={(e) => {
                              const val = e.target.value as WorkspacePermission | ''
                              setPerms((prev) => ({ ...prev, [email]: val }))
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
          </>
        )}
      </div>
      <div className="modal-footer">
        <button type="button" className="btn" onClick={onClose} disabled={saving}>
          取消
        </button>
        <button type="button" className="btn primary" onClick={() => void save()} disabled={loading || saving}>
          {saving ? '保存中…' : '保存权限'}
        </button>
      </div>
    </Modal>
  )
}
