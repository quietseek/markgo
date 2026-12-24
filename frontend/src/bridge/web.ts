// window.markgo 的 Web 服务端实现：通过 HTTP RPC + SSE 与 cmd/markgo-server 通信，不依赖 @wailsio/runtime。
import { WEB_CAPABILITIES, type AgentEvent, type BackupStatus, type MarkGoApi, type TeamUser, type TeamUserCreate, type TeamUserPatch, type TyporaThemeImport, type UpdateProgress } from '@shared/types'
import { toBase64, WEB_SHORTCUTS, writeHtml, writeImage } from './shared'

const CLIENT_ID = typeof crypto !== 'undefined' && 'randomUUID' in crypto ? crypto.randomUUID() : `tab-${Date.now().toString(36)}-${Math.random().toString(36).slice(2, 8)}`

const eventListeners = new Map<string, Set<(data: unknown) => void>>()
const menuListeners = new Set<(action: string) => void>()

let eventSource: EventSource | null = null

function ensureEventStream() {
  if (eventSource) return
  const es = new EventSource(`/api/events?clientId=${encodeURIComponent(CLIENT_ID)}`)
  es.onmessage = (msg) => {
    try {
      const payload = JSON.parse(msg.data) as { name: string; data: unknown }
      const listeners = eventListeners.get(payload.name)
      if (!listeners) return
      listeners.forEach((cb) => cb(payload.data))
    } catch {
      // 忽略心跳或格式异常消息
    }
  }
  eventSource = es
}

function on<T>(name: string, cb: (data: T) => void): () => void {
  ensureEventStream()
  let set = eventListeners.get(name)
  if (!set) {
    set = new Set()
    eventListeners.set(name, set)
  }
  const fn = cb as (data: unknown) => void
  set.add(fn)
  return () => {
    set?.delete(fn)
  }
}

async function rpc<T = unknown>(method: string, ...args: unknown[]): Promise<T> {
  const res = await fetch(`/api/rpc/${encodeURIComponent(method)}`, {
    method: 'POST',
    credentials: 'same-origin',
    headers: {
      'Content-Type': 'application/json',
      'X-MarkGo-Client-Id': CLIENT_ID
    },
    body: JSON.stringify({ args })
  })
  if (res.status === 401) {
    window.location.reload()
    throw new Error('登录已过期，请重新登录')
  }
  const body = (await res.json()) as { ok: boolean; data?: T; error?: string }
  if (!res.ok || !body.ok) {
    throw new Error(body.error || `请求失败（HTTP ${res.status}）`)
  }
  return body.data as T
}

const orNull = async (p: Promise<string>) => (await p) || null

function triggerDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  a.remove()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}

function pickLocalFiles(accept: string, multiple = false): Promise<File[]> {
  return new Promise((resolve) => {
    const input = document.createElement('input')
    input.type = 'file'
    input.accept = accept
    input.multiple = multiple
    input.onchange = () => resolve(Array.from(input.files ?? []))
    input.oncancel = () => resolve([])
    input.click()
  })
}

function installWebShortcuts(isMac: boolean) {
  window.addEventListener(
    'keydown',
    (e) => {
      const mod = isMac ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
      if (!mod || e.altKey) return
      const key = e.key.toLowerCase()
      const hit = WEB_SHORTCUTS.find((s) => s.key === key && !!s.shift === e.shiftKey)
      if (!hit) return
      e.preventDefault()
      e.stopPropagation()
      menuListeners.forEach((cb) => cb(hit.action))
    },
    true
  )
}

export interface AuthStatus {
  authEnabled: boolean
  authenticated: boolean
  user?: string
  displayName?: string
  role?: 'admin' | 'member'
}

export async function checkWebAuth(): Promise<AuthStatus> {
  const res = await fetch('/api/auth/status', { credentials: 'same-origin' })
  if (!res.ok) return { authEnabled: false, authenticated: true }
  return (await res.json()) as AuthStatus
}

export async function loginWeb(username: string, password: string): Promise<{ ok: boolean; error?: string }> {
  const res = await fetch('/api/auth/login', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ username, password })
  })
  const data = (await res.json().catch(() => ({}))) as { ok?: boolean; error?: string }
  if (!res.ok || !data.ok) {
    return { ok: false, error: data.error || '用户名或密码错误' }
  }
  return { ok: true }
}

