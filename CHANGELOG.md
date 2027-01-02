# 更新日志

每个版本发布时，GitHub Release 的说明取自本文件对应版本的小节，按「修复问题、新增功能、优化改进、下载地址」组织，没有内容的小节不写。发版前请先在这里补充内容。

介绍页顶部的「新版本」提示取自版本小节里的 `<!-- 亮点：... -->`（在 GitHub Release 中不显示），没有写就截取第一条说明的开头。

## v0.8.0

<!-- 亮点：新增 Docker 部署 / PWA、个人多知识库、跨工作区移动、全局搜索及 OpenAI 兼容 AI 模型支持 -->

### 新增功能

- **Docker 部署 / Web 模式**：
  - 新增独立服务端 `markgo-server`、`Dockerfile`、`docker-compose.yml`、`.env.example` 以及 GitHub Actions 多架构 Docker 镜像构建（`ghcr.io/quietseek/markgo:latest`，支持 `linux/amd64` / `linux/arm64`）。
  - 支持通过环境变量 `MARKGO_ADMIN_EMAIL` / `MARKGO_ADMIN_PASSWORD` 初始化邮箱密码管理员账号（SQLite `users.db` 持久化），支持 RBAC 多账号管理，也可留空免登录使用。
  - 支持 PWA 安装到桌面或手机主屏，并为移动端适配侧边栏和 AI 面板抽屉布局。
- **个人多知识库**：
  - 在 `/workspace/` 下按平级目录管理多个知识库（`/workspace/default`、`/workspace/<名称>` 等），支持侧边栏切换、新建、重命名和删除。
  - 支持将笔记或整个文件夹跨知识库移动，自动处理随行本地图片及附件（独享资源随文件迁移、共享资源复制、相对路径自动重写）。
- **OpenAI 兼容 AI 模型**：
  - 桌面端和 Web 端均支持接入 OpenAI、DeepSeek、OpenRouter、硅基流动、通义千问、Ollama 等 OpenAI 兼容 HTTP 接口，延续段落级 / 词级差异审阅体验。
- **全局快速搜索 / 回收站恢复**：
  - 新增 `Ctrl/⌘ + K` 全局搜索弹框，支持跨全部或当前知识库按文件名和全文检索，支持键盘上下导航和最近文档快捷入口。
  - 新增 Web 回收站界面，支持查看已删除文件、一键恢复及清空回收站；侧边栏同步恢复 Web 端云备份状态指示。

### 修复问题

- 修复 AI 流式写入或整篇替换文档后，左侧大纲面板未及时刷新的问题。
- 修复带 YAML 元信息（Front Matter）的文档导出 PDF 时首行 `<h1>` 触发分页导致第一页空白的问题，并隐藏打印时的 Web 标签栏。
- 修复 Web 端在无 Pandoc 环境下的导出格式展示问题；Docker 镜像默认集成 `pandoc-cli`（支持 DOCX / EPUB / PPTX / LaTeX 导出，可通过 `INSTALL_PANDOC=0` 构建精简版）。
- 修复 Windows 下删除含子目录的知识库时因文件监听句柄未释放导致的权限拒绝错误。

### 优化改进

- 规范 Web 端全部 RPC 路径为 `/api/rpc/<domain>/<action>`，补全 `[HTTP]`、`[RPC]`、`[AUTH]`、`[SSE]`、`[AI]` 结构化服务端日志。
- 统一替换浏览器原生 `window.prompt`，改用应用内样式一致的输入确认弹框。
- 重写中英文 README 并更新官网介绍页。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片 / Intel 通用） | [MarkGo-0.8.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.8.0/MarkGo-0.8.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.8.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.8.0/MarkGo-0.8.0-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.8.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.8.0/MarkGo-0.8.0-linux-amd64.deb) |
| Docker（amd64 / arm64） | `ghcr.io/quietseek/markgo:0.8.0` / `ghcr.io/quietseek/markgo:latest` |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 和 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.8

<!-- 亮点：内置排版主题与 Typora 主题默认针对整个软件外壳生效，标题栏、侧边栏、工具栏、状态栏与编辑区视觉统一 -->

### 优化改进

- 内置主题与 Typora 主题默认针对整个软件生效：
  - 15 套内置排版主题现已自动推导整机 UI 配色（标题栏、侧边栏、格式工具栏、文档标签、状态栏与弹窗）及明暗状态，编辑区去掉多余的白底卡片包裹，与整体界面无缝融合。
  - 增强 Typora 主题整机变量提取（支持 `--item-hover-bg-color`、`--active-file-bg-color`、`--active-file-border-color`、`--window-border`、`--select-text-bg-color` 及链接强调色回退），并与内置主题互斥挂载，避免两套样式冲突。
  - 同步原生窗口背景色为当前主题底色，减少窗口缩放或切换主题时的闪烁；在排版菜单切换「系统 / 浅色 / 深色」外观时自动切回原生样式立即生效。
  - 优化壳层视觉一致性：统一标题栏、工具栏、侧边栏与状态栏底色及柔和中性分隔线，将格式工具栏移出滚动容器以消除右侧滚动条缝隙。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.8-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.8/MarkGo-0.7.8-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.8-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.8/MarkGo-0.7.8-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.8-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.8/MarkGo-0.7.8-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.7

