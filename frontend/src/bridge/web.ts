// window.markgo 的 Web 服务端实现：通过 HTTP RPC + SSE 与 cmd/markgo-server 通信，不依赖 @wailsio/runtime。
import { WEB_CAPABILITIES, type AgentEvent, type AppSettings, type BackupStatus, type FileUploadResult, type MarkGoApi, type SearchHit, type TeamUser, type TeamUserCreate, type TeamUserPatch, type TrashItem, type TyporaThemeImport, type UpdateProgress, type UploadEntry, type Workspace, type WorkspacePermission, type WorkspacePermissionsData, type WorkspaceVisibility } from '@shared/types'
import { toBase64, WEB_SHORTCUTS, writeHtml, writeImage } from './shared'
import { promptDialog } from '../lib/confirm'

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
  const path = method.split('/').map(encodeURIComponent).join('/')
  const res = await fetch(`/api/rpc/${path}`, {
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
  email?: string
  user?: string
  displayName?: string
  role?: 'admin' | 'member'
}

export async function checkWebAuth(): Promise<AuthStatus> {
  const res = await fetch('/api/auth/status', { credentials: 'same-origin' })
  if (!res.ok) return { authEnabled: false, authenticated: true }
  return (await res.json()) as AuthStatus
}

export async function loginWeb(email: string, password: string): Promise<{ ok: boolean; error?: string }> {
  const res = await fetch('/api/auth/login', {
    method: 'POST',
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password })
  })
  const data = (await res.json().catch(() => ({}))) as { ok?: boolean; error?: string }
  if (!res.ok || !data.ok) {
    return { ok: false, error: data.error || '邮箱或密码错误' }
  }
  return { ok: true }
}

