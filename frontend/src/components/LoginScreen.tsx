import { useState, type FormEvent } from 'react'
import { loginWeb } from '../bridge/web'

export function LoginScreen({ onSuccess }: { onSuccess: () => void }) {
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const handleSubmit = async (e: FormEvent) => {
    e.preventDefault()
    const normalizedEmail = email.trim()
    if (!normalizedEmail) {
      setError('请输入邮箱')
      return
    }
    if (!password) {
      setError('请输入密码')
      return
    }
    setSubmitting(true)
    setError('')
    try {
      const res = await loginWeb(normalizedEmail, password)
      if (res.ok) {
        onSuccess()
      } else {
        setError(res.error || '登录失败')
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : '网络异常')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div
      style={{
        minHeight: '100vh',
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        background: 'var(--bg, #f7f7f5)',
        color: 'var(--fg, #1f2328)',
        padding: 20
      }}
    >
      <form
        onSubmit={handleSubmit}
        style={{
          width: '100%',
          maxWidth: 360,
          background: 'var(--panel, #ffffff)',
          border: '1px solid var(--border, #e5e7eb)',
          borderRadius: 12,
          padding: 28,
          boxShadow: '0 8px 30px rgba(0,0,0,0.06)',
          display: 'flex',
          flexDirection: 'column',
          gap: 14
        }}
      >
        <div style={{ textAlign: 'center', marginBottom: 4 }}>
          <h2 style={{ margin: 0, fontSize: 20, fontWeight: 600 }}>MarkGo</h2>
          <p style={{ margin: '6px 0 0', fontSize: 13, opacity: 0.7 }}>登录以访问自托管工作区</p>
        </div>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13 }}>
          <span>邮箱</span>
          <input
            type="email"
            autoComplete="email"
            autoFocus
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            placeholder="you@example.com"
            style={{
              padding: '8px 10px',
              borderRadius: 6,
              border: '1px solid var(--border, #d1d5db)',
              background: 'transparent',
              color: 'inherit'
            }}
          />
        </label>
        <label style={{ display: 'flex', flexDirection: 'column', gap: 6, fontSize: 13 }}>
          <span>密码</span>
          <input
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            placeholder="请输入密码"
            style={{
              padding: '8px 10px',
              borderRadius: 6,
              border: '1px solid var(--border, #d1d5db)',
              background: 'transparent',
              color: 'inherit'
            }}
          />
        </label>
        {error && <div style={{ color: '#dc2626', fontSize: 13 }}>{error}</div>}
        <button
          type="submit"
          disabled={submitting}
          className="btn primary"
          style={{
            marginTop: 4,
            padding: '9px 14px',
            borderRadius: 6,
            cursor: submitting ? 'wait' : 'pointer'
          }}
        >
          {submitting ? '登录中…' : '登录'}
        </button>
      </form>
    </div>
  )
}