<!-- 亮点：Markdown 图片支持双击、右键或悬停工具栏浮层放大查看，支持滚轮缩放与拖拽平移 -->

### 新增功能

- 图片支持浮层放大查看（[#11](https://github.com/quietseek/markgo/issues/11)）：
  - 支持通过双击图片、右键菜单「放大查看」或悬停工具栏放大按钮将图片从文档中浮层弹出，悬停图片时指针提示可放大。
  - 浮层查看器支持以鼠标指针为锚点的滚轮/触控板缩放（`20%`–`800%`）、放大后左键拖拽平移、双击图片快速切换放大/还原，以及 `1:1` 原始尺寸、顺时针旋转 90°、还原视图与文档内多图切换（`←` / `→`）。
  - 支持键盘快捷操作（`Esc` 关闭、`+`/`-` 缩放、`0` 还原、`1` 原始尺寸、`R` 旋转），并在左上角显示图片说明与原始分辨率。
  - 新增图片右键菜单，集成放大查看、上传图床/存到本地、替换、AI 改图、编辑说明、复制地址、在文件夹中显示与删除等常用操作。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.7-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.7/MarkGo-0.7.7-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.7-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.7/MarkGo-0.7.7-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.7-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.7/MarkGo-0.7.7-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.6

<!-- 亮点：笔记库支持向 S3、WebDAV、GitHub 自动增量备份 -->

### 新增功能

- 支持将当前笔记库自动增量备份到 **S3 兼容存储**（AWS S3 / Cloudflare R2 / MinIO / 阿里云 OSS 等）、**WebDAV**（坚果云 / Nextcloud / Alist / NAS 等）与 **GitHub** 仓库：
  - 基于文件 SHA-256 哈希做增量同步，仅上传新增或修改的笔记及图片资源，自动跳过 `.git`、`node_modules` 及隐藏文件；GitHub 方式会将每次增量变动合并为单个原子提交。
  - 支持保存/重命名/移动后 10 秒防抖自动备份、后台定时备份（5 分钟～3 小时可选）、手动立即备份与一键连接测试，默认关闭远端同步删除以防误删。
  - S3 Secret Access Key、WebDAV 密码与 GitHub Access Token 均通过系统钥匙串加密保存；启用自动备份后侧边栏左下角实时显示同步状态。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.6-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.6/MarkGo-0.7.6-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.6-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.6/MarkGo-0.7.6-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.6-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.6/MarkGo-0.7.6-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.5

<!-- 亮点：大纲支持逐级折叠、按层级过滤、全部折叠/展开与定位当前标题 -->

### 新增功能

- 大纲面板支持标题折叠与按层级过滤（仅作用于大纲视图，不影响正文渲染）：
  - 支持对包含下级标题的大纲节点逐级折叠与展开，折叠时显示隐藏的下级标题数量，并在切换文档标签或调整过滤范围时保留折叠状态。
  - 顶部工具栏新增层级过滤入口，内置「全部」「H1–H2」「H1–H3」「H1–H4」快捷预设及任意 `起始 (H1–H6)` 至 `截止 (H1–H6)` 自定义范围，同时适配侧边栏「标签切换」与「文件下方」两种大纲布局。
  - 顶部工具栏提供「全部折叠」「全部展开」与「定位当前标题」入口：编辑区滚动时自动高亮当前阅读标题，点击定位可一键展开折叠祖先并滚动到大纲对应位置。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.5-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.5/MarkGo-0.7.5-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.5-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.5/MarkGo-0.7.5-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.5-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.5/MarkGo-0.7.5-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.4

<!-- 亮点：Typora 风格块级 HTML 实时预览与源码编辑，本地图片目录支持预设与文档名模板 -->

### 新增功能

- 块级 HTML 升级为 Typora 风格编辑体验：离开时直接呈现渲染效果，点击或方向键进入时展开带语法高亮的 HTML 源码编辑器并在下方同步实时预览；支持 `/html` 斜杠命令、输入 `<div>` / `<details>` / `<center>` / `<!--` 等标签回车触发、Prettier 一键格式化、查找替换以及外部 `https://` `<iframe>` 沙箱预览。
- 本地图片目录支持下拉选择或直接输入：默认提供当前文档目录下的 `assets` 与按文档名称建目录的 `${filename}.assets` 预设，并支持任意包含 `${filename}` 变量的自定义相对或绝对路径。

### 优化改进

- 示例文档新增「原生 HTML」章节，展示行内标签、居中容器、内嵌 Markdown 的 `<details>` 折叠块与合并单元格表格，并补充本地图片目录预设说明。
- PDF 打印导出时隐藏 HTML 源码框、悬浮工具条与注释占位，仅打印渲染结果，同时避免文档开头的纯注释影响一级标题分页。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.4-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.4/MarkGo-0.7.4-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.4-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.4/MarkGo-0.7.4-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.4-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.4/MarkGo-0.7.4-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.3

<!-- 亮点：编辑区支持原生 HTML，macOS 快捷键与全屏体验修复 -->

### 修复问题

- 编辑区支持原生 HTML：`<div align>`、`<details>`、`<kbd>`、带宽度的 `<img>` 等按渲染效果显示，双击即可编辑源码；此前这些 HTML 会在保存时丢失，现在原样保留。
- macOS 下 ⌘C / ⌘V / ⌘X / ⌘A 快捷键恢复可用。
- macOS 全屏时点击绿色按钮可正常退出全屏；全屏状态下关闭窗口不再留下黑屏。
- macOS 字体列表补全苹方等系统中文字体。

### 优化改进

- 应用图标按 macOS 规范留出边距，在程序坞和启动台中与其他应用大小一致。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.3-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.3/MarkGo-0.7.3-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.3-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.3/MarkGo-0.7.3-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.3-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.3/MarkGo-0.7.3-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.2

<!-- 亮点：顶部双击切换全屏，窗口初始大小随屏幕自适应 -->

### 新增功能

- 双击顶部标题或空白区域即可进入 / 退出全屏；按住顶部拖动仍可移动窗口，顶部按钮不会误触发全屏切换。

### 优化改进

- 初始窗口宽高改为所在屏幕可用区域的约 85%，自动居中，并考虑显示缩放、任务栏和小屏幕的尺寸限制。
- 从已有窗口新建时，在来源窗口所在屏幕打开；初始尺寸只在窗口创建时设置，不影响后续手动调整。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.2-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.2/MarkGo-0.7.2-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.2-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.2/MarkGo-0.7.2-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.2-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.2/MarkGo-0.7.2-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.1

<!-- 亮点：大纲位置可配置，更新检查告别 GitHub API 限流 -->

### 新增功能

- 新增「设置 → 通用设置 → 窗口 → 大纲位置」选项：默认以「文件 / 大纲」标签切换，也可在文件列表下方同时显示当前文档大纲；切换文件后自动更新，两个区域独立滚动。

### 修复问题

- 隐藏多文档标签栏的滚动条，保留横向滚动、快捷键切换及选中标签自动滚入可视区域的能力。
- 更新检查改为读取官网静态 `latest.json`，不再占用 GitHub REST API 的匿名额度；安装包仍从 GitHub Releases 下载。

### 优化改进

- 自动更新检查间隔调整为 6 小时，缓存保存到应用数据目录并在多窗口间共享；手动检查支持刷新，1 分钟内合并重复请求。
- 官网与客户端共用静态更新清单；每次发布后自动生成，发布信息读取失败或安装包未齐备时停止部署，保留上次成功的线上版本。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.1/MarkGo-0.7.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.1/MarkGo-0.7.1-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.1/MarkGo-0.7.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.7.0

<!-- 亮点：文档标签页、文章会话历史与 AI 参考图改图 -->

### 新增功能

- 新增可配置的文档标签页，默认关闭；在「设置 → 通用设置 → 窗口」开启后可快速切换多篇文档，支持快捷键与中键关闭，关闭最后一个标签页时打开只读功能示例。
- AI 对话与文章关联，可查看和继续历史会话；文章信息与会话索引保存到应用存储目录，消息通过 ACP 从智能体恢复，不重复保存本地消息副本。
- 空段落新增紧凑的浮动插入菜单，提供标题、列表、引用、代码块、图片及更多命令。
- AI 生图支持上传、拖入和粘贴参考图，选择画面比例与画质；GPT Image 与豆包 Seedream 4 / 5 支持文字改图及基于结果继续修改。
- 正文图片新增「AI 改图」入口，支持预览最近 6 个生成版本、另存图片、插入文档或替换原图，替换后可撤销恢复。

### 修复问题

- 修复 AI 对话按内容类型堆叠的问题，文字、思考和工具事件按发生顺序展示，历史回放与实时对话保持一致。
- 修复恢复 AI 会话时将应用注入的文档全文、资源包装和提示内容显示为用户消息的问题。
- 修复 Windows 应用内更新启动时闪现终端窗口的问题；从本版本发起后续更新时生效。

### 优化改进

- 标签页采用微圆角、柔和描边和选中效果；切换、关闭及另存文档时保留保存检查，并协调跨窗口的文档占用。
- 生图面板采用描述与大预览并排布局，兼容深色和窄窗口；画质使用统一下拉框，按模型能力最多提供 11 种常用比例。
- 生图请求失败时保留已有结果并允许重试；参考图在生成时发送，确认插入后再按图片设置保存到本地或图床。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.7.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.7.0/MarkGo-0.7.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.7.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.7.0/MarkGo-0.7.0-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.7.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.7.0/MarkGo-0.7.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.6.1

<!-- 亮点：自定义字体与字重，直观调整 PDF 页边距 -->

### 新增功能

- 在「设置 → 编辑器 → 原生样式」中自定义正文字体、字重及代码字体，支持搜索本机字体、中英文名称匹配、实时预览与恢复默认；自定义项覆盖编辑区主题，PDF 沿用编辑效果。
- PDF 页边距新增等比例纸张预览，上下左右输入框位于纸张对应方向，随纸张尺寸、横竖方向和边距实时更新；导出窗口与导出配置共用。

### 优化改进

- 本机字体优先显示中文名称，同时保留英文名与别名搜索；Windows 补充扫描注册字体路径，避免遗漏非标准目录中的字体。
- 字体选择控件统一宽度并右侧对齐，预览采用紧凑字号与间距，减少重复提示。
- AI 图表改用魔法棒图标，与 Mermaid 流程节点图标区分；工具栏、斜杠菜单和浮动工具栏保持一致。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.6.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.6.1/MarkGo-0.6.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.6.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.6.1/MarkGo-0.6.1-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.6.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.6.1/MarkGo-0.6.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.6.0

<!-- 亮点：多窗口写作与 AI Mermaid 图表生成 -->

### 修复问题

- Windows「打开方式」中的应用名称统一显示为 MarkGo，不再显示整句应用描述。

### 新增功能

- 支持新建独立窗口（`Ctrl+Shift+N` / `⌘⇧N`），文件右键可选择「在新窗口打开」。
- 在「设置 → 通用设置 → 窗口」中选择打开文件使用当前窗口或新窗口、打开不同工作区时覆盖或新建窗口；跨工作区时优先使用工作区设置，已打开的文件会切换到对应窗口。
- 新增 AI Mermaid 图表生成：从 `/` 命令、顶部工具栏或选中文字后的图表按钮进入，支持自然语言描述、停止生成、源码编辑和图表预览，确认后插入并支持撤销。
- Windows 安装版为 `.md` 和 `.markdown` 文件添加「用 MarkGo 打开」右键菜单，随安装或升级注册、卸载时移除；Windows 11 中位于「显示更多选项」。

### 优化改进

- 各窗口独立管理文档、工作区、草稿和 AI 会话，共享应用设置；关闭单个窗口不影响其他窗口，最后一个窗口按设置退出或保留在后台。
- 切换文档和关闭窗口前等待保存完成，保存失败时保留窗口，避免遗漏编辑器尚未同步的输入。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.6.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.6.0/MarkGo-0.6.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.6.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.6.0/MarkGo-0.6.0-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.6.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.6.0/MarkGo-0.6.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.13

### 修复问题

- 修复 AI 写文章时正文仅显示在聊天窗口、没有写入新文档的问题；确认大纲并开始写作后，正文会实时写入编辑区并在完成后保存。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.13-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.13/MarkGo-0.5.13-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.13-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.13/MarkGo-0.5.13-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.13-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.13/MarkGo-0.5.13-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.12

### 修复问题

- 修复点击底部状态栏「原生样式」时排版主题菜单不可见的问题；字号与段距菜单也可正常向上展开。

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.12-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.12/MarkGo-0.5.12-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.12-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.12/MarkGo-0.5.12-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.12-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.12/MarkGo-0.5.12-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.11

<!-- 亮点：默认设置更贴近写作习惯：铺满宽度、14 号字、宽松间距 -->

### 修复问题

- 编辑区较窄（如打开 AI 助手面板）时，底部状态栏的字数、主题名等不再折行

### 优化改进

- 调整新安装时的默认设置：关闭窗口时最小化到托盘（macOS 为保留在程序坞），窗口按钮使用红绿灯并位于右侧，编辑区宽度为铺满，原生样式字号 14、行距与段距为宽松；已保存过的设置不受影响
- 介绍页截图按新的默认设置重新生成，示例文档涵盖更多编辑功能

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.11-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.11/MarkGo-0.5.11-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.11-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.11/MarkGo-0.5.11-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.11-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.11/MarkGo-0.5.11-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.10

<!-- 亮点：Mermaid 图表改用 PlantUML rose 配色 -->

### 优化改进

- Mermaid 图表改用 PlantUML rose 配色（浅黄底、玫红描边与箭头、黄色便签、投影），流程图、时序图、甘特图、饼图、思维导图等风格统一；深色模式下按同样色相调暗，复制、导出与发布仍为浅色

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.10-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.10/MarkGo-0.5.10-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.10-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.10/MarkGo-0.5.10-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.10-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.10/MarkGo-0.5.10-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.9

### 新增功能

- 导出 PDF 改为按编辑区当前的样式（排版主题、Typora 主题）直接生成，不再经过 Pandoc 与 LaTeX，也不弹出打印对话框，无需安装任何软件
- PDF 页边距可选常规、窄、适中、宽等常用方案，也可分别设置上下左右边距（厘米）
- PDF 可选每个一级标题另起一页（文档开头的一级标题除外），默认关闭

### 优化改进

- 深色主题下不能导出 PDF，导出对话框会提示先切换到浅色主题
- 未安装 Pandoc 时也可直接导出 PDF；移除 PDF 引擎、正文字体等 Pandoc PDF 设置与 LaTeX 安装说明
- 更新未命名草稿的欢迎内容：补充公式、上下标、AI 写作、AI 生图、查找替换、专注模式、导出等功能介绍与快捷键

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.9-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.9/MarkGo-0.5.9-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.9-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.9/MarkGo-0.5.9-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.9-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.9/MarkGo-0.5.9-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.8

### 修复问题

- 修复导出 PDF 时 MiKTeX 为每个缺失的宏包逐个弹窗询问安装：现在会自动安装缺失的宏包
- 修复一键安装 PDF 引擎后导出仍提示大量宏包未安装：Windows 安装 MiKTeX 后开启自动安装缺失宏包；macOS 安装 BasicTeX 后用 tlmgr 补装中文（xeCJK）等所需宏包；Linux 改为安装 texlive-xetex、texlive-latex-extra、texlive-lang-chinese 与 Noto CJK 字体

### 优化改进

- 导出 PDF 缺少宏包时，错误信息会指出缺少的宏包，并给出对应系统的安装方法

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.8-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.8/MarkGo-0.5.8-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.8-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.8/MarkGo-0.5.8-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.8-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.8/MarkGo-0.5.8-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。

## v0.5.7

### 优化改进

- 统一全局下拉选择框的样式，替换系统原生下拉框：圆角菜单、当前项打勾、右侧显示说明（如纸张尺寸、文件扩展名、「未安装」），支持键盘操作，空间不足时向上展开
- AI 生图的「模型」改为可输入的下拉框：可从列表选择，输入时自动筛选

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.7-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.7/MarkGo-0.5.7-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.7-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.7/MarkGo-0.5.7-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.7-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.7/MarkGo-0.5.7-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.6

### 修复问题

- 修复导入 phycat 等 Typora 主题后，编辑区左侧多出一条彩色竖线、背景纹理超出写作区的问题（列表项与写作区现与 Typora 一样作为定位容器）

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.6-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.6/MarkGo-0.5.6-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.6-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.6/MarkGo-0.5.6-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.6-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.6/MarkGo-0.5.6-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.5

### 新增功能

- 未安装 Pandoc 或 PDF 引擎时提供「一键安装」：Windows 通过 winget 安装 Pandoc / MiKTeX，macOS 在终端中通过 Homebrew 安装 Pandoc / BasicTeX，Linux 通过 apt 安装 Pandoc / TeX Live；安装完成后自动重新检测
- 左侧文件可切换为文件树或平铺列表
- 文件树支持拖动文件或文件夹，移动到其他文件夹
- 文件右键菜单新增「导出…」

### 优化改进

- 从桌面、文件管理器打开文档时，侧栏直接打开文档所在的文件夹
- 文件树只显示 Markdown 文件，隐藏不含 Markdown 文件的文件夹（空文件夹保留）
- 设置窗口左侧栏加宽；「AI 集成」改名为「ACP 集成」，「导出」改名为「导出配置」
- 去掉标题栏的导出按钮，状态栏的导出按钮只保留图标

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.5-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.5/MarkGo-0.5.5-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.5-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.5/MarkGo-0.5.5-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.5-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.5/MarkGo-0.5.5-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.4

### 新增功能

- 「设置」中新增「导出」选项卡：查看 Pandoc 安装状态、重新检测、指定程序位置，并按格式修改导出选项
- PDF 支持 A4、A3、A5、B5、B4、Letter、Legal 纸张，以及纵向 / 横向（打印为 PDF 与 Pandoc 均适用；Typst 引擎不支持横向）

### 优化改进

- 标题栏右侧新增导出按钮，状态栏的导出按钮改为带文字，不再只能通过快捷键找到导出
- 导出对话框中可直接「导出排版 HTML」，Windows / Linux 也能使用该功能

### 修复问题

- 修复使用 Typst 引擎导出 Letter 纸张的 PDF 时失败的问题

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.4-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.4/MarkGo-0.5.4-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.4-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.4/MarkGo-0.5.4-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.4-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.4/MarkGo-0.5.4-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.3

### 新增功能

- **打印为 PDF**：导出 PDF 不再必须安装 LaTeX。没有检测到 PDF 引擎时，按编辑区当前的样式（排版主题、Typora 主题或原生样式，含公式与 Mermaid 图表）打开系统打印对话框，选择「存储为 PDF」/「Microsoft Print to PDF」即可保存
  - 导出对话框中可选择 PDF 生成方式：自动（有 PDF 引擎时用 Pandoc，否则打印为 PDF）、打印为 PDF、Pandoc
  - 纸张与页边距对两种方式都有效
  - 未安装 Pandoc 时，也可在安装说明页点击「直接打印为 PDF」

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.3-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.3/MarkGo-0.5.3-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.3-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.3/MarkGo-0.5.3-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.3-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.3/MarkGo-0.5.3-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.2

### 优化改进

- 删除 Typora 主题、将文件移到废纸篓时，改用与应用风格一致的确认框（取代系统弹窗），并说明删除的影响
- 已导入的 Typora 主题改为下拉列表，每个主题上可直接设为浅色 / 深色主题（再次点击取消）或删除

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.2-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.2/MarkGo-0.5.2-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.2-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.2/MarkGo-0.5.2-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.2-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.2/MarkGo-0.5.2-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.1

### 优化改进

- 状态栏排版菜单中，「系统 / 浅色 / 深色」外观切换移到「原生样式」同一行的右侧，顺序调整为系统、浅色、深色

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.1/MarkGo-0.5.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.1/MarkGo-0.5.1-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.1/MarkGo-0.5.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.5.0

### 新增功能

- **通过 Pandoc 导出**：「文件 → 导出…」（⌘⇧P / Ctrl+Shift+P）或状态栏的导出按钮，可导出 PDF、Word、OpenOffice、RTF、EPUB、PowerPoint、HTML、LaTeX、MediaWiki、reStructuredText、Textile、Org、AsciiDoc、纯文本
  - PDF：可选 PDF 引擎（默认自动选择，优先 xelatex）、纸张、页边距与正文字体，中文文档默认使用系统中文字体
  - Word / OpenOffice 可指定参考文档沿用其样式；HTML 可指定样式表并把图片嵌入为单个文件；EPUB 可设置封面
  - 通用选项：生成目录、标题编号、导出后打开文件或在文件夹中显示，以及各格式 / 通用的额外 Pandoc 参数
  - 未安装 Pandoc 时显示 Windows、macOS、Linux 的安装方法（可一键复制命令），安装后点击「重新检测」即可

### 修复问题

- 修复 Windows 卸载界面等处中文显示为乱码的问题

### 优化改进

- Windows 默认安装目录改为 `C:\Program Files\MarkGo`，升级时自动从原来的 `Program Files\quietseek\MarkGo` 迁移并删除旧目录

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.5.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.5.0/MarkGo-0.5.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.5.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.5.0/MarkGo-0.5.0-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.5.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.5.0/MarkGo-0.5.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.4.3

### 修复问题

- 修复导入 Typora 主题时，资源文件夹与主题文件名不同（如 drake-light.css 使用的 drake 文件夹）而没有一并导入、导致字体和图片缺失的问题：现在会自动导入主题样式表中引用到的文件夹

### 新增功能

- Typora 主题支持一次选择多个 .css 文件导入
- 新增「从文件夹批量导入」：选择 Typora 的主题文件夹（或任意包含主题的文件夹），自动导入其中所有主题，跳过 base.user.css 等自定义覆盖文件
- 新增「打开主题目录」，可在文件管理器中手动添加或删除主题文件，回到应用后列表自动刷新

### 优化改进

- 删除主题时一并删除它独用的资源文件夹，仍被其他主题使用的文件夹会保留

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.4.3-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.4.3/MarkGo-0.4.3-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.4.3-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.4.3/MarkGo-0.4.3-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.4.3-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.4.3/MarkGo-0.4.3-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.4.2

### 修复问题

- 修复 Windows 自动更新时弹出「选择一个应用以打开此 .download 文件」、无法安装的问题（v0.4.1 及更早版本需手动下载安装一次本版本，之后即可正常自动更新）

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.4.2-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.4.2/MarkGo-0.4.2-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.4.2-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.4.2/MarkGo-0.4.2-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.4.2-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.4.2/MarkGo-0.4.2-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.4.1

### 优化改进

- 移除已不再使用的单独文档窗口相关代码，所有文档统一在主窗口中打开

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.4.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.4.1/MarkGo-0.4.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.4.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.4.1/MarkGo-0.4.1-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.4.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.4.1/MarkGo-0.4.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.4.0

### 新增功能

- **支持 Typora 主题**：在「设置 → 通用设置 → 外观」中导入 Typora 的 .css 主题（连同旁边的同名资源文件夹），并分别选作浅色、深色外观的主题；跟随系统时自动切换
  - 界面（侧栏、工具栏、对话框）采用主题的配色，深浅以主题背景色为准
  - 编辑区使用「原生样式」时套用主题的正文排版；套用排版主题时仍以排版主题为准
  - 代码块高亮映射为主题的配色；Typora 自身界面、图表与源码模式的样式不会带入

### 优化改进

- 不再提供 Linux AppImage 安装包，Linux 请使用 .deb 安装包；从 AppImage 版本升级需手动安装

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.4.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.4.0/MarkGo-0.4.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.4.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.4.0/MarkGo-0.4.0-win-x64-setup.exe) |
| Linux（Debian / Ubuntu） | [MarkGo-0.4.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.4.0/MarkGo-0.4.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.3.1

### 优化改进

- 打开笔记库之外的文档（「打开文件」、双击、拖到程序图标）改为在主窗口中打开，侧栏的文件夹自动切换到文档所在的文件夹，不再单独新开窗口

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.3.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.3.1/MarkGo-0.3.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.3.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.3.1/MarkGo-0.3.1-win-x64-setup.exe) |
| Linux（AppImage） | [MarkGo-0.3.1-linux-x86_64.AppImage](https://github.com/quietseek/markgo/releases/download/v0.3.1/MarkGo-0.3.1-linux-x86_64.AppImage) |
| Linux（Debian / Ubuntu） | [MarkGo-0.3.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.3.1/MarkGo-0.3.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.3.0

### 修复问题

- Windows / Linux 启动后托盘没有图标：现在应用运行期间托盘图标一直显示
- MarkGo 正在运行时安装新版本会因文件被占用而失败：安装 / 卸载程序会先提示并关闭正在运行的 MarkGo

### 新增功能

- 应用内一键更新：发现新版本后在「关于」中点击「立即更新」，自动下载对应平台的安装包、安装并重新打开（macOS .app、Windows 安装版、Linux AppImage / deb）；启动时检查到新版本会提示
- 状态栏排版主题菜单的「原生样式」下可直接切换界面外观：系统 / 深色 / 浅色
- 设置 → 编辑器新增「原生样式」排版选项：字体（黑体 / 宋体）、字号、行距、段落间距，标题随正文字号等比缩放
- AI 写作的初稿实时流式写入编辑区，写作期间编辑区只读并可随时停止，完成后即可编辑；对话中只显示写入进度
- AI 写作的初稿开头自动生成元信息：title、slug、summary、category、status、theme（当前排版主题）、tags、updated_at；写完后文档按元信息中的 title 命名

### 优化改进

- Windows 安装程序的语言跟随系统（简体中文 / 英文），升级时安装到原来的目录
- 设置左侧栏改为三到四字的名称：通用设置、编辑器、图片处理、写作偏好、AI 集成、发布渠道

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.3.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.3.0/MarkGo-0.3.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.3.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.3.0/MarkGo-0.3.0-win-x64-setup.exe) |
| Linux（AppImage） | [MarkGo-0.3.0-linux-x86_64.AppImage](https://github.com/quietseek/markgo/releases/download/v0.3.0/MarkGo-0.3.0-linux-x86_64.AppImage) |
| Linux（Debian / Ubuntu） | [MarkGo-0.3.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.3.0/MarkGo-0.3.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.2.1

### 优化改进

- 元信息回到编辑区，以折叠块显示，可展开查看属性或编辑源码；套用排版主题时编辑区即发布效果的预览，不再显示元信息，切换到「原生样式」即可编辑
- 移除侧边栏「信息」页
- 顶部快捷操作栏图标改为左对齐

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.2.1-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.2.1/MarkGo-0.2.1-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.2.1-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.2.1/MarkGo-0.2.1-win-x64-setup.exe) |
| Linux（AppImage） | [MarkGo-0.2.1-linux-x86_64.AppImage](https://github.com/quietseek/markgo/releases/download/v0.2.1/MarkGo-0.2.1-linux-x86_64.AppImage) |
| Linux（Debian / Ubuntu） | [MarkGo-0.2.1-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.2.1/MarkGo-0.2.1-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.2.0

### 新增功能

- **单独打开的文档使用新窗口**：打开不在当前笔记库中的文件（「打开文件」、双击、拖到程序图标）时在新窗口中编辑，已打开的文件直接切换到对应窗口；笔记库中的文件仍在主窗口打开
- **侧边栏「信息」**：在「大纲」右侧新增「信息」页，集中查看与编辑元信息（YAML front matter），并显示字数、阅读时长、标题与图片数量、文件位置；编辑区中的元信息收为一行摘要，点击跳转到「信息」
- **代码块格式化**：JavaScript、TypeScript、JSON、CSS / SCSS / Less、HTML、Markdown、YAML、GraphQL、SQL 代码块可一键格式化
- **上下标**：支持 `H~2~O`、`x^2^` 写法，选区工具栏可设置上标 / 下标，复制与发布时同样生效

### 优化改进

- 打开文件夹后不再列出不含 Markdown 笔记的文件夹（如只放图片的 assets），完全空的文件夹保留
- 状态栏的图片插入方式改为与编辑区宽度相同的胶囊切换，可直接在「图床 / 本地」间切换
- AI 写作的篇幅改为短文 / 中篇 / 长文（长文约 1 万字），界面不再突出字数，Agent 以内容完整为准

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.2.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.2.0/MarkGo-0.2.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.2.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.2.0/MarkGo-0.2.0-win-x64-setup.exe) |
| Linux（AppImage） | [MarkGo-0.2.0-linux-x86_64.AppImage](https://github.com/quietseek/markgo/releases/download/v0.2.0/MarkGo-0.2.0-linux-x86_64.AppImage) |
| Linux（Debian / Ubuntu） | [MarkGo-0.2.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.2.0/MarkGo-0.2.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。

## v0.1.0

### 新增功能

- **笔记库**：以任意本地文件夹作为笔记库，文件均为标准 `.md`；支持新建、重命名、移到废纸篓、在文件管理器中显示，可快速切换最近打开的文件夹
- **所见即所得编辑**：基于 Tiptap 3，支持标题、列表、任务列表、表格、代码块（语法高亮）、Mermaid 图表、引用、高亮、链接、图片、数学公式；提供 `/` 命令菜单、顶部快捷操作栏、选区格式工具栏、查找替换、源码模式、大纲导航、专注模式与打字机模式
- **元信息**：文档开头的 YAML front matter 折叠显示与编辑
- **排版主题**：15 种主题直接作用于编辑区，可调整字号、段距，外链可转为文末脚注
- **复制与导出**：一键复制带排版的富文本（图表与公式自动转为图片），或导出排版 HTML
- **发布**：发布到微信公众号草稿箱，正文图片自动转存
- **图片**：粘贴、拖拽或命令插入；上传到 PicGo / PicList 图床，或保存到文档同级的图片目录
- **AI 生图**：支持 OpenAI、豆包、通义万相、智谱 AI、硅基流动及自定义 OpenAI 兼容接口
- **AI 写作**：通过 Agent Client Protocol 连接本机的 Claude Code、Codex、Gemini CLI 等 Agent，提供对话助手、按风格从话题生成大纲并成文、选区内联改写与续写、自然语言生成公式；Agent 对文档的修改须经差异审阅，可逐处接受
- **外观与窗口**：浅色 / 深色 / 跟随系统；关闭到后台，Windows / Linux 托盘菜单可自定义；经典或红绿灯窗口按钮

### 优化改进

- 基于 Wails 3 与系统 WebView 构建，不捆绑浏览器内核，安装包小巧、启动快
- 编辑内容自动保存，未命名草稿自动持久化
- AppSecret、API Key 等密钥经系统钥匙串中的密钥加密保存
- macOS 提供 Apple 芯片与 Intel 通用安装包

### 下载地址

| 系统 | 安装包 |
| --- | --- |
| macOS（Apple 芯片与 Intel 通用） | [MarkGo-0.1.0-mac-universal.dmg](https://github.com/quietseek/markgo/releases/download/v0.1.0/MarkGo-0.1.0-mac-universal.dmg) |
| Windows 10 / 11 | [MarkGo-0.1.0-win-x64-setup.exe](https://github.com/quietseek/markgo/releases/download/v0.1.0/MarkGo-0.1.0-win-x64-setup.exe) |
| Linux（AppImage） | [MarkGo-0.1.0-linux-x86_64.AppImage](https://github.com/quietseek/markgo/releases/download/v0.1.0/MarkGo-0.1.0-linux-x86_64.AppImage) |
| Linux（Debian / Ubuntu） | [MarkGo-0.1.0-linux-amd64.deb](https://github.com/quietseek/markgo/releases/download/v0.1.0/MarkGo-0.1.0-linux-amd64.deb) |

> Windows 需要 WebView2 运行时（系统通常已自带，安装程序会自动补装）；Linux 需要 GTK 4 与 WebKitGTK 6.0（Ubuntu 24.04+ / Debian 13+）。
> 安装包未经代码签名：macOS 首次打开如提示「已损坏」或「无法验证开发者」，请在终端执行 `xattr -cr /Applications/MarkGo.app`；Windows 如出现 SmartScreen 提示，点击「更多信息 → 仍要运行」。