export async function installWebBridge(): Promise<void> {
  const isMac = /mac/i.test(navigator.platform || navigator.userAgent)
  const platform = isMac ? 'darwin' : 'linux'
  const authStatus: AuthStatus = await checkWebAuth().catch(() => ({ authEnabled: false, authenticated: true, user: 'anonymous', role: 'admin' as const }))
  installWebShortcuts(isMac)
  ensureEventStream()
  if ('serviceWorker' in navigator && (window.isSecureContext || location.hostname === 'localhost' || location.hostname === '127.0.0.1')) {
    const registerSW = () => void navigator.serviceWorker.register('/sw.js').catch(() => {})
    if (document.readyState === 'complete') registerSW()
    else window.addEventListener('load', registerSW, { once: true })
  }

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

  // Web 模式下按浏览器/标签页隔离的个人视图与工作区状态，避免多用户或多标签页互相覆盖全局 settings.json
  const TAB_SCOPED_KEYS = new Set(['lastWorkspace', 'lastFile'])
  const CLIENT_LOCAL_KEYS = new Set([
    'lastWorkspace',
    'lastFile',
    'recentWorkspaces',
    'showSidebar',
    'showAgent',
    'sidebarView',
    'outlinePosition',
    'theme',
    'editorTheme',
    'editorWidth',
    'showDocumentTabs',
    'typewriterMode',
    'focusMode',
    'showHiddenFiles'
  ])
  const userScope = (authStatus.email || authStatus.user || 'anonymous').toLowerCase()
  const localPrefsKey = `markgo:web-prefs:${userScope}`
  const tabPrefsKey = `markgo:tab-prefs:${userScope}`

  const readStore = (storage: Storage, key: string): Record<string, unknown> => {
    try {
      const raw = storage.getItem(key)
      if (!raw) return {}
      const parsed = JSON.parse(raw)
      return parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {}
    } catch {
      return {}
    }
  }
  const writeStore = (storage: Storage, key: string, patch: Record<string, unknown>) => {
    try {
      const cur = readStore(storage, key)
      for (const [k, v] of Object.entries(patch)) {
        if (v === undefined || v === null) delete cur[k]
        else cur[k] = v
      }
      storage.setItem(key, JSON.stringify(cur))
    } catch {
      // 忽略隐私模式或配额异常
    }
  }

  let cachedServerSettings: AppSettings | null = null
  const mergeClientSettings = (server: AppSettings): AppSettings => {
    const localPrefs = readStore(window.localStorage, localPrefsKey)
    const tabPrefs = readStore(window.sessionStorage, tabPrefsKey)
    const merged: Record<string, unknown> = { ...server }
    for (const key of CLIENT_LOCAL_KEYS) {
      if (key in localPrefs) merged[key] = localPrefs[key]
    }
    for (const key of TAB_SCOPED_KEYS) {
      if (key in tabPrefs) merged[key] = tabPrefs[key]
    }
    // 若本地尚未记录工作区，回退到服务端默认工作区
    if (!merged.lastWorkspace) merged.lastWorkspace = server.lastWorkspace
    return merged as unknown as AppSettings
  }

  const getActiveWorkspace = (): string => {
    const tabPrefs = readStore(window.sessionStorage, tabPrefsKey)
    if (typeof tabPrefs.lastWorkspace === 'string' && tabPrefs.lastWorkspace) return tabPrefs.lastWorkspace
    const localPrefs = readStore(window.localStorage, localPrefsKey)
    if (typeof localPrefs.lastWorkspace === 'string' && localPrefs.lastWorkspace) return localPrefs.lastWorkspace
    return cachedServerSettings?.lastWorkspace || ''
  }

  const api: MarkGoApi = {
    capabilities: WEB_CAPABILITIES,
    platform,
    history: {
      document: (path) => rpc('history/document', path),
      list: (id) => rpc('history/list', id),
      load: (id) => rpc('history/load', id),
      bind: (id, path) => rpc('history/bind', id, path),
      delete: (id) => rpc('history/delete', id)
    },
    fonts: { list: async () => [] },
    settings: {
      get: async () => {
        const server = await rpc<AppSettings>('settings/get')
        cachedServerSettings = server
        return mergeClientSettings(server)
      },
      set: async (patch) => {
        const localPatch: Record<string, unknown> = {}
        const tabPatch: Record<string, unknown> = {}
        const serverPatch: Record<string, unknown> = {}
        for (const [k, v] of Object.entries(patch)) {
          if (CLIENT_LOCAL_KEYS.has(k)) {
            localPatch[k] = v
            if (TAB_SCOPED_KEYS.has(k)) tabPatch[k] = v
          } else {
            serverPatch[k] = v === undefined ? null : v
          }
        }
        if (Object.keys(localPatch).length > 0) writeStore(window.localStorage, localPrefsKey, localPatch)
        if (Object.keys(tabPatch).length > 0) writeStore(window.sessionStorage, tabPrefsKey, tabPatch)

        if (Object.keys(serverPatch).length > 0) {
          cachedServerSettings = await rpc<AppSettings>('settings/set', serverPatch)
        } else if (!cachedServerSettings) {
          cachedServerSettings = await rpc<AppSettings>('settings/get')
        }
        return mergeClientSettings(cachedServerSettings)
      },
      onChange: (cb) => on<null>('settings:changed', cb)
    },
    themes: {
      list: () => rpc('themes/list'),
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
      remove: (id) => rpc('themes/remove', id),
      openFolder: async () => {},
      onChange: (cb) => on<null>('themes:changed', () => cb())
    },
    fs: {
      openFolder: () => orNull(rpc('fs/open-folder')),
      openFile: async () => null,
      listTree: (root) => rpc('fs/list-tree', root),
      read: (p) => rpc('fs/read', p),
      write: (p, content) => rpc('fs/write', p, content),
      create: (dir, name, kind) => rpc('fs/create', dir, name, kind),
      rename: (p, name) => rpc('fs/rename', p, name),
      move: (p, dir) => rpc('fs/move', p, dir),
      remove: (p) => rpc('fs/remove', p),
      saveAs: async (content, suggestedName) => {
        const name = await promptDialog({
          title: '另存为',
          message: '文件将保存在当前知识库中。',
          defaultValue: suggestedName || '未命名.md',
          placeholder: '输入文件名（如 笔记.md）',
          confirmText: '保存'
        })
        if (!name) return null
        return orNull(rpc('fs/save-as', content, name, getActiveWorkspace()))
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
        const res = await rpc<{ ok: boolean; urls?: string[]; error?: string }>('image/upload-buffer', toBase64(buf), ext, '')
        if (!res.ok || !res.urls?.length) throw new Error(res.error || '上传图片失败')
        return res.urls[0]
      },
      exists: (p) => rpc('fs/exists', p),
      scratchPath: () => rpc('fs/scratch-path')
    },
    export: {
      formats: () => rpc('export/formats'),
      pandoc: (p) => rpc('export/pandoc-status', p),
      run: async (req) => {
        if (req.format === 'pdf') {
          window.print()
          return { path: 'print' }
        }
        const res = await rpc<{ path?: string; downloadUrl?: string; filename?: string; canceled?: boolean; error?: string }>('export/run', req)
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
      uploadPaths: (paths, docPath) => rpc('image/upload-paths', paths, docPath ?? ''),
      uploadBuffer: (data, ext, docPath) => rpc('image/upload-buffer', toBase64(data), ext, docPath ?? ''),
      testPicgo: () => rpc('image/test-picgo'),
      uploadToHost: (src, docPath) => rpc('image/upload-to-host', src, docPath ?? ''),
      download: (src, docPath) => rpc('image/download', src, docPath ?? ''),
      generate: (request) => rpc('image/generate', request),
      capabilities: (provider, model) => rpc('image/capabilities', provider, model),
      readReference: (src, docPath) => rpc('image/read-reference', src, docPath || ''),
      reveal: async () => false,
      pathForFile: () => ''
    },
    wechat: {
      testConnection: () => rpc('wechat/test'),
      publishDraft: (input) => rpc('wechat/publish', input)
    },
    backup: {
      status: () => rpc('backup/status'),
      test: () => rpc('backup/test'),
      run: () => rpc('backup/run'),
      onStatus: (cb) => on<BackupStatus>('backup:status', cb)
    },
    clipboard: { writeHtml, writeImage },
    shell: {
      openExternal: async (url) => {
        window.open(url, '_blank', 'noopener,noreferrer')
      }
    },
    ai: {
      start: () => rpc('ai/start'),
      stop: () => rpc('ai/stop'),
      prompt: (input) => rpc('ai/prompt', input),
      cancel: (channel) => rpc('ai/cancel', channel),
      respondPermission: (requestId, optionId) => void rpc('ai/respond-permission', requestId, optionId),
      resolveWrite: (requestId, accepted, content) => void rpc('ai/resolve-write', requestId, accepted, content ?? null),
      setActiveDoc: (path, markdown) => void rpc('ai/set-active-doc', path, markdown),
      markSaved: (path, content) => void rpc('ai/mark-saved', path, content),
      onEvent: (cb) => on<AgentEvent>('ai:event', cb)
    },
    app: {
      info: () => rpc('app/info'),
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
      email: authStatus.email || authStatus.user || '',
      user: authStatus.email || authStatus.user || 'admin',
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
      update: async (email: string, patch: TeamUserPatch) =>
        (await userApi<{ user: TeamUser }>('PATCH', `/api/users/${encodeURIComponent(email)}`, patch)).user,
      remove: async (email: string) => {
        await userApi('DELETE', `/api/users/${encodeURIComponent(email)}`)
      },
      changePassword: async (oldPassword: string, newPassword: string) => {
        await userApi('POST', '/api/users/me/password', { oldPassword, newPassword })
      }
    },
    workspaces: {
      list: async () => (await userApi<{ workspaces: Workspace[] }>('GET', '/api/workspaces')).workspaces ?? [],
      create: async (name: string) => (await userApi<{ workspace: Workspace }>('POST', '/api/workspaces', { name })).workspace,
      rename: async (id: string, name: string) =>
        (await userApi<{ workspace: Workspace }>('PATCH', `/api/workspaces/${encodeURIComponent(id)}`, { name })).workspace,
      remove: async (id: string) => {
        await userApi('DELETE', `/api/workspaces/${encodeURIComponent(id)}`)
      },
      moveEntry: async (path: string, targetWorkspaceId: string) => {
        const res = await userApi<{ path: string; movedAssets: number; copiedAssets: number }>('POST', '/api/workspaces/move', { path, targetWorkspaceId })
        return { path: res.path, movedAssets: res.movedAssets ?? 0, copiedAssets: res.copiedAssets ?? 0 }
      },
      getPermissions: async (id: string) => {
        const res = await userApi<WorkspacePermissionsData>('GET', `/api/workspaces/${encodeURIComponent(id)}/permissions`)
        return { workspace: res.workspace, members: res.members ?? [], users: res.users ?? [] }
      },
      updatePermissions: async (
        id: string,
        input: { visibility?: WorkspaceVisibility; ownerEmail?: string; members: { email: string; permission: WorkspacePermission }[] }
      ) => (await userApi<{ workspace: Workspace }>('PUT', `/api/workspaces/${encodeURIComponent(id)}/permissions`, input)).workspace,
      onChange: (cb) => on<null>('workspaces:changed', () => cb())
    },
    search: async (query: string, scope: 'all' | 'current', workspace?: string) => {
      const params = new URLSearchParams({ q: query, scope })
      if (workspace) params.set('workspace', workspace)
      const res = await userApi<{ hits: SearchHit[] }>('GET', `/api/search?${params.toString()}`)
      return res.hits ?? []
    },
    trash: {
      list: async () => (await userApi<{ items: TrashItem[] }>('GET', '/api/trash')).items ?? [],
      restore: async (name: string, targetWorkspaceId?: string) =>
        (await userApi<{ path: string }>('POST', '/api/trash/restore', { name, targetWorkspaceId })).path,
      remove: async (name: string) => {
        await userApi('DELETE', `/api/trash/${encodeURIComponent(name)}`)
      },
      empty: async () => {
        await userApi('DELETE', '/api/trash')
      }
    },
    uploadFiles: async (targetDir: string, entries: UploadEntry[]): Promise<FileUploadResult> => {
      const form = new FormData()
      form.append('targetDir', targetDir)
      for (const entry of entries) {
        form.append('paths', entry.relativePath || entry.file.name)
        form.append('files', entry.file, entry.file.name)
      }
      const res = await fetch('/api/upload', {
        method: 'POST',
        credentials: 'same-origin',
        body: form
      })
      if (res.status === 401) {
        window.dispatchEvent(new CustomEvent('markgo:auth-required'))
        throw new Error('登录已过期，请重新登录')
      }
      const body = (await res.json().catch(() => ({}))) as Partial<FileUploadResult> & { error?: string }
      if (!res.ok) {
        throw new Error(body.error || `上传失败（HTTP ${res.status}）`)
      }
      return {
        uploaded: body.uploaded ?? 0,
        skipped: body.skipped ?? 0,
        firstDocPath: body.firstDocPath,
        files: body.files ?? []
      }
    }
  }

  window.markgo = api
}
