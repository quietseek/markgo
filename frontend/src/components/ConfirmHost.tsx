import { useEffect, useRef, useState, type FormEvent } from 'react'
import { AlertTriangle } from 'lucide-react'
import { subscribeConfirm, type DialogRequest } from '../lib/confirm'

export function ConfirmHost() {
  const [req, setReq] = useState<DialogRequest | null>(null)
  const [value, setValue] = useState('')
  const okRef = useRef<HTMLButtonElement>(null)
  const inputRef = useRef<HTMLInputElement>(null)
  useEffect(() => subscribeConfirm(setReq), [])

  useEffect(() => {
    if (!req) return
    if (req.kind === 'prompt') {
      setValue(req.defaultValue ?? '')
      window.requestAnimationFrame(() => {
        inputRef.current?.focus()
        if (req.defaultValue) inputRef.current?.select()
      })
    } else {
      okRef.current?.focus()
    }
    // 捕获阶段处理，避免 Esc 同时关闭下面的设置等对话框
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return
      e.stopPropagation()
      e.preventDefault()
      if (req.kind === 'confirm') req.resolve(false)
      else req.resolve(null)
    }
    window.addEventListener('keydown', onKey, true)
    return () => window.removeEventListener('keydown', onKey, true)
  }, [req])

  if (!req) return null

  if (req.kind === 'prompt') {
    const trimmed = value.trim()
    const submit = (e: FormEvent) => {
      e.preventDefault()
      if (!trimmed) return
      req.resolve(trimmed)
    }
    return (
      <div className="modal-backdrop confirm-backdrop" onMouseDown={(e) => e.target === e.currentTarget && req.resolve(null)}>
        <form className="modal confirm-dialog" role="dialog" aria-label={req.title} onSubmit={submit}>
          <div className="confirm-body">
            <div style={{ flex: 1, minWidth: 0 }}>
              <h3>{req.title}</h3>
              {req.message && <p>{req.message}</p>}
              <input
                ref={inputRef}
                type={req.inputType ?? 'text'}
                value={value}
                placeholder={req.placeholder}
                onChange={(e) => setValue(e.target.value)}
                style={{
                  marginTop: 10,
                  width: '100%',
                  padding: '8px 10px',
                  borderRadius: 6,
                  border: '1px solid var(--border-strong, var(--border))',
                  background: 'var(--bg)',
                  color: 'var(--text-strong)',
                  fontSize: 13
                }}
              />
            </div>
          </div>
          <div className="confirm-actions">
            <button type="button" className="btn" onClick={() => req.resolve(null)}>
              {req.cancelText ?? '取消'}
            </button>
            <button type="submit" className="btn primary" disabled={!trimmed}>
              {req.confirmText ?? '确定'}
            </button>
          </div>
        </form>
      </div>
    )
  }

  return (
    <div className="modal-backdrop confirm-backdrop" onMouseDown={(e) => e.target === e.currentTarget && req.resolve(false)}>
      <div className="modal confirm-dialog" role="alertdialog" aria-label={req.title}>
        <div className="confirm-body">
          {req.danger && (
            <span className="confirm-icon">
              <AlertTriangle size={18} />
            </span>
          )}
          <div>
            <h3>{req.title}</h3>
            {req.message && <p>{req.message}</p>}
          </div>
        </div>
        <div className="confirm-actions">
          <button className="btn" onClick={() => req.resolve(false)}>
            {req.cancelText ?? '取消'}
          </button>
          <button ref={okRef} className={`btn ${req.danger ? 'danger' : 'primary'}`} onClick={() => req.resolve(true)}>
            {req.confirmText ?? '确定'}
          </button>
        </div>
      </div>
    </div>
  )
}
