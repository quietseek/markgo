export type ImageUploadMode = 'picgo' | 'local'

export interface SystemFont {
  family: string
  displayName?: string
  aliases?: string[]
  monospace: boolean
}

export interface TyporaThemeImport {
  themes: TyporaThemeInfo[]
  errors: string[]
}

export interface TyporaThemeInfo {
  id: string
  name: string
}

export interface AppSettings {
  /** 图片插入方式：PicGo 图床上传，或复制到文档同级 assets 目录 */
  imageUploadMode: ImageUploadMode
  /** PicGo / PicList 内置 HTTP Server 地址 */
  picgoServer: string
  /** 本地模式下图片存放目录（相对当前文档或绝对路径，支持 ${filename} 表示文档名） */
  localAssetsDir: string
  /** 排版主题 key（marknice 主题） */
  themeKey: string
  fontSizeOffset: number
  paraSpacingOffset: number
  /** 外链转为文末脚注 */
  linkToFootnote: boolean
  /** 右侧 AI 助手面板 */
  showAgent: boolean
  showSidebar: boolean
  /** 编辑器主题：'default' 原生样式，'sync' 跟随排版主题，或指定排版主题 key */
  editorTheme: string
  /** 应用界面外观 */
  appearance: 'system' | 'light' | 'dark'
  /** 浅色外观使用的 Typora 主题 id；空为内置浅色 */
  lightTheme: string
  /** 深色外观使用的 Typora 主题 id；空为内置深色 */
  darkTheme: string
  /** 编辑区顶部显示快捷操作栏 */
  showToolbar: boolean
  /** 在当前窗口显示多个文档标签，默认关闭 */
  showDocumentTabs: boolean
  /** 打字机模式：光标所在行保持在视口中部 */
  typewriter: boolean
  /** 编辑区宽度预设：默认 / 宽屏 / 铺满 */
  editorWidth: EditorWidth
  /** 侧栏文件的显示方式：文件树或平铺列表 */
  sidebarView: 'tree' | 'list'
  /** 大纲在独立标签中，或显示在文件列表下方 */
  outlinePosition: 'tab' | 'below-files'
  /** 原生样式的正文字体：sans 黑体；serif 宋体 */
  editorFont: 'sans' | 'serif'
  /** 编辑区字体覆盖：空为跟随主题，sans / serif 为预设，其余为本机字体名 */
  editorFontFamily: string
  /** 正文字重：0 跟随主题，300–700 */
  editorFontWeight: number
  /** 代码及源码字体：空为跟随主题 */
  editorCodeFont: string
  /** 原生样式的正文字号（px） */
  editorFontSize: number
  /** 原生样式的行距（倍数） */
  editorLineHeight: number
  /** 原生样式的段落间距（em） */
  editorParaSpacing: number
  /** 关闭窗口时：quit 退出应用；background 保留在后台（macOS 程序坞 / Windows、Linux 系统托盘） */
  closeAction: CloseAction
  /** 窗口控制按钮样式：classic 最小化 / 最大化 / 关闭；traffic 红绿灯 */
  windowControls: WindowControls
  /** 红绿灯位置 */
  trafficPosition: 'left' | 'right'
  /** 启动时打开：last 上次的文件；scratch 草稿 */
  startupOpen: 'last' | 'scratch'
  openFileMode: 'current' | 'new'
  openWorkspaceMode: 'current' | 'new'
  /** 文件树显示以 . 开头的文件与文件夹 */
  showHiddenFiles: boolean
  /** 启动后自动检查更新 */
  autoCheckUpdate: boolean
  /** 托盘菜单（macOS 为程序坞菜单）中显示的项目 */
  trayMenu: TrayMenuItem[]
  /** 最近打开的文件夹，最新的在前 */
  recentWorkspaces: string[]
  wechat: WechatConfig
  ai: AiConfig
  writing: WritingConfig
  imageGen: ImageGenConfig
  export: ExportConfig
  backup: BackupConfig
  lastWorkspace?: string
  lastFile?: string
}

export type TrayMenuItem = 'show' | 'new-file' | 'open-file' | 'open-folder' | 'recent' | 'ai' | 'settings' | 'quit'

