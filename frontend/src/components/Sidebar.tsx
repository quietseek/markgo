import { useEffect, useMemo, useRef, useState, type DragEvent } from 'react'
import {
  Check,
  ChevronDown,
  ChevronRight,
  Cloud,
  CloudOff,
  CloudUpload,
  FilePlus2,
  FileText,
  Folder,
  FolderOpen,
  FolderPlus,
  CircleArrowUp,
  Info,
  Keyboard,
  List,
  ListTree,
  LogOut,
  PanelLeft,
  RefreshCw,
  Search,
  Settings,
  Trash2,
  Upload
} from 'lucide-react'
import { DESKTOP_CAPABILITIES, type BackupStatus, type FileNode, type UploadEntry, type Workspace } from '@shared/types'
import type { HeadingInfo } from './Editor'
import type { OutlineLevelRange } from '../lib/outline'
import { OutlinePanel } from './OutlinePanel'
import { basename, dirname, isInside } from '../lib/assets'

export type SidebarTab = 'files' | 'outline'

interface Props {
  tab: SidebarTab
  onTab(tab: SidebarTab): void
  workspace?: string
  workspaces?: Workspace[]
  recentWorkspaces: string[]
  tree: FileNode[]
  activePath?: string
  /** 当前打开的是未命名草稿 */
  isScratch: boolean
  headings: HeadingInfo[]
  activeHeadingIndex: number
  outlineLevelRange: OutlineLevelRange
  onOutlineLevelRangeChange(range: OutlineLevelRange): void
  collapsedOutlineKeys: ReadonlySet<string>
  onCollapsedOutlineKeysChange(next: Set<string>): void
  onOpenFolder(): void
  onOpenWorkspace(dir: string): void
  onCloseWorkspace(): void
  onCreateWorkspace?(): void
  onRenameWorkspace?(ws: Workspace): void
  onDeleteWorkspace?(ws: Workspace): void
  onManageWorkspacePermissions?(ws: Workspace): void
  onMoveToWorkspace?(node: FileNode): void
  onQuickSearch?(): void
  onOpenTrash?(): void
  onUpload?(targetDir: string, entries: UploadEntry[]): void
  onOpenFile(path: string): void
  onOpenInNewWindow(path: string): void
  onRefresh(): void
  onCreate(dir: string, kind: 'file' | 'dir'): void
  onRename(path: string, name: string): void
  onDelete(path: string): void
  onReveal(path: string): void
  /** 导出文档（先打开该文档） */
  onExport(path: string): void
  /** 把文件或文件夹移动到另一个文件夹 */
  onMove(path: string, destDir: string): void
  /** 文件的显示方式：文件树或平铺列表 */
  view: 'tree' | 'list'
  outlinePosition: 'tab' | 'below-files'
  onView(view: 'tree' | 'list'): void
  onHeadingClick(index: number): void
  onSettings(): void
  onShortcuts(): void
  onAbout(): void
  onUpdate(): void
  /** 检测到新版本时在更新按钮上显示提示点 */
  hasUpdate: boolean
  backupEnabled?: boolean
  backupStatus?: BackupStatus
  onBackup?(): void
  onToggleSidebar?(): void
}

type Menu = { x: number; y: number; node: FileNode | null }

/** 拖动数据类型：文件树中拖动的路径 */
const DRAG_TYPE = 'application/x-markgo-path'

/** 平铺列表：所有笔记按名称排序 */
function flatten(nodes: FileNode[], out: FileNode[] = []): FileNode[] {
  for (const n of nodes) {
    if (n.type === 'file') out.push(n)
    else if (n.children) flatten(n.children, out)
  }
  return out
}
const collator = new Intl.Collator('zh-CN', { numeric: true })
const displayName = (node: FileNode) => (node.type === 'file' ? node.name.replace(/\.(md|markdown)$/i, '') : node.name)

type WebkitEntry = {
  isFile: boolean
  isDirectory: boolean
  name: string
  file?: (cb: (f: File) => void, err?: (e: unknown) => void) => void
  createReader?: () => { readEntries: (cb: (entries: WebkitEntry[]) => void, err?: (e: unknown) => void) => void }
}