export async function installWebBridge(): Promise<void> {
  const isMac = /mac/i.test(navigator.platform || navigator.userAgent)
  const platform = isMac ? 'darwin' : 'linux'
  const authStatus: AuthStatus = await checkWebAuth().catch(() => ({ authEnabled: false, authenticated: true, user: 'anonymous', role: 'admin' as const }))
  installWebShortcuts(isMac)
  ensureEventStream()

  async function userApi<T>(method: string, path: string, body?: unknown): Promise<T> {
    const res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
      body: body !== undefined ? JSON.stringify(body) : undefined
    })
    if (res.status === 401) {
      window.location.reload()
      throw new Error('登录已过期，请重新登录')
    }
    const data = (await res.json().catch(() => ({}))) as { ok?: boolean; error?: string } & T
    if (!res.ok || !data.ok) {
      throw new Error(data.error || `请求失败（HTTP ${res.status}）`)
    }
    return data
  }

  window.addEventListener('dragover', (e) => e.preventDefault())
  window.addEventListener('drop', (e) => e.preventDefault())

  const noop = () => {}
  const noopUnsub = () => noop

  const api: MarkGoApi = {
    capabilities: WEB_CAPABILITIES,
    platform,
    history: {
      document: (path) => rpc('HistoryDocument', path),
      list: (id) => rpc('HistoryList', id),
      load: (id) => rpc('HistoryLoad', id),
      bind: (id, path) => rpc('HistoryBind', id, path),
      delete: (id) => rpc('HistoryDelete', id)
    },
    fonts: { list: async () => [] },
    settings: {
      get: () => rpc('GetSettings'),
      set: (patch) => rpc('SetSettings', Object.fromEntries(Object.entries(patch).map(([k, v]) => [k, v === undefined ? null : v]))),
      onChange: (cb) => on<null>('settings:changed', cb)
    },
    themes: {
      list: () => rpc('ListThemes'),
      import: async (): Promise<TyporaThemeImport> => {
        const files = await pickLocalFiles('.css', true)
        if (!files.length) return { themes: [], errors: [] }
        const form = new FormData()
        for (const f of files) form.append('files', f, f.name)
        const res = await fetch('/api/themes/upload', { method: 'POST', credentials: 'same-origin', body: form })
        if (!res.ok) return { themes: [], errors: [`上传失败（HTTP ${res.status}）`] }
        return (await res.json()) as TyporaThemeImport
      },
      importFolder: async () => ({ themes: [], errors: ['Web 版请点击「导入主题」选择 .css 文件上传'] }),
      remove: (id) => rpc('RemoveTheme', id),
      openFolder: async () => {},
      onChange: (cb) => on<null>('themes:changed', () => cb())
    },
    fs: {
      openFolder: () => orNull(rpc('OpenFolder')),
      openFile: async () => null,
      listTree: (root) => rpc('ListTree', root),
      read: (p) => rpc('ReadFile', p),
      write: (p, content) => rpc('WriteFile', p, content),
      create: (dir, name, kind) => rpc('CreateEntry', dir, name, kind),
      rename: (p, name) => rpc('RenameEntry', p, name),
      move: (p, dir) => rpc('MoveEntry', p, dir),
      remove: (p) => rpc('RemoveEntry', p),
      saveAs: async (content, suggestedName) => {
        const name = window.prompt('另存为文件名（保存在当前工作区）', suggestedName || '未命名.md')
        if (!name || !name.trim()) return null
        return orNull(rpc('SaveAs', content, name.trim()))
      },
      reveal: async () => {},
      exportHtml: async (html, suggestedName) => {
        const filename = suggestedName?.endsWith('.html') ? suggestedName : `${suggestedName || 'document'}.html`
        triggerDownload(new Blob([html], { type: 'text/html;charset=utf-8' }), filename)
        return filename
      },
      saveFile: async (data, suggestedName) => {
        const blob = data.startsWith('data:') ? await (await fetch(data)).blob() : new Blob([data], { type: 'text/plain;charset=utf-8' })
        triggerDownload(blob, suggestedName || 'download')
        return suggestedName || 'download'
      },
      pickImage: async () => {
        const files = await pickLocalFiles('image/*', false)
        if (!files.length) return null
        const file = files[0]
        const ext = (file.name.split('.').pop() || 'png').toLowerCase()
        const buf = await file.arrayBuffer()
        const res = await rpc<{ ok: boolean; urls?: string[]; error?: string }>('UploadBuffer', toBase64(buf), ext, '')
        if (!res.ok || !res.urls?.length) throw new Error(res.error || '上传图片失败')
        return res.urls[0]
      },
      exists: (p) => rpc('Exists', p),
      scratchPath: () => rpc('ScratchPath')
    },
    export: {
      formats: () => rpc('ExportFormats'),
      pandoc: (p) => rpc('PandocStatus', p),
      run: async (req) => {
        if (req.format === 'pdf') {
          window.print()
          return { path: 'print' }
        }
        const res = await rpc<{ path?: string; downloadUrl?: string; filename?: string; canceled?: boolean; error?: string }>('ExportDocument', req)
        if (res.downloadUrl) {
          const a = document.createElement('a')
          a.href = res.downloadUrl
          a.download = res.filename || 'export'
          document.body.appendChild(a)
          a.click()
          a.remove()
        }
        return res
      },
      pickFile: async () => null,
      installCommand: async () => '',
      install: async () => ({ ok: false, error: 'Web 容器模式不支持在线安装系统工具' })
    },
    image: {
      uploadPaths: (paths, docPath) => rpc('UploadPaths', paths, docPath ?? ''),
      uploadBuffer: (data, ext, docPath) => rpc('UploadBuffer', toBase64(data), ext, docPath ?? ''),
      testPicgo: () => rpc('TestPicgo'),
      uploadToHost: (src, docPath) => rpc('UploadToHost', src, docPath ?? ''),
      download: (src, docPath) => rpc('DownloadImage', src, docPath ?? ''),
      generate: (request) => rpc('GenerateImage', request),
      capabilities: (provider, model) => rpc('ImageGenCapabilities', provider, model),
      readReference: (src, docPath) => rpc('ReadImageReference', src, docPath || ''),
      reveal: async () => false,
      pathForFile: () => ''
    },
    wechat: {
      testConnection: () => rpc('WechatTest'),
      publishDraft: (input) => rpc('WechatPublish', input)
    },
    backup: {
      status: () => rpc('BackupStatus'),
      test: () => rpc('BackupTest'),
      run: () => rpc('BackupNow'),
      onStatus: (cb) => on<BackupStatus>('backup:status', cb)
    },
    clipboard: { writeHtml, writeImage },
    shell: {
      openExternal: async (url) => {
        window.open(url, '_blank', 'noopener,noreferrer')
      }
    },
    ai: {
      start: () => rpc('AiStart'),
      stop: () => rpc('AiStop'),
      prompt: (input) => rpc('AiPrompt', input),
      cancel: (channel) => rpc('AiCancel', channel),
      respondPermission: (requestId, optionId) => void rpc('AiRespondPermission', requestId, optionId),
      resolveWrite: (requestId, accepted, content) => void rpc('AiResolveWrite', requestId, accepted, content ?? null),
      setActiveDoc: (path, markdown) => void rpc('AiSetActiveDoc', path, markdown),
      markSaved: (path, content) => void rpc('AiMarkSaved', path, content),
      onEvent: (cb) => on<AgentEvent>('ai:event', cb)
    },
    app: {
      info: () => rpc('AppInfo'),
      takeOpenPath: async () => null,
      checkUpdate: async () => ({ ok: true, current: '', latest: '', hasUpdate: false, url: '', installable: false }),
      installUpdate: async () => ({ ok: false, error: 'Docker 部署请通过拉取最新镜像更新' }),
      onUpdateProgress: () => noopUnsub(),
      onSaveRequest: () => noopUnsub()
    },
    window: {
      newWindow: async () => {
        window.open(window.location.href, '_blank')
      },
      claimDocument: async () => true,
      setOpenDocuments: async () => {},
      onDocumentsMoved: () => noopUnsub(),
      routeOpen: async () => false,
      completeClose: async () => {},
      onCloseRequest: () => noopUnsub(),
      setDark: noop,
      minimize: noop,
      toggleMaximize: noop,
      toggleFullscreen: noop,
      close: noop,
      nativeControls: false,
      onMaximizeChange: () => noopUnsub()
    },
    onMenu(cb) {
      menuListeners.add(cb)
      return () => menuListeners.delete(cb)
    },
    onOpenPath: () => noopUnsub(),
    onOpenWorkspace: (cb) => on<string>('open-workspace', cb),
    onWorkspaceChanged: (cb) => on<null>('fs:changed', () => cb()),
    auth: {
      authEnabled: authStatus.authEnabled,
      user: authStatus.user || 'admin',
      displayName: authStatus.displayName,
      role: authStatus.role || 'admin',
      logout: async () => {
        await fetch('/api/auth/logout', { method: 'POST', credentials: 'same-origin' })
        window.location.reload()
      }
    },
    users: {
      list: async () => (await userApi<{ users: TeamUser[] }>('GET', '/api/users')).users ?? [],
      create: async (input: TeamUserCreate) => (await userApi<{ user: TeamUser }>('POST', '/api/users', input)).user,
      update: async (username: string, patch: TeamUserPatch) =>
        (await userApi<{ user: TeamUser }>('PATCH', `/api/users/${encodeURIComponent(username)}`, patch)).user,
      remove: async (username: string) => {
        await userApi('DELETE', `/api/users/${encodeURIComponent(username)}`)
      },
      changePassword: async (oldPassword: string, newPassword: string) => {
        await userApi('POST', '/api/users/me/password', { oldPassword, newPassword })
      }
    }
  }

  window.markgo = api
}
