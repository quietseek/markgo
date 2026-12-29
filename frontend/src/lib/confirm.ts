/** 应用内确认框（替代原生 confirm，外观与应用一致）；由 ConfirmHost 渲染 */
export interface ConfirmOptions {
  title: string
  message?: string
  confirmText?: string
  cancelText?: string
  /** 危险操作：确认按钮显示为红色 */
  danger?: boolean
}

export interface ConfirmRequest extends ConfirmOptions {
  kind: 'confirm'
  resolve(ok: boolean): void
}

/** 应用内输入弹框（替代原生 prompt，外观与应用一致）；由 ConfirmHost 渲染 */
export interface PromptOptions {
  title: string
  message?: string
  placeholder?: string
  defaultValue?: string
  inputType?: 'text' | 'password'
  confirmText?: string
  cancelText?: string
}

export interface PromptRequest extends PromptOptions {
  kind: 'prompt'
  resolve(value: string | null): void
}

export type DialogRequest = ConfirmRequest | PromptRequest

let current: DialogRequest | null = null
const listeners = new Set<(req: DialogRequest | null) => void>()
const emit = () => listeners.forEach((l) => l(current))

export function subscribeConfirm(l: (req: DialogRequest | null) => void) {
  listeners.add(l)
  return () => {
    listeners.delete(l)
  }
}

function dismissCurrent() {
  if (!current) return
  if (current.kind === 'confirm') current.resolve(false)
  else current.resolve(null)
}

export function confirmDialog(opts: ConfirmOptions): Promise<boolean> {
  dismissCurrent()
  return new Promise((resolve) => {
    current = {
      ...opts,
      kind: 'confirm',
      resolve: (ok) => {
        current = null
        emit()
        resolve(ok)
      }
    }
    emit()
  })
}

export function promptDialog(opts: PromptOptions): Promise<string | null> {
  dismissCurrent()
  return new Promise((resolve) => {
    current = {
      ...opts,
      kind: 'prompt',
      resolve: (value) => {
        current = null
        emit()
        resolve(value)
      }
    }
    emit()
  })
}
