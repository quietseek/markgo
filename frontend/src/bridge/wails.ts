// window.markgo 的 Wails 实现：方法调用 Go 端 Bridge 服务（bridge.go），事件经 Wails 事件系统推送。
// 前端其余代码只依赖 MarkGoApi 接口（shared/types.ts），与底层运行时无关。
import { Call, Events } from '@wailsio/runtime'
import { DESKTOP_CAPABILITIES, type AgentEvent, type BackupStatus, type MarkGoApi, type UpdateProgress } from '@shared/types'
import { DESKTOP_SHORTCUTS, toBase64, writeHtml, writeImage } from './shared'

const call = <T = unknown>(method: string, ...args: unknown[]): Promise<T> => Call.ByName(`main.Bridge.${method}`, ...args) as Promise<T>

/** Go 端以空字符串表示「对话框已取消」 */
const orNull = async (p: Promise<string>) => (await p) || null

function on<T>(name: string, cb: (data: T) => void): () => void {
  return Events.On(name, (ev: { data: T }) => cb(ev.data))
}

const menuListeners = new Set<(action: string) => void>()

function installShortcuts() {
  window.addEventListener(
    'keydown',
    (e) => {
      if (!e.ctrlKey || e.altKey || e.metaKey) return
      const key = e.key.toLowerCase()
      const hit = DESKTOP_SHORTCUTS.find((s) => s.key === key && !!s.shift === e.shiftKey)
      if (!hit) return
      e.preventDefault()
      e.stopPropagation()
      menuListeners.forEach((cb) => cb(hit.action))
    },
    true
  )
}

/** 网页链接在系统浏览器中打开；拖到编辑区以外的文件不让窗口跳转过去 */
function installNavigationGuards() {
  document.addEventListener('click', (e) => {
    const a = (e.target as Element | null)?.closest?.('a[href]') as HTMLAnchorElement | null
    if (!a || e.defaultPrevented || !/^https?:/i.test(a.href) || a.origin === location.origin) return
    e.preventDefault()
    void call('OpenExternal', a.href)
  })
  window.open = ((url?: string | URL) => {
    if (url && /^https?:/i.test(String(url))) void call('OpenExternal', String(url))
    return null
  }) as typeof window.open
  window.addEventListener('dragover', (e) => e.preventDefault())
  window.addEventListener('drop', (e) => e.preventDefault())
}