/** 托盘菜单项目（按菜单中的顺序）；mac 表示是否用于 macOS 程序坞菜单（程序坞自带显示与退出）；「退出」始终显示 */
export const TRAY_MENU_ITEMS: { key: TrayMenuItem; label: string; mac: boolean }[] = [
  { key: 'show', label: '显示 MarkGo', mac: false },
  { key: 'new-file', label: '新建笔记', mac: true },
  { key: 'open-file', label: '打开文件…', mac: true },
  { key: 'open-folder', label: '打开文件夹…', mac: true },
  { key: 'recent', label: '最近的文件夹', mac: true },
  { key: 'ai', label: 'AI 助手', mac: true },
  { key: 'settings', label: '设置…', mac: true },
  { key: 'quit', label: '退出', mac: false }
]

export const MAX_RECENT_WORKSPACES = 8

export type EditorWidth = 'default' | 'wide' | 'full'
export type CloseAction = 'quit' | 'background'
export type WindowControls = 'classic' | 'traffic'

export type AgentKind = 'acp' | 'openai'

export interface AgentProfile {
  id: string
  name: string
  /** Provider 类型：默认 'acp'（本地 CLI）；'openai'（OpenAI 兼容 HTTP API） */
  kind?: AgentKind
  /** 通过登录 shell 执行的启动命令，需启动一个 ACP（Agent Client Protocol）Agent */
  command: string
  /** OpenAI 兼容接口地址（kind === 'openai'） */
  baseUrl?: string
  /** OpenAI 兼容接口 API Key（加密存储） */
  apiKey?: string
  /** 模型名称（如 gpt-4o-mini、deepseek-chat） */
  model?: string
  /** 是否启用文档编辑工具（默认开启，修改仍需用户差异审阅） */
  enableTools?: boolean
  /** 已在「设置 → ACP 集成」中安装（成功连接过一次） */
  installed?: boolean
}

export interface OpenAIPreset {
  id: string
  name: string
  baseUrl: string
  model: string
}