async function readEntryRecursive(entry: WebkitEntry, prefix: string, out: UploadEntry[]): Promise<void> {
  if (entry.isFile && entry.file) {
    const file = await new Promise<File | null>((resolve) => entry.file!((f) => resolve(f), () => resolve(null)))
    if (file) out.push({ file, relativePath: prefix ? `${prefix}/${file.name}` : file.name })
    return
  }
  if (entry.isDirectory && entry.createReader) {
    const reader = entry.createReader()
    const nextPrefix = prefix ? `${prefix}/${entry.name}` : entry.name
    while (true) {
      const batch = await new Promise<WebkitEntry[]>((resolve) => reader.readEntries((items) => resolve(items), () => resolve([])))
      if (!batch.length) break
      for (const child of batch) {
        await readEntryRecursive(child, nextPrefix, out)
      }
    }
  }
}

async function extractDroppedEntries(dt: DataTransfer): Promise<UploadEntry[]> {
  const out: UploadEntry[] = []
  const items = Array.from(dt.items ?? [])
  const webkitEntries: WebkitEntry[] = []
  for (const item of items) {
    const raw = (item as DataTransferItem & { webkitGetAsEntry?: () => unknown }).webkitGetAsEntry?.() as WebkitEntry | null | undefined
    if (raw) webkitEntries.push(raw)
  }
  if (webkitEntries.length > 0) {
    for (const entry of webkitEntries) {
      await readEntryRecursive(entry, '', out)
    }
    return out
  }
  for (const file of Array.from(dt.files ?? [])) {
    const rel = (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name
    out.push({ file, relativePath: rel })
  }
  return out
}

export function Sidebar(props: Props) {
  const caps = window.markgo.capabilities ?? DESKTOP_CAPABILITIES
  const isWeb = caps.runtime === 'web'
  const tab = props.tab
  const belowFiles = props.outlinePosition === 'below-files'
  const [expanded, setExpanded] = useState<Set<string>>(new Set())
  const [menu, setMenu] = useState<Menu | null>(null)
  const [renaming, setRenaming] = useState<string | null>(null)
  const [wsMenu, setWsMenu] = useState<{ x: number; y: number } | null>(null)
  const [uploadMenu, setUploadMenu] = useState<{ x: number; y: number; dir: string } | null>(null)
  const fileInputRef = useRef<HTMLInputElement>(null)
  const folderInputRef = useRef<HTMLInputElement>(null)
  const uploadTargetRef = useRef<string>('')
  // 拖动中的路径与当前的放置目标文件夹
  const dragging = useRef<string | null>(null)
  const [dropDir, setDropDir] = useState<string | null>(null)
  const expandTimer = useRef<number>(undefined)
  const files = useMemo(
    () => flatten(props.tree).sort((a, b) => collator.compare(displayName(a), displayName(b)) || collator.compare(a.path, b.path)),
    [props.tree]
  )

  const triggerUpload = (dir: string, kind: 'files' | 'folder') => {
    uploadTargetRef.current = dir
    if (kind === 'files') fileInputRef.current?.click()
    else folderInputRef.current?.click()
  }

  const handleInputUpload = (list: FileList | null) => {
    const dir = uploadTargetRef.current || props.workspace
    if (!list || !list.length || !dir || !props.onUpload) return
    const entries: UploadEntry[] = Array.from(list).map((file) => ({
      file,
      relativePath: (file as File & { webkitRelativePath?: string }).webkitRelativePath || file.name
    }))
    props.onUpload(dir, entries)
  }

  const activeWebWorkspace = isWeb && props.workspaces ? props.workspaces.find((w) => w.path === props.workspace) : undefined
  const activeCanWrite = !isWeb || !activeWebWorkspace || activeWebWorkspace.canWrite !== false
  const activeCanManage = !isWeb || !activeWebWorkspace || activeWebWorkspace.canManage !== false

  const isExternalFileDrag = (e: DragEvent) =>
    !dragging.current && activeCanWrite && !!props.onUpload && Array.from(e.dataTransfer.types ?? []).includes('Files')

  const canDropFrom = (src: string, dir: string) => dir !== dirname(src) && dir !== src && !isInside(dir, src)
  const canDrop = (dir: string) => !!dragging.current && canDropFrom(dragging.current, dir)
  // 拖到文件夹上为移入该文件夹，拖到文件上为移入文件所在的文件夹，拖到空白处为移到笔记库根目录
  const dragOver = (e: DragEvent, dir: string, expandPath?: string) => {
    if (isExternalFileDrag(e)) {
      e.preventDefault()
      e.stopPropagation()
      e.dataTransfer.dropEffect = 'copy'
      if (dropDir !== dir) {
        setDropDir(dir)
        window.clearTimeout(expandTimer.current)
        if (expandPath && !expanded.has(expandPath)) expandTimer.current = window.setTimeout(() => toggle(expandPath), 700)
      }
      return
    }
    if (!dragging.current) return
    e.stopPropagation()
    if (!canDrop(dir)) {
      e.dataTransfer.dropEffect = 'none'
      if (dropDir !== null) setDropDir(null)
      return
    }
    e.preventDefault()
    e.dataTransfer.dropEffect = 'move'
    if (dropDir !== dir) {
      setDropDir(dir)
      // 在折叠的文件夹上停留片刻后展开
      window.clearTimeout(expandTimer.current)
      if (expandPath && !expanded.has(expandPath)) expandTimer.current = window.setTimeout(() => toggle(expandPath), 700)
    }
  }
  const drop = (e: DragEvent, dir: string) => {
    if (isExternalFileDrag(e)) {
      e.preventDefault()
      e.stopPropagation()
      endDrag()
      const dt = e.dataTransfer
      void extractDroppedEntries(dt).then((entries) => {
        if (entries.length > 0 && dir) props.onUpload?.(dir, entries)
      })
      return
    }
    e.preventDefault()
    e.stopPropagation()
    const src = dragging.current
    endDrag()
    if (src && dir && canDropFrom(src, dir)) props.onMove(src, dir)
  }
  const endDrag = () => {
    dragging.current = null
    window.clearTimeout(expandTimer.current)
    setDropDir(null)
  }

  useEffect(() => {
    if (!menu && !wsMenu && !uploadMenu) return
    const close = () => {
      setMenu(null)
      setWsMenu(null)
      setUploadMenu(null)
    }
    window.addEventListener('click', close)
    window.addEventListener('blur', close)
    return () => {
      window.removeEventListener('click', close)
      window.removeEventListener('blur', close)
    }
  }, [menu, wsMenu, uploadMenu])

  // 打开文件时自动展开其所在目录
  useEffect(() => {
    if (!props.activePath || !props.workspace) return
    setExpanded((prev) => {
      const next = new Set(prev)
      let dir = props.activePath!
      while (dir.length > props.workspace!.length) {
        dir = dir.slice(0, Math.max(dir.lastIndexOf('/'), dir.lastIndexOf('\\')))
        next.add(dir)
      }
      return next
    })
  }, [props.activePath, props.workspace])

  const toggle = (p: string) =>
    setExpanded((prev) => {
      const next = new Set(prev)
      if (next.has(p)) next.delete(p)
      else next.add(p)
      return next
    })

  const renameInput = (node: FileNode) => (
    <input
      className="tree-rename"
      autoFocus
      defaultValue={node.type === 'file' ? node.name.replace(/\.(md|markdown|txt)$/i, '') : node.name}
      onClick={(e) => e.stopPropagation()}
      onFocus={(e) => e.target.select()}
      onBlur={(e) => {
        setRenaming(null)
        if (e.target.value.trim() && e.target.value !== node.name) props.onRename(node.path, e.target.value)
      }}
      onKeyDown={(e) => {
        if (e.key === 'Enter') (e.target as HTMLInputElement).blur()
        if (e.key === 'Escape') setRenaming(null)
      }}
    />
  )

  const renderNodes = (nodes: FileNode[], depth: number) =>
    nodes.map((node) => {
      const isOpen = expanded.has(node.path)
      const isActive = node.path === props.activePath
      return (
        <div key={node.path}>
          <div
            className={`tree-row${isActive ? ' active' : ''}${node.type === 'dir' && dropDir === node.path ? ' drop-target' : ''}`}
            style={{ paddingLeft: 10 + depth * 14 }}
            draggable={renaming !== node.path}
            onDragStart={(e) => {
              dragging.current = node.path
              e.dataTransfer.effectAllowed = 'move'
              e.dataTransfer.setData(DRAG_TYPE, node.path)
            }}
            onDragEnd={endDrag}
            onDragOver={(e) => (node.type === 'dir' ? dragOver(e, node.path, node.path) : dragOver(e, dirname(node.path)))}
            onDrop={(e) => drop(e, node.type === 'dir' ? node.path : dirname(node.path))}
            onClick={() => (node.type === 'dir' ? toggle(node.path) : props.onOpenFile(node.path))}
            onContextMenu={(e) => {
              e.preventDefault()
              e.stopPropagation()
              setMenu({ x: e.clientX, y: e.clientY, node })
            }}
            title={node.path}
          >
            {node.type === 'dir' ? (
              <>
                <ChevronRight size={13} className={`tree-chevron${isOpen ? ' open' : ''}`} />
                {isOpen ? <FolderOpen size={15} /> : <Folder size={15} />}
              </>
            ) : (
              <>
                <span className="tree-chevron-space" />
                <FileText size={15} />
              </>
            )}
            {renaming === node.path ? (
              renameInput(node)
            ) : (
              <span className="tree-name">{displayName(node)}</span>
            )}
          </div>
          {node.type === 'dir' && isOpen && node.children && renderNodes(node.children, depth + 1)}
        </div>
      )
    })

  // 平铺列表：文件名与所在的文件夹（相对笔记库）
  const renderList = () =>
    files.map((node) => {
      const rel = props.workspace ? dirname(node.path).slice(props.workspace.length).replace(/^[\\/]+/, '') : ''
      return (
        <div
          key={node.path}
          className={`tree-row list-row${node.path === props.activePath ? ' active' : ''}`}
          onClick={() => props.onOpenFile(node.path)}
          onContextMenu={(e) => {
            e.preventDefault()
            e.stopPropagation()
            setMenu({ x: e.clientX, y: e.clientY, node })
          }}
          title={node.path}
        >
          <FileText size={15} />
          {renaming === node.path ? (
            renameInput(node)
          ) : (
            <span className="tree-name">
              {displayName(node)}
              {rel && <small className="list-dir">{rel}</small>}
            </span>
          )}
        </div>
      )
    })

  const otherRecent = props.recentWorkspaces.filter((d) => d !== props.workspace)
  // 从桌面 / 访达等外部打开、不在当前笔记库里的文件
  const outside = !props.isScratch && props.activePath && (!props.workspace || !isInside(props.activePath, props.workspace)) ? props.activePath : null
  const outsideCard = outside && (
    <div className="outside-file">
      <div className="outside-file-name" title={outside}>
        <FileText size={14} />
        <span>{basename(outside)}</span>
      </div>
      <p>
        {props.workspace ? '这个文件不在当前笔记库中' : '单独打开的文件'}，修改会自动保存到原位置：
        <span className="outside-file-path" title={dirname(outside)}>
          {dirname(outside)}
        </span>
      </p>
      <div className="row">
        <button className="btn sm" onClick={() => props.onOpenWorkspace(dirname(outside))}>
          <FolderOpen size={13} /> 打开所在文件夹
        </button>
        <button className="btn sm ghost" onClick={() => props.onReveal(outside)}>
          在文件管理器中显示
        </button>
      </div>
    </div>
  )
  const recentList = (dirs: string[], onPick: (dir: string) => void) =>
    dirs.map((dir) => (
      <button key={dir} className="recent-item" title={dir} onClick={() => onPick(dir)}>
        <Folder size={14} />
        <span className="recent-name">{basename(dir)}</span>
        <span className="recent-path">{dirname(dir)}</span>
      </button>
    ))

  return (
    <aside className="sidebar">
      <div className="sidebar-tabs">
        {belowFiles ? <span className="sidebar-section-label">文件</span> : (
          [
            ['files', '文件'],
            ['outline', '大纲']
          ] as const
        ).map(([key, label]) => (
            <button key={key} className={tab === key ? 'active' : ''} onClick={() => props.onTab(key)}>
              {label}
            </button>
          ))}
        {props.onToggleSidebar && (
          <button
            className="icon-btn"
            style={{ marginLeft: 'auto' }}
            title="收起侧边栏 ⌘\"
            onClick={props.onToggleSidebar}
          >
            <PanelLeft size={16} />
          </button>
        )}
      </div>

      {(belowFiles || tab === 'files') && <div className="sidebar-files">
        {(
        props.workspace ? (
          <>
            <div className="sidebar-head">
              <button
                className="workspace-name"
                title={isWeb ? `${activeWebWorkspace?.name || basename(props.workspace)}\n点击切换或管理知识库` : `${props.workspace}\n点击切换文件夹`}
                onClick={(e) => {
                  e.stopPropagation()
                  const r = e.currentTarget.getBoundingClientRect()
                  setMenu(null)
                  setWsMenu(wsMenu ? null : { x: r.left, y: r.bottom + 4 })
                }}
              >
                <span>{isWeb ? activeWebWorkspace?.name || basename(props.workspace) : basename(props.workspace)}</span>
                <ChevronDown size={12} />
              </button>
              {props.onQuickSearch && (
                <button className="icon-btn sm" title="快速搜索笔记（Ctrl/⌘+K）" onClick={props.onQuickSearch}>
                  <Search size={14} />
                </button>
              )}
              {activeCanWrite && (
                <>
                  <button className="icon-btn sm" title="新建笔记" onClick={() => props.onCreate(props.workspace!, 'file')}>
                    <FilePlus2 size={15} />
                  </button>
                  <button className="icon-btn sm" title="新建文件夹" onClick={() => props.onCreate(props.workspace!, 'dir')}>
                    <FolderPlus size={15} />
                  </button>
                  {props.onUpload && (
                    <button
                      className="icon-btn sm"
                      title="上传文档或文件夹（也可直接拖入侧边栏）"
                      onClick={(e) => {
                        e.stopPropagation()
                        const r = e.currentTarget.getBoundingClientRect()
                        setMenu(null)
                        setWsMenu(null)
                        setUploadMenu(uploadMenu ? null : { x: r.left, y: r.bottom + 4, dir: props.workspace! })
                      }}
                    >
                      <Upload size={14} />
                    </button>
                  )}
                </>
              )}
              <button
                className="icon-btn sm"
                title={props.view === 'tree' ? '切换为平铺列表' : '切换为文件树'}
                onClick={() => props.onView(props.view === 'tree' ? 'list' : 'tree')}
              >
                {props.view === 'tree' ? <List size={15} /> : <ListTree size={15} />}
              </button>
              <button className="icon-btn sm" title="刷新" onClick={props.onRefresh}>
                <RefreshCw size={14} />
              </button>
            </div>
            {outsideCard}
            <div
              className={`tree${dropDir === props.workspace ? ' drop-target' : ''}`}
              onContextMenu={(e) => {
                e.preventDefault()
                setMenu({ x: e.clientX, y: e.clientY, node: null })
              }}
              onDragOver={(e) => (props.view === 'tree' || isExternalFileDrag(e)) && dragOver(e, props.workspace!)}
              onDragLeave={(e) => {
                if (!e.currentTarget.contains(e.relatedTarget as Node | null)) setDropDir(null)
              }}
              onDrop={(e) => (props.view === 'tree' || isExternalFileDrag(e)) && drop(e, props.workspace!)}
            >
              {!props.tree.length ? (
                <div className="sidebar-empty">
                  {props.onUpload ? '暂无笔记，可新建或直接拖入文档 / 文件夹' : '文件夹中还没有 Markdown 笔记'}
                </div>
              ) : props.view === 'tree' ? (
                renderNodes(props.tree, 0)
              ) : (
                renderList()
              )}
            </div>
          </>
        ) : (
          <div className="sidebar-welcome">
            {outsideCard}
            <p>打开一个文件夹作为笔记库，所有笔记都以 .md 文件保存在本地。</p>
            <button className="btn primary" onClick={props.onOpenFolder}>
              <FolderOpen size={15} /> 打开文件夹
            </button>
            {props.recentWorkspaces.length > 0 && (
              <>
                <h5 className="recent-title">最近的文件夹</h5>
                <div className="recent-list">{recentList(props.recentWorkspaces, props.onOpenWorkspace)}</div>
              </>
            )}
          </div>
        )
        )}
      </div>}
      {(belowFiles || tab === 'outline') && (
        <OutlinePanel
          headings={props.headings}
          activeHeadingIndex={props.activeHeadingIndex}
          belowFiles={belowFiles}
          activePath={props.activePath}
          levelRange={props.outlineLevelRange}
          onLevelRangeChange={props.onOutlineLevelRangeChange}
          collapsedKeys={props.collapsedOutlineKeys}
          onCollapsedKeysChange={props.onCollapsedOutlineKeysChange}
          onHeadingClick={props.onHeadingClick}
        />
      )}

      <div className="sidebar-foot">
        <button className="icon-btn sm" title="设置" onClick={props.onSettings}>
          <Settings size={15} />
        </button>
        <button className="icon-btn sm" title="键盘快捷键" onClick={props.onShortcuts}>
          <Keyboard size={15} />
        </button>
        <button className="icon-btn sm" title="关于 MarkGo" onClick={props.onAbout}>
          <Info size={15} />
        </button>
        {props.onOpenTrash && (
          <button className="icon-btn sm" title="回收站" onClick={props.onOpenTrash}>
            <Trash2 size={15} />
          </button>
        )}
        <span className="grow" />
        {props.backupEnabled && props.onBackup && (
          <button
            className={`icon-btn sm has-dot${props.backupStatus?.state === 'running' ? ' on' : ''}`}
            title={
              props.backupStatus?.state === 'running'
                ? '正在自动备份…'
                : props.backupStatus?.state === 'error'
                  ? `备份失败：${props.backupStatus.lastError || '未知错误'}（点击查看设置）`
                  : props.backupStatus?.lastBackupAt
                    ? `上次备份：${new Date(props.backupStatus.lastBackupAt).toLocaleString('zh-CN', { hour12: false })}（点击查看设置）`
                    : '自动备份已启用（点击查看设置）'
            }
            onClick={props.onBackup}
          >
            {props.backupStatus?.state === 'running' ? (
              <CloudUpload size={15} />
            ) : props.backupStatus?.state === 'error' ? (
              <CloudOff size={15} />
            ) : (
              <Cloud size={15} />
            )}
            {props.backupStatus?.state === 'error' && <span className="tab-dot" />}
          </button>
        )}
        {caps.autoUpdate && (
          <button
            className={`icon-btn sm has-dot${props.hasUpdate ? ' on' : ''}`}
            title={props.hasUpdate ? '发现新版本' : '检查更新'}
            onClick={props.onUpdate}
          >
            <CircleArrowUp size={15} />
            {props.hasUpdate && <span className="tab-dot" />}
          </button>
        )}
        {window.markgo.auth?.authEnabled && (
          <button
            className="icon-btn sm"
            title={`当前用户：${window.markgo.auth.displayName || window.markgo.auth.user}（点击退出登录）`}
            onClick={() => void window.markgo.auth?.logout()}
          >
            <LogOut size={15} />
          </button>
        )}
      </div>

      {wsMenu && (
        <div className="context-menu workspace-menu" style={{ top: wsMenu.y, left: wsMenu.x }} onClick={(e) => e.stopPropagation()}>
          {isWeb && props.workspaces ? (
            <>
              <div className="menu-title">知识库</div>
              {props.workspaces.map((w) => {
                const active = w.path === props.workspace
                return (
                  <button
                    key={w.id}
                    className={active ? 'active' : undefined}
                    style={{ display: 'flex', alignItems: 'center', gap: 8 }}
                    onClick={() => {
                      setWsMenu(null)
                      if (!active) props.onOpenWorkspace(w.path)
                    }}
                  >
                    <Folder size={14} style={{ flexShrink: 0 }} />
                    <span style={{ flex: 1, textAlign: 'left', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>{w.name}</span>
                    {w.canWrite === false && (
                      <span style={{ fontSize: 10, padding: '1px 5px', borderRadius: 4, background: 'var(--bg-hover)', color: 'var(--text-muted)', flexShrink: 0 }}>
                        只读
                      </span>
                    )}
                    {active && <Check size={13} style={{ flexShrink: 0 }} />}
                  </button>
                )
              })}
              <div className="menu-sep" />
              {props.onCreateWorkspace && (
                <button
                  onClick={() => {
                    setWsMenu(null)
                    props.onCreateWorkspace?.()
                  }}
                >
                  新建知识库…
                </button>
              )}
              {activeWebWorkspace && activeCanManage && props.onManageWorkspacePermissions && (
                <button
                  onClick={() => {
                    setWsMenu(null)
                    props.onManageWorkspacePermissions?.(activeWebWorkspace)
                  }}
                >
                  权限设置…
                </button>
              )}
              {activeWebWorkspace && activeCanManage && props.onRenameWorkspace && (
                <button
                  onClick={() => {
                    setWsMenu(null)
                    props.onRenameWorkspace?.(activeWebWorkspace)
                  }}
                >
                  重命名当前知识库…
                </button>
              )}
              {activeWebWorkspace && activeCanManage && !activeWebWorkspace.isDefault && props.onDeleteWorkspace && (
                <>
                  <div className="menu-sep" />
                  <button
                    className="danger"
                    onClick={() => {
                      setWsMenu(null)
                      props.onDeleteWorkspace?.(activeWebWorkspace)
                    }}
                  >
                    删除当前知识库
                  </button>
                </>
              )}
            </>
          ) : (
            <>
              {otherRecent.length > 0 && (
                <>
                  <div className="menu-title">最近的文件夹</div>
                  {recentList(otherRecent, (dir) => {
                    setWsMenu(null)
                    props.onOpenWorkspace(dir)
                  })}
                  <div className="menu-sep" />
                </>
              )}
              <button
                onClick={() => {
                  setWsMenu(null)
                  props.onOpenFolder()
                }}
              >
                打开其他文件夹…
              </button>
              <button
                onClick={() => {
                  setWsMenu(null)
                  props.onReveal(props.workspace!)
                }}
              >
                在文件管理器中显示
              </button>
              <div className="menu-sep" />
              <button
                onClick={() => {
                  setWsMenu(null)
                  props.onCloseWorkspace()
                }}
              >
                关闭文件夹
              </button>
            </>
          )}
        </div>
      )}

      {uploadMenu && (
        <div className="context-menu" style={{ top: uploadMenu.y, left: uploadMenu.x }} onClick={(e) => e.stopPropagation()}>
          <button
            onClick={() => {
              const dir = uploadMenu.dir
              setUploadMenu(null)
              triggerUpload(dir, 'files')
            }}
          >
            上传文件…
          </button>
          <button
            onClick={() => {
              const dir = uploadMenu.dir
              setUploadMenu(null)
              triggerUpload(dir, 'folder')
            }}
          >
            上传文件夹…
          </button>
        </div>
      )}

      {menu && (
        <div className="context-menu" style={{ top: menu.y, left: menu.x }}>
          {activeCanWrite && (!menu.node || menu.node.type === 'dir') && (
            <>
              <button onClick={() => props.onCreate(menu.node?.path || props.workspace!, 'file')}>新建笔记</button>
              <button onClick={() => props.onCreate(menu.node?.path || props.workspace!, 'dir')}>新建文件夹</button>
              {props.onUpload && (
                <>
                  <div className="menu-sep" />
                  <button onClick={() => triggerUpload(menu.node?.path || props.workspace!, 'files')}>上传文件…</button>
                  <button onClick={() => triggerUpload(menu.node?.path || props.workspace!, 'folder')}>上传文件夹…</button>
                </>
              )}
            </>
          )}
          {menu.node?.type === 'file' && (
            <>
              {caps.multiWindow && <button onClick={() => props.onOpenInNewWindow(menu.node!.path)}>在新窗口打开</button>}
              <button onClick={() => props.onExport(menu.node!.path)}>导出…</button>
              {activeCanWrite && <div className="menu-sep" />}
            </>
          )}
          {menu.node && activeCanWrite && (
            <>
              <button onClick={() => setRenaming(menu.node!.path)}>重命名</button>
              {isWeb && props.workspaces && props.workspaces.filter((w) => w.canWrite !== false).length > 1 && props.onMoveToWorkspace && (
                <button onClick={() => props.onMoveToWorkspace?.(menu.node!)}>移动到其他知识库…</button>
              )}
              {caps.revealInFileManager && <button onClick={() => props.onReveal(menu.node!.path)}>在文件管理器中显示</button>}
              <div className="menu-sep" />
              <button className="danger" onClick={() => props.onDelete(menu.node!.path)}>
                移到废纸篓
              </button>
            </>
          )}
        </div>
      )}
      {props.onUpload && (
        <>
          <input
            ref={fileInputRef}
            type="file"
            multiple
            style={{ display: 'none' }}
            onChange={(e) => {
              handleInputUpload(e.target.files)
              e.target.value = ''
            }}
          />
          <input
            ref={(el) => {
              folderInputRef.current = el
              if (el) {
                el.setAttribute('webkitdirectory', '')
                el.setAttribute('directory', '')
              }
            }}
            type="file"
            multiple
            style={{ display: 'none' }}
            onChange={(e) => {
              handleInputUpload(e.target.files)
              e.target.value = ''
            }}
          />
        </>
      )}
    </aside>
  )
}