export async function installWailsBridge(): Promise<void> {
  // 页面（重新）加载期间收到的「打开文件」请求先排队，由前端启动后取走
  const [platform, nativeControls] = await Promise.all([call<string>('Platform'), call<boolean>('NativeControls'), call('PageLoading')])
  if (platform !== 'darwin') installShortcuts()
  installNavigationGuards()
  window.addEventListener('focus', () => void call('FocusWindow'))

  const api: MarkGoApi = {
    capabilities: DESKTOP_CAPABILITIES,
    history: {
      document: (path) => call('HistoryDocument', path),
      list: (id) => call('HistoryList', id),
      load: (id) => call('HistoryLoad', id),
      bind: (id, path) => call('HistoryBind', id, path),
      delete: (id) => call('HistoryDelete', id)
    },
    fonts: { list: () => call('ListFonts') },
    settings: {
      get: () => call('GetSettings'),
      // undefined 表示删除该项（如关闭文件夹时的 lastWorkspace），JSON 会丢弃 undefined，改为 null 传给 Go
      set: (patch) => call('SetSettings', Object.fromEntries(Object.entries(patch).map(([k, v]) => [k, v === undefined ? null : v]))),
      onChange: (cb) => on<null>('settings:changed', cb)
    },
    themes: {
      list: () => call('ListThemes'),
      import: () => call('ImportTheme'),
      importFolder: () => call('ImportThemeFolder'),
      remove: (id) => call('RemoveTheme', id),
      openFolder: () => call('OpenThemesFolder'),
      onChange: (cb) => on<null>('themes:changed', () => cb())
    },
    fs: {
      openFolder: () => orNull(call('OpenFolder')),
      openFile: () => orNull(call('OpenFile')),
      listTree: (root) => call('ListTree', root),
      read: (p) => call('ReadFile', p),
      write: (p, content) => call('WriteFile', p, content),
      create: (dir, name, kind) => call('CreateEntry', dir, name, kind),
      rename: (p, name) => call('RenameEntry', p, name),
      move: (p, dir) => call('MoveEntry', p, dir),
      remove: (p) => call('RemoveEntry', p),
      saveAs: (content, name) => orNull(call('SaveAs', content, name)),
      reveal: (p) => call('Reveal', p),
      exportHtml: (html, name) => orNull(call('ExportHtml', html, name)),
      saveFile: (data, name) => orNull(call('SaveFile', data, name)),
      pickImage: () => orNull(call('PickImage')),
      exists: (p) => call('Exists', p),
      scratchPath: () => call('ScratchPath')
    },
    export: {
      formats: () => call('ExportFormats'),
      pandoc: (p) => call('PandocStatus', p),
      run: (req) => call('ExportDocument', req),
      pickFile: (kind) => orNull(call('PickExportFile', kind)),
      installCommand: (tool) => call('InstallCommand', tool),
      install: (tool) => call('InstallTool', tool)
    },
    image: {
      uploadPaths: (paths, docPath) => call('UploadPaths', paths, docPath ?? ''),
      uploadBuffer: (data, ext, docPath) => call('UploadBuffer', toBase64(data), ext, docPath ?? ''),
      testPicgo: () => call('TestPicgo'),
      uploadToHost: (src, docPath) => call('UploadToHost', src, docPath ?? ''),
      download: (src, docPath) => call('DownloadImage', src, docPath ?? ''),
      generate: (request) => call('GenerateImage', request),
      capabilities: (provider, model) => call('ImageGenCapabilities', provider, model),
      readReference: (src, docPath) => call('ReadImageReference', src, docPath || ''),
      reveal: (src, docPath) => call('RevealImage', src, docPath ?? ''),
      // 网页拖放拿不到文件的磁盘路径，由调用方改为上传文件内容
      pathForFile: () => ''
    },
    wechat: {
      testConnection: () => call('WechatTest'),
      publishDraft: (input) => call('WechatPublish', input)
    },
    backup: {
      status: () => call('BackupStatus'),
      test: () => call('BackupTest'),
      run: () => call('BackupNow'),
      onStatus: (cb) => on<BackupStatus>('backup:status', cb)
    },
    clipboard: { writeHtml, writeImage },
    shell: {
      openExternal: (url) => call('OpenExternal', url)
    },
    ai: {
      start: () => call('AiStart'),
      stop: () => call('AiStop'),
      prompt: (input) => call('AiPrompt', input),
      cancel: (channel) => call('AiCancel', channel),
      respondPermission: (requestId, optionId) => void call('AiRespondPermission', requestId, optionId),
      resolveWrite: (requestId, accepted, content) => void call('AiResolveWrite', requestId, accepted, content ?? null),
      setActiveDoc: (path, markdown) => void call('AiSetActiveDoc', path, markdown),
      markSaved: (path, content) => void call('AiMarkSaved', path, content),
      onEvent: (cb) => on<AgentEvent>('ai:event', cb)
    },
    platform,
    app: {
      info: () => call('AppInfo'),
      takeOpenPath: () => call('TakeOpenPath'),
      checkUpdate: (manual = true) => call('CheckUpdate', manual),
      installUpdate: () => call('InstallUpdate'),
      onUpdateProgress: (cb) => on<UpdateProgress>('update:progress', cb),
      onSaveRequest: (cb) => on<null>('app:save', () => cb())
    },
    window: {
      newWindow: () => call('NewWindow'),
      claimDocument: (path) => call('ClaimDocument', path),
      setOpenDocuments: (paths) => call('SetOpenDocuments', paths),
      onDocumentsMoved: (cb) => on('documents:moved', cb),
      routeOpen: (path, kind, forceNew = false) => call('RouteOpen', path, kind, forceNew),
      completeClose: (saved) => call('CompleteClose', saved),
      onCloseRequest: (cb) => on<null>('window:close-request', cb),
      setDark: (dark, bg = '') => void call('SetDark', dark, bg),
      minimize: () => void call('Minimize'),
      toggleMaximize: () => void call('ToggleMaximize'),
      toggleFullscreen: () => void call('ToggleFullscreen'),
      close: () => void call('CloseWindow'),
      nativeControls,
      onMaximizeChange: (cb) => on<boolean>('window:maximized', cb)
    },
    onMenu(cb) {
      menuListeners.add(cb)
      const off = on<string>('menu', cb)
      return () => {
        menuListeners.delete(cb)
        off()
      }
    },
    onOpenPath: (cb) => on<string>('open-path', cb),
    onOpenWorkspace: (cb) => on<string>('open-workspace', cb)
  }
  window.markgo = api
}
