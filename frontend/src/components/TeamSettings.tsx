import { useEffect, useState, type FormEvent } from 'react'
import { KeyRound, Shield, Trash2, UserCheck, UserPlus, UserX } from 'lucide-react'
import type { TeamUser } from '@shared/types'
import { toast } from '../lib/toast'
import { confirmDialog, promptDialog } from '../lib/confirm'
import { Select } from './Select'

export function TeamSettings() {
  const usersApi = window.markgo.users
  const auth = window.markgo.auth
  const isAdmin = auth?.role === 'admin'
  const authEnabled = !!auth?.authEnabled

  const [users, setUsers] = useState<TeamUser[]>([])
  const [loading, setLoading] = useState(false)

  // 新增成员 / 初始化管理员表单
  const [email, setEmail] = useState('')
  const [displayName, setDisplayName] = useState('')
  const [password, setPassword] = useState('')
  const [role, setRole] = useState<'admin' | 'member'>('member')
  const [submitting, setSubmitting] = useState(false)

  // 修改本人密码表单
  const [oldPwd, setOldPwd] = useState('')
  const [newPwd, setNewPwd] = useState('')
  const [changingPwd, setChangingPwd] = useState(false)

  const reload = async () => {
    if (!usersApi || !isAdmin) return
    setLoading(true)
    try {
      setUsers(await usersApi.list())
    } catch (err) {
      toast((err as Error).message || '加载成员列表失败', 'error')
    } finally {
      setLoading(false)
    }
  }

  useEffect(() => {
    void reload()
  }, [])

  if (!usersApi || !auth) return null

  const handleCreate = async (e: FormEvent) => {
    e.preventDefault()
    const normalizedEmail = email.trim().toLowerCase()
    if (!normalizedEmail || !password) {
      toast('请填写邮箱和密码', 'error')
      return
    }
    setSubmitting(true)
    try {
      await usersApi.create({
        email: normalizedEmail,
        displayName: displayName.trim() || undefined,
        password,
        role: authEnabled ? role : 'admin'
      })
      if (!authEnabled) {
        toast('已创建管理员并启用团队登录鉴权，正在刷新页面…', 'success')
        setTimeout(() => window.location.reload(), 600)
        return
      }
      toast(`已添加成员「${normalizedEmail}」`, 'success')
      setEmail('')
      setDisplayName('')
      setPassword('')
      setRole('member')
      await reload()
    } catch (err) {
      toast((err as Error).message || '创建失败', 'error')
    } finally {
      setSubmitting(false)
    }
  }

  const handleToggleRole = async (u: TeamUser) => {
    const nextRole = u.role === 'admin' ? 'member' : 'admin'
    try {
      await usersApi.update(u.email, { role: nextRole })
      toast(`已将「${u.email}」设为${nextRole === 'admin' ? '管理员' : '普通成员'}`, 'success')
      await reload()
    } catch (err) {
      toast((err as Error).message || '更新角色失败', 'error')
    }
  }

  const handleToggleDisabled = async (u: TeamUser) => {
    try {
      await usersApi.update(u.email, { disabled: !u.disabled })
      toast(u.disabled ? `已重新启用「${u.email}」` : `已禁用「${u.email}」，其当前登录将立即失效`, 'success')
      await reload()
    } catch (err) {
      toast((err as Error).message || '操作失败', 'error')
    }
  }

  const handleResetPassword = async (u: TeamUser) => {
    const next = await promptDialog({
      title: `重置「${u.email}」的密码`,
      placeholder: '输入新密码（至少 6 位）',
      inputType: 'password',
      confirmText: '重置'
    })
    if (!next) return
    try {
      await usersApi.update(u.email, { password: next })
      toast(`已重置「${u.email}」的密码`, 'success')
    } catch (err) {
      toast((err as Error).message || '重置密码失败', 'error')
    }
  }

  const handleDelete = async (u: TeamUser) => {
    const ok = await confirmDialog({
      title: `删除成员「${u.email}」？`,
      message: '删除后该账号将无法继续登录，此操作不可撤销。',
      confirmText: '删除',
      danger: true
    })
    if (!ok) return
    try {
      await usersApi.remove(u.email)
      toast(`已删除成员「${u.email}」`, 'success')
      await reload()
    } catch (err) {
      toast((err as Error).message || '删除失败', 'error')
    }
  }

  const handleChangeMyPassword = async (e: FormEvent) => {
    e.preventDefault()
    if (!oldPwd || !newPwd) {
      toast('请填写当前密码与新密码', 'error')
      return
    }
    setChangingPwd(true)
    try {
      await usersApi.changePassword(oldPwd, newPwd)
      toast('密码已更新', 'success')
      setOldPwd('')
      setNewPwd('')
    } catch (err) {
      toast((err as Error).message || '修改密码失败', 'error')
    } finally {
      setChangingPwd(false)
    }
  }

  // 尚未启用账号鉴权时，引导创建首个管理员
  if (!authEnabled) {
    return (
      <>
        <h4 className="settings-section">启用团队账号管理</h4>
        <p className="note" style={{ marginBottom: 14 }}>
          当前工作区处于免登模式。可通过环境变量 <code>MARKGO_ADMIN_EMAIL</code> / <code>MARKGO_ADMIN_PASSWORD</code> 初始化，或在此创建首个管理员账号以启用邮箱登录鉴权（账号持久化保存在容器的 <code>/data/users.db</code>）。
        </p>
        <form onSubmit={handleCreate} className="int-detail" style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 16 }}>
          <div className="row" style={{ gap: 8 }}>
            <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="管理员邮箱（如 admin@example.com）" />
            <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} placeholder="显示昵称（可选）" />
          </div>
          <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="登录密码（至少 6 位）" />
          <div className="row end">
            <button type="submit" className="btn primary" disabled={submitting}>
              <UserPlus size={14} /> {submitting ? '创建中…' : '创建管理员并开启鉴权'}
            </button>
          </div>
        </form>
      </>
    )
  }

  return (
    <>
      <h4 className="settings-section">我的账号（{auth.displayName || auth.user} · {isAdmin ? '管理员' : '成员'}）</h4>
      <form onSubmit={handleChangeMyPassword} className="int-detail" style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 14, marginBottom: 20 }}>
        <div className="row" style={{ gap: 8 }}>
          <input type="password" value={oldPwd} onChange={(e) => setOldPwd(e.target.value)} placeholder="当前密码" />
          <input type="password" value={newPwd} onChange={(e) => setNewPwd(e.target.value)} placeholder="新密码（至少 6 位）" />
          <button type="submit" className="btn" disabled={changingPwd} style={{ whiteSpace: 'nowrap' }}>
            {changingPwd ? '保存中…' : '修改密码'}
          </button>
        </div>
      </form>

      {isAdmin && (
        <>
          <h4 className="settings-section">团队成员（{users.length}）</h4>
          <div className="int-list" style={{ marginBottom: 16 }}>
            {loading && users.length === 0 && <p className="note">加载中…</p>}
            {users.map((u) => {
              const isSelf = u.email === (auth.email || auth.user)
              return (
                <div key={u.email} className="int-card">
                  <div className="int-row">
                    <span className="int-avatar">{(u.displayName || u.email)[0]?.toUpperCase() || 'U'}</span>
                    <div className="int-main">
                      <div className="int-name">
                        {u.displayName ? `${u.displayName} (${u.email})` : u.email}
                        <span className={`int-badge${u.role === 'admin' ? ' ok' : ''}`}>{u.role === 'admin' ? '管理员' : '成员'}</span>
                        {u.disabled && <span className="int-badge err">已禁用</span>}
                        {isSelf && <span className="int-badge">当前</span>}
                      </div>
                      <div className="int-desc">创建于 {new Date(u.createdAt).toLocaleDateString()}</div>
                    </div>
                    <button className="icon-btn" title={u.role === 'admin' ? '降级为成员' : '设为管理员'} onClick={() => void handleToggleRole(u)}>
                      <Shield size={15} />
                    </button>
                    <button className="icon-btn" title="重置密码" onClick={() => void handleResetPassword(u)}>
                      <KeyRound size={15} />
                    </button>
                    <button className="icon-btn" title={u.disabled ? '重新启用' : '禁用账号'} disabled={isSelf} onClick={() => void handleToggleDisabled(u)}>
                      {u.disabled ? <UserCheck size={15} /> : <UserX size={15} />}
                    </button>
                    <button className="icon-btn" title="删除成员" disabled={isSelf} onClick={() => void handleDelete(u)}>
                      <Trash2 size={15} />
                    </button>
                  </div>
                </div>
              )
            })}
          </div>

          <h4 className="settings-section">添加成员</h4>
          <form onSubmit={handleCreate} className="int-detail" style={{ border: '1px solid var(--border)', borderRadius: 10, padding: 14 }}>
            <div className="row" style={{ gap: 8 }}>
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} placeholder="成员邮箱（如 user@example.com）" />
              <input value={displayName} onChange={(e) => setDisplayName(e.target.value)} placeholder="显示昵称（可选）" />
            </div>
            <div className="row" style={{ gap: 8 }}>
              <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="初始密码（至少 6 位）" />
              <Select
                value={role}
                options={[
                  { value: 'member', label: '普通成员' },
                  { value: 'admin', label: '管理员' }
                ]}
                onChange={(v) => setRole(v as 'admin' | 'member')}
              />
              <button type="submit" className="btn primary" disabled={submitting} style={{ whiteSpace: 'nowrap' }}>
                <UserPlus size={14} /> {submitting ? '添加中…' : '添加'}
              </button>
            </div>
          </form>
        </>
      )}
    </>
  )
}