export const OPENAI_PRESETS: OpenAIPreset[] = [
  { id: 'openai', name: 'OpenAI', baseUrl: 'https://api.openai.com/v1', model: 'gpt-4o-mini' },
  { id: 'deepseek', name: 'DeepSeek', baseUrl: 'https://api.deepseek.com/v1', model: 'deepseek-chat' },
  { id: 'openrouter', name: 'OpenRouter', baseUrl: 'https://openrouter.ai/api/v1', model: 'anthropic/claude-sonnet-4' },
  { id: 'siliconflow', name: '硅基流动', baseUrl: 'https://api.siliconflow.cn/v1', model: 'Qwen/Qwen2.5-72B-Instruct' },
  { id: 'qwen-api', name: '通义千问（百炼）', baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1', model: 'qwen-plus' },
  { id: 'ollama', name: 'Ollama（本地）', baseUrl: 'http://localhost:11434/v1', model: 'qwen2.5:14b' },
  { id: 'custom', name: '自定义 OpenAI 兼容', baseUrl: '', model: '' }
]

export interface TeamUser {
  email: string
  displayName?: string
  role: 'admin' | 'member'
  disabled: boolean
  createdAt: string
  updatedAt: string
}

export interface TeamUserCreate {
  email: string
  displayName?: string
  password: string
  role?: 'admin' | 'member'
}

export interface TeamUserPatch {
  displayName?: string
  role?: 'admin' | 'member'
  disabled?: boolean
  password?: string
}

export type WorkspaceVisibility = 'shared' | 'private'
export type WorkspacePermission = 'read' | 'write'
export type WorkspaceAccess = 'admin' | 'owner' | 'write' | 'read'

export interface Workspace {
  id: string
  name: string
  path: string
  isDefault: boolean
  ownerEmail?: string
  visibility?: WorkspaceVisibility
  access?: WorkspaceAccess
  canWrite?: boolean
  canManage?: boolean
  createdAt: string
  updatedAt: string
}

export interface WorkspaceMember {
  email: string
  displayName?: string
  role?: string
  permission: WorkspacePermission
}

export interface WorkspacePermissionsData {
  workspace: Workspace
  members: WorkspaceMember[]
  users: TeamUser[]
}

export interface SearchHit {
  path: string
  name: string
  workspaceId: string
  workspaceName: string
  workspacePath: string
  relPath: string
  snippet?: string
  line?: number
  matchType: 'recent' | 'title' | 'content'
  updatedAt: string
}

export interface UploadEntry {
  file: File
  relativePath: string
}

export interface FileUploadResult {
  uploaded: number
  skipped: number
  firstDocPath?: string
  files: string[]
}

export interface TrashItem {
  name: string
  displayName: string
  isDir: boolean
  size: number
  deletedAt: string
}

export interface RuntimeCapabilities {
  runtime: 'desktop' | 'web'
  /** 是否支持本地 ACP CLI Agent */
  acp: boolean
  /** 是否支持桌面窗口控制（最小化/最大化/红绿灯） */
  windowControls: boolean
  /** 是否支持多窗口 */
  multiWindow: boolean
  /** 是否支持应用内自动更新 */
  autoUpdate: boolean
  /** 是否支持系统托盘 / 程序坞关闭行为设置 */
  tray: boolean
  /** 是否支持在系统文件管理器中显示 */
  revealInFileManager: boolean
  /** 是否支持本地字体枚举 */
  systemFonts: boolean
}

export const DESKTOP_CAPABILITIES: RuntimeCapabilities = {
  runtime: 'desktop',
  acp: true,
  windowControls: true,
  multiWindow: true,
  autoUpdate: true,
  tray: true,
  revealInFileManager: true,
  systemFonts: true
}

export const WEB_CAPABILITIES: RuntimeCapabilities = {
  runtime: 'web',
  acp: false,
  windowControls: false,
  multiWindow: false,
  autoUpdate: false,
  tray: false,
  revealInFileManager: false,
  systemFonts: false
}

export interface AiConfig {
  agents: AgentProfile[]
  activeAgentId: string
}

export const AGENT_PRESETS: AgentProfile[] = [
  { id: 'claude', name: 'Claude Code', command: 'npx -y @agentclientprotocol/claude-agent-acp' },
  { id: 'codex', name: 'Codex', command: 'npx -y @agentclientprotocol/codex-acp' },
  { id: 'gemini', name: 'Gemini CLI', command: 'npx -y @google/gemini-cli --acp' },
  { id: 'opencode', name: 'OpenCode', command: 'npx -y opencode-ai acp' },
  { id: 'qwen', name: 'Qwen Code', command: 'npx -y @qwen-code/qwen-code --acp' },
  { id: 'copilot', name: 'GitHub Copilot', command: 'npx -y @github/copilot --acp' },
  { id: 'goose', name: 'Goose', command: 'goose acp' }
]

export interface WritingStyle {
  id: string
  name: string
  /** 给 AI 的风格描述 */
  description: string
}

export type WritingLength = 'short' | 'medium' | 'long'

/** words 只作为给 Agent 的篇幅参考，界面上不突出字数 */
export const WRITING_LENGTHS: { key: WritingLength; label: string; words: number }[] = [
  { key: 'short', label: '短文', words: 1000 },
  { key: 'medium', label: '中篇', words: 3000 },
  { key: 'long', label: '长文', words: 10000 }
]

export interface WritingConfig {
  styles: WritingStyle[]
  defaultStyleId: string
  /** 目标读者 */
  audience: string
  length: WritingLength
  /** 补充要求：人称、禁用词、固定结尾等 */
  extra: string
}

export const WRITING_STYLE_PRESETS: WritingStyle[] = [
  { id: 'pro', name: '专业严谨', description: '逻辑清晰、论据充分，用词准确克制，少用口语和感叹' },
  { id: 'casual', name: '轻松口语', description: '像和朋友聊天，句子短，多用「你」，适度幽默' },
  { id: 'story', name: '故事叙述', description: '从具体的人物和场景切入，用情节带出观点，注重细节与画面感' },
  { id: 'guide', name: '干货清单', description: '小标题清晰，多用要点和步骤，读完就能上手' },
  { id: 'opinion', name: '观点评论', description: '开门见山亮明观点，有论据有反驳，结尾给出态度' }
]

export interface ImageGenProvider {
  id: string
  name: string
  /** 默认接口地址 */
  baseUrl: string
  /** 接口协议：OpenAI 兼容的 /images/generations，或阿里云百炼的异步任务接口 */
  protocol: 'openai' | 'dashscope'
  /** 常用模型，可在设置中自行填写其他模型 */
  models: string[]
}

export const IMAGE_GEN_PROVIDERS: ImageGenProvider[] = [
  { id: 'openai', name: 'OpenAI', baseUrl: 'https://api.openai.com/v1', protocol: 'openai', models: ['gpt-image-2.5-flare', 'gpt-image-2.5-sunburst', 'gpt-image-2', 'gpt-image-1.5', 'gpt-image-1', 'dall-e-3'] },
  {
    id: 'doubao',
    name: '豆包（火山方舟）',
    baseUrl: 'https://ark.cn-beijing.volces.com/api/v3',
    protocol: 'openai',
    models: ['doubao-seedream-4-0-250828', 'doubao-seedream-3-0-t2i-250415']
  },
  {
    id: 'dashscope',
    name: '通义万相（阿里云百炼）',
    baseUrl: 'https://dashscope.aliyuncs.com/api/v1',
    protocol: 'dashscope',
    models: ['wanx2.1-t2i-turbo', 'wanx2.1-t2i-plus']
  },
  { id: 'zhipu', name: '智谱 AI', baseUrl: 'https://open.bigmodel.cn/api/paas/v4', protocol: 'openai', models: ['cogview-4', 'cogview-3-flash'] },
  {
    id: 'siliconflow',
    name: '硅基流动',
    baseUrl: 'https://api.siliconflow.cn/v1',
    protocol: 'openai',
    models: ['Kwai-Kolors/Kolors', 'black-forest-labs/FLUX.1-schnell']
  },
  { id: 'custom', name: '自定义（OpenAI 兼容）', baseUrl: '', protocol: 'openai', models: [] }
]

export interface ImageGenConfig {
  /** IMAGE_GEN_PROVIDERS 中的 id */
  provider: string
  /** 为空则使用供应商默认地址 */
  baseUrl: string
  apiKey: string
  model: string
  /** 单次生成的超时时间（秒） */
  timeout: number
}

export interface ImageGenResult {
  ok: boolean
  /** 生成的图片（data URL），插入时再按图床设置保存 */
  dataUrl?: string
  error?: string
}

export interface ImageGenRequest {
  prompt: string
  mode: 'generate' | 'edit'
  ratio: string
  quality?: string
  images: string[]
}

export interface ImageGenCapabilities {
  maxImages: number
  ratios: { value: string; size: string }[]
  qualities: string[]
}

export interface WechatConfig {
  appId: string
  appSecret: string
  author: string
  /** 是否打开评论 */
  openComment: boolean
  /** 仅粉丝可评论 */
  onlyFansCanComment: boolean
}

export type BackupProvider = 's3' | 'webdav' | 'github'

export interface S3BackupConfig {
  endpoint: string
  region: string
  bucket: string
  accessKeyId: string
  secretAccessKey: string
  prefix: string
  forcePathStyle: boolean
}

export interface WebDAVBackupConfig {
  url: string
  username: string
  password: string
  remotePath: string
}

export interface GitHubBackupConfig {
  repo: string
  branch: string
  token: string
  remotePath: string
  apiBaseUrl: string
}

export interface BackupConfig {
  enabled: boolean
  provider: BackupProvider
  autoOnSave: boolean
  intervalMinutes: number
  syncDelete: boolean
  s3: S3BackupConfig
  webdav: WebDAVBackupConfig
  github: GitHubBackupConfig
}

export interface BackupStatus {
  state: 'idle' | 'running' | 'success' | 'error'
  provider?: string
  workspace?: string
  lastBackupAt?: string
  lastError?: string
  uploaded: number
  deleted: number
  skipped: number
}

export interface BackupRunResult {
  ok: boolean
  uploaded: number
  deleted: number
  skipped: number
  error?: string
}

export interface BackupTestResult {
  ok: boolean
  error?: string
}

export const defaultSettings: AppSettings = {
  imageUploadMode: 'picgo',
  typewriter: false,
  showToolbar: true,
  showDocumentTabs: false,
  picgoServer: 'http://127.0.0.1:36677',
  localAssetsDir: 'assets',
  themeKey: 'claude',
  fontSizeOffset: 0,
  paraSpacingOffset: 0,
  linkToFootnote: true,
  showAgent: false,
  showSidebar: true,
  editorTheme: 'default',
  appearance: 'system',
  lightTheme: '',
  darkTheme: '',
  editorWidth: 'full',
  sidebarView: 'tree',
  outlinePosition: 'tab',
  editorFont: 'sans',
  editorFontFamily: '',
  editorFontWeight: 0,
  editorCodeFont: '',
  editorFontSize: 14,
  editorLineHeight: 2,
  editorParaSpacing: 1.3,
  closeAction: 'background',
  windowControls: 'traffic',
  trafficPosition: 'right',
  startupOpen: 'last',
  openFileMode: 'current',
  openWorkspaceMode: 'current',
  showHiddenFiles: false,
  autoCheckUpdate: true,
  trayMenu: ['show', 'new-file', 'recent', 'quit'],
  recentWorkspaces: [],
  wechat: {
    appId: '',
    appSecret: '',
    author: '',
    openComment: false,
    onlyFansCanComment: false
  },
  ai: {
    agents: AGENT_PRESETS,
    activeAgentId: 'claude'
  },
  writing: {
    styles: WRITING_STYLE_PRESETS,
    defaultStyleId: 'casual',
    audience: '',
    length: 'medium',
    extra: ''
  },
  imageGen: {
    provider: 'openai',
    baseUrl: '',
    apiKey: '',
    model: 'gpt-image-1',
    timeout: 180
  },
  export: {
    pandocPath: '',
    lastFormat: 'docx',
    afterExport: 'reveal',
    toc: false,
    numberSections: false,
    extraArgs: '',
    formatArgs: {},
    paperSize: 'a4',
    landscape: false,
    marginPreset: 'normal',
    marginTop: 2.54,
    marginBottom: 2.54,
    marginLeft: 3.18,
    marginRight: 3.18,
    pageBreakH1: false,
    docxReference: '',
    odtReference: '',
    htmlCss: '',
    htmlEmbed: true,
    epubCover: ''
  },
  backup: {
    enabled: false,
    provider: 's3',
    autoOnSave: true,
    intervalMinutes: 30,
    syncDelete: false,
    s3: {
      endpoint: '',
      region: 'us-east-1',
      bucket: '',
      accessKeyId: '',
      secretAccessKey: '',
      prefix: 'markgo-backup',
      forcePathStyle: true
    },
    webdav: {
      url: '',
      username: '',
      password: '',
      remotePath: 'MarkGoBackup'
    },
    github: {
      repo: '',
      branch: 'main',
      token: '',
      remotePath: '',
      apiBaseUrl: ''
    }
  }
}

export type MarginPreset = 'normal' | 'narrow' | 'moderate' | 'wide' | 'custom'

/** 导出配置：PDF 直接打印生成，其他格式通过 Pandoc 导出 */
export interface ExportConfig {
  /** Pandoc 程序路径，留空时自动查找 */
  pandocPath: string
  lastFormat: string
  /** 导出后：none 不处理；open 打开文件；reveal 在文件夹中显示 */
  afterExport: 'none' | 'open' | 'reveal'
  toc: boolean
  numberSections: boolean
  /** 所有格式通用的额外 Pandoc 参数 */
  extraArgs: string
  /** 各格式的额外 Pandoc 参数 */
  formatArgs: Record<string, string>
  /** PDF（按编辑区样式直接打印生成，不经过 Pandoc）：纸张 */
  paperSize: 'a3' | 'a4' | 'a5' | 'b4' | 'b5' | 'letter' | 'legal'
  /** 横向 */
  landscape: boolean
  /** 页边距方案 */
  marginPreset: MarginPreset
  /** 上下左右页边距（厘米） */
  marginTop: number
  marginBottom: number
  marginLeft: number
  marginRight: number
  /** 每个一级标题另起一页（可选，默认关闭） */
  pageBreakH1: boolean
  docxReference: string
  odtReference: string
  htmlCss: string
  /** 把图片等资源嵌入为单个 HTML 文件 */
  htmlEmbed: boolean
  epubCover: string
}

export interface ExportFormat {
  id: string
  label: string
  ext: string
}

export type InstallTool = 'pandoc'

export interface InstallResult {
  /** 已在终端中开始安装（macOS），完成后需重新检测 */
  terminal?: boolean
  error?: string
}

export interface PandocInfo {
  found: boolean
  path: string
  version: string
  error?: string
}

export interface ExportRequest {
  format: string
  markdown: string
  docPath: string
  title: string
  scratch: boolean
}

export interface AppInfo {
  version: string
  wails: string
  go: string
  /** 操作系统/架构，如 darwin/arm64 */
  platform: string
  /** GitHub 仓库地址 */
  homepage: string
}

export type UpdateCheck =
  | {
      ok: true
      current: string
      latest: string
      hasUpdate: boolean
      url: string
      /** 本机的安装方式有对应的安装包，可在应用内自动更新 */
      installable: boolean
    }
  | { ok: false; error: string }

/** 自动更新进度：下载中（字节数，total 未知时为 0）或安装中 */
export interface UpdateProgress {
  phase: 'download' | 'install'
  received: number
  total: number
}

export interface FileNode {
  name: string
  path: string
  type: 'file' | 'dir'
  children?: FileNode[]
}

export interface UploadResult {
  ok: boolean
  urls: string[]
  error?: string
}

export interface WechatDraftInput {
  title: string
  author?: string
  digest?: string
  /** 已套用主题内联样式的 HTML */
  content: string
  /** 封面图：本地路径或 http(s) URL；为空则取正文第一张图 */
  cover?: string
  /** 原文链接 */
  contentSourceUrl?: string
  /** 当前文档路径，用于解析正文中的相对路径图片 */
  docPath?: string
}

export interface WechatDraftResult {
  ok: boolean
  mediaId?: string
  error?: string
}

// ---------- AI / ACP ----------

export type AgentStatus = 'idle' | 'starting' | 'ready' | 'error'

export interface AgentInfo {
	loadSession?: boolean
  name: string
  version?: string
  /** Agent 声明的认证方式（未登录时用于提示） */
  authMethods: { id: string; name: string; description?: string | null }[]
}

export interface ToolCallView {
  id: string
  title: string
  kind?: string
  status?: 'pending' | 'in_progress' | 'completed' | 'failed'
  /** 涉及的文件 */
  paths: string[]
}

export interface PermissionView {
  requestId: string
  title: string
  kind?: string
  options: { optionId: string; name: string; kind: string }[]
}

/** Agent 想写入某个文件：当前文档在编辑器内审阅，其他文件在对话中审阅 */
export interface WriteProposal {
  requestId: string
  path: string
  /** 写入前的内容（当前文档取编辑器实时内容） */
  before: string
  after: string
  /** 'agent' = 通过 ACP fs/write_text_file；'disk' = 检测到外部程序直接改写了文件 */
  source: 'agent' | 'disk'
  /** 由渲染进程标记：改动发生在 Agent 回答期间（磁盘改动几乎必然来自 Agent 的文件编辑工具） */
  duringTurn?: boolean
}

/** 主进程推给渲染进程的会话事件（按 channel 区分对话面板与内联 AI） */
export type AgentEvent =
	| { type: 'user'; channel: string; text: string; selection?: string }
  | { type: 'status'; status: AgentStatus; info?: AgentInfo; error?: string }
  | { type: 'message'; channel: string; text: string }
  | { type: 'thought'; channel: string; text: string }
  | { type: 'tool'; channel: string; tool: ToolCallView }
  | { type: 'plan'; channel: string; entries: { content: string; status: string }[] }
  | { type: 'permission'; channel: string; permission: PermissionView }
  | { type: 'write'; channel: string; proposal: WriteProposal }
  | { type: 'done'; channel: string; stopReason: string }
  | { type: 'error'; channel: string; error: string }

export interface PromptInput {
	conversationId?: string
	title?: string
  /** 'chat' 为侧边对话；内联 AI 每次使用独立 channel */
  channel: string
  text: string
  /** 当前文档路径 */
  docPath?: string
  /** 当前文档在编辑器中的最新内容，随提示词附带给 Agent（仅在变化时重新附上） */
  docContent?: string
  /** 选中的文本，作为上下文引用 */
  selection?: string
  /** 新开会话（清空上下文） */
  fresh?: boolean
}

export interface DocumentRecord {
  id: string
  path: string
  title: string
  slug: string
  summary: string
  category: string
  status: string
  theme: string
  tags: string[]
  updatedAt: string
}

export interface Conversation {
  id: string
  documentId: string
  title: string
  agentId: string
  sessionId: string
  workingDirectory: string
  createdAt: string
  updatedAt: string
}

export interface MarkGoApi {
  history: {
    document(path: string): Promise<DocumentRecord>
    list(documentId: string): Promise<Conversation[]>
    load(id: string): Promise<{ conversation: Conversation; events: AgentEvent[] }>
    bind(id: string, path: string): Promise<Conversation>
    delete(id: string): Promise<void>
  }
  fonts: {
    list(): Promise<SystemFont[]>
  }
  settings: {
    get(): Promise<AppSettings>
    set(patch: Partial<AppSettings>): Promise<AppSettings>
    onChange(cb: () => void): () => void
  }
  fs: {
    openFolder(): Promise<string | null>
    openFile(): Promise<string | null>
    listTree(root: string): Promise<FileNode[]>
    read(path: string): Promise<string>
    write(path: string, content: string): Promise<void>
    create(dir: string, name: string, kind: 'file' | 'dir'): Promise<string>
    rename(path: string, newName: string): Promise<string>
    /** 把文件或文件夹移动到另一个文件夹，返回新路径 */
    move(path: string, destDir: string): Promise<string>
    remove(path: string): Promise<void>
    saveAs(content: string, suggestedName: string): Promise<string | null>
    reveal(path: string): Promise<void>
    exportHtml(html: string, suggestedName: string): Promise<string | null>
    /** 另存文件；data 为文本或 base64 data URI */
    saveFile(data: string, suggestedName: string): Promise<string | null>
    pickImage(): Promise<string | null>
    exists(path: string): Promise<boolean>
    /** 未命名草稿的持久化路径（位于用户数据目录） */
    scratchPath(): Promise<string>
  }
  /** 导入的 Typora 主题 */
  themes: {
    list(): Promise<TyporaThemeInfo[]>
    /** 选择一个或多个 .css 文件导入；取消时 themes 与 errors 均为空 */
    import(): Promise<TyporaThemeImport>
    /** 选择文件夹，批量导入其中所有主题 */
    importFolder(): Promise<TyporaThemeImport>
    remove(id: string): Promise<void>
    /** 在文件管理器中打开主题目录 */
    openFolder(): Promise<void>
    onChange(cb: () => void): () => void
  }
  /** 通过 Pandoc 导出 */
  export: {
    formats(): Promise<ExportFormat[]>
    pandoc(pandocPath: string): Promise<PandocInfo>
    run(req: ExportRequest): Promise<{ path?: string; canceled?: boolean; error?: string }>
    /** 选择参考文档、样式表、封面图片或 Pandoc 程序 */
    pickFile(kind: 'docx' | 'odt' | 'css' | 'image' | 'pandoc'): Promise<string | null>
    /** 一键安装执行的命令；当前系统不支持时为空字符串 */
    installCommand(tool: InstallTool): Promise<string>
    /** 一键安装 Pandoc 或 PDF 引擎（Windows：winget；macOS：在终端中执行 Homebrew；Linux：pkexec + apt） */
    install(tool: InstallTool): Promise<InstallResult>
  }
  image: {
    /** 上传本地文件路径列表 */
    uploadPaths(paths: string[], docPath?: string): Promise<UploadResult>
    /** 上传剪贴板/拖拽得到的二进制图片 */
    uploadBuffer(data: ArrayBuffer, ext: string, docPath?: string): Promise<UploadResult>
    testPicgo(): Promise<UploadResult>
    /** 把正文中的一张图片（本地或网络）上传到 PicGo 图床 */
    uploadToHost(src: string, docPath?: string): Promise<UploadResult>
    /** 把网络图片下载到文档的本地图片目录 */
    download(src: string, docPath?: string): Promise<UploadResult>
    /** 在文件管理器中显示本地图片；找不到时返回 false */
    reveal(src: string, docPath?: string): Promise<boolean>
    /** AI 生图：按「设置 → 图片处理 → AI 生图」的配置生成一张图片 */
    generate(request: ImageGenRequest): Promise<ImageGenResult>
    capabilities(provider: string, model: string): Promise<ImageGenCapabilities>
    readReference(src: string, docPath?: string): Promise<ImageGenResult>
    /** 文件对象 -> 绝对路径（拖拽时使用） */
    pathForFile(file: File): string
  }
  wechat: {
    testConnection(): Promise<{ ok: boolean; error?: string }>
    publishDraft(input: WechatDraftInput): Promise<WechatDraftResult>
  }
  backup: {
    status(): Promise<BackupStatus>
    test(): Promise<BackupTestResult>
    run(): Promise<BackupRunResult>
    onStatus(cb: (status: BackupStatus) => void): () => void
  }
  clipboard: {
    writeHtml(html: string, text: string): Promise<void>
    writeImage(dataUrl: string): Promise<void>
  }
  shell: {
    openExternal(url: string): Promise<void>
  }
  ai: {
    start(): Promise<{ ok: boolean; info?: AgentInfo; error?: string }>
    stop(): Promise<void>
    prompt(input: PromptInput): Promise<{ ok: boolean; stopReason?: string; error?: string; conversation?: Conversation }>
    cancel(channel: string): Promise<void>
    respondPermission(requestId: string, optionId: string | null): void
    /** 对写入提议的决定：接受时 content 为最终写入内容（可能是部分接受的结果） */
    resolveWrite(requestId: string, accepted: boolean, content?: string): void
    /** 告知主进程当前打开的文档与实时内容（供 Agent 读取未保存的修改） */
    setActiveDoc(path: string | null, markdown: string): void
    /** 渲染进程刚保存文件后告知，避免被误判为外部修改 */
    markSaved(path: string, content: string): void
    onEvent(cb: (e: AgentEvent) => void): () => void
  }
  platform: string
  /** 运行时能力声明（缺省按桌面端能力处理） */
  capabilities?: RuntimeCapabilities
  app: {
    info(): Promise<AppInfo>
    /** 启动时取走待打开的文件（从桌面等外部打开 MarkGo 时） */
    takeOpenPath(): Promise<string | null>
    checkUpdate(manual?: boolean): Promise<UpdateCheck>
    /** 下载并安装最新版本，成功后应用会退出并自动重新打开 */
    installUpdate(): Promise<{ ok: boolean; error?: string }>
    onUpdateProgress(cb: (p: UpdateProgress) => void): () => void
    /** 自动更新安装前，保存未写盘的修改 */
    onSaveRequest(cb: () => void): () => void
  }
  window: {
    newWindow(): Promise<void>
    claimDocument(path: string): Promise<boolean>
    setOpenDocuments(paths: string[]): Promise<void>
    onDocumentsMoved(cb: (change: { from: string; to: string }) => void): () => void
    routeOpen(path: string, kind: 'file' | 'workspace', forceNew?: boolean): Promise<boolean>
    completeClose(saved: boolean): Promise<void>
    onCloseRequest(cb: () => void): () => void
    setDark(dark: boolean, bg?: string): void
    minimize(): void
    toggleMaximize(): void
    toggleFullscreen(): void
    close(): void
    /** 本次启动是否使用系统原生窗口按钮（切换需重启） */
    nativeControls: boolean
    onMaximizeChange(cb: (maximized: boolean) => void): () => void
  }
  onMenu(cb: (action: string) => void): () => void
  onOpenPath(cb: (path: string) => void): () => void
  /** 从托盘 / 程序坞菜单打开最近的文件夹 */
  onOpenWorkspace(cb: (dir: string) => void): () => void
  /** Web 服务端文件树变更广播（小团队实时同步侧栏） */
  onWorkspaceChanged?(cb: () => void): () => void
  /** Web 鉴权模式下的当前用户与登出操作 */
  auth?: {
    authEnabled: boolean
    email?: string
    user: string
    displayName?: string
    role: 'admin' | 'member'
    logout(): Promise<void>
  }
  /** Web 服务端团队成员管理（仅 Web 模式提供） */
  users?: {
    list(): Promise<TeamUser[]>
    create(input: TeamUserCreate): Promise<TeamUser>
    update(email: string, patch: TeamUserPatch): Promise<TeamUser>
    remove(email: string): Promise<void>
    changePassword(oldPassword: string, newPassword: string): Promise<void>
  }
  /** Web 服务端个人多知识库管理（仅 Web 模式提供） */
  workspaces?: {
    list(): Promise<Workspace[]>
    create(name: string): Promise<Workspace>
    rename(id: string, name: string): Promise<Workspace>
    remove(id: string): Promise<void>
    moveEntry(path: string, targetWorkspaceId: string): Promise<{ path: string; movedAssets: number; copiedAssets: number }>
    getPermissions?(id: string): Promise<WorkspacePermissionsData>
    updatePermissions?(
      id: string,
      input: { visibility?: WorkspaceVisibility; ownerEmail?: string; members: { email: string; permission: WorkspacePermission }[] }
    ): Promise<Workspace>
    onChange(cb: () => void): () => void
  }
  /** Web 服务端跨知识库快速搜索 */
  search?(query: string, scope: 'all' | 'current', workspace?: string): Promise<SearchHit[]>
  /** Web 服务端回收站管理 */
  trash?: {
    list(): Promise<TrashItem[]>
    restore(name: string, targetWorkspaceId?: string): Promise<string>
    remove(name: string): Promise<void>
    empty(): Promise<void>
  }
  /** Web 服务端上传本地文件或文件夹到指定目录 */
  uploadFiles?(targetDir: string, entries: UploadEntry[]): Promise<FileUploadResult>
}
