<h1 align="center">MarkGo</h1>

<p align="center"><b>小而美的桌面 / 自托管 Markdown 写作台</b><br>所见即所得排版、可控 AI 写作、多知识库管理、一键发布，桌面客户端和 Docker / PWA 均可用</p>

<div align="center">
  <a href="https://github.com/quietseek/markgo/actions/workflows/build.yml"><img alt="Build" src="https://github.com/quietseek/markgo/actions/workflows/build.yml/badge.svg"></a>
  <a href="https://github.com/quietseek/markgo/actions/workflows/docker.yml"><img alt="Docker" src="https://github.com/quietseek/markgo/actions/workflows/docker.yml/badge.svg"></a>
  <a href="https://github.com/quietseek/markgo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/quietseek/markgo"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue"></a>
  <img alt="Go" src="https://img.shields.io/github/go-mod/go-version/quietseek/markgo">
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Docker-lightgrey">
</div>

<p align="center">
  🌐 <a href="https://quietseek.github.io/markgo/">官网</a> ·
  ⬇️ <a href="#桌面客户端">下载桌面版</a> ·
  🐳 <a href="#docker-部署">Docker 部署</a> ·
  ✨ <a href="#核心功能">核心功能</a> ·
  🇨🇳 <a href="./README.md">简体中文</a> | 🇺🇸 <a href="./README.en.md">English</a>
</p>

<img width="1280" height="763" alt="MarkGo 主界面" src="https://github.com/user-attachments/assets/f4e34506-5380-4919-9b8d-2ca83fad6066" />

---

## 核心特色

- **所见即所得排版**：内置 15 套排版主题（整机外观联动），支持导入 Typora 主题；写的时候就是发出去的样子。
- **可控的 AI 协作**：桌面端复用本机已登录的 ACP Agent（Claude Code、Codex、Gemini CLI 等），桌面和 Web 端都支持 OpenAI 兼容模型；所有文档修改都要经过段落 + 词级差异审阅，确认后才生效。
- **一键出稿**：一键复制带排版的富文本、直发微信公众号草稿箱（公式转 SVG、Mermaid 转图片）；同时支持按编辑区样式导出 PDF、排版 HTML 以及 Pandoc 全格式（Word / EPUB / PPTX / LaTeX 等）。
- **纯文本本地存储**：笔记始终是标准 `.md` 文件，支持个人多知识库、跨库移动文章及随行附件、回收站还原、S3 / WebDAV / GitHub 增量备份，随时可配合 Git 或 Syncthing 使用。
- **桌面 / 自托管双形态**：十几 MB 的跨平台原生客户端（Wails 3），或一行 `docker compose` 启动带 PWA、移动端抽屉布局的自托管 Web 服务。

---

## 快速开始

### 桌面客户端

从 [Releases](https://github.com/quietseek/markgo/releases) 下载对应安装包，安装后支持应用内一键更新：

| 平台 | 安装包 | 运行环境 |
| --- | --- | --- |
| macOS（Apple Silicon / Intel 通用） | `MarkGo-<版本>-mac-universal.dmg` | macOS 11+ |
| Windows | `MarkGo-<版本>-win-x64-setup.exe` | Windows 10/11（自动补装 WebView2） |
| Linux | `MarkGo-<版本>-linux-amd64.deb` | Ubuntu 24.04+ / Debian 13+（GTK 4 + WebKitGTK 6.0） |

> [!NOTE]
> 当前安装包尚未代码签名：**macOS** 首次打开若提示「已损坏」，在终端执行 `xattr -cr /Applications/MarkGo.app`；**Windows** 出现 SmartScreen 时点击「更多信息 → 仍要运行」。

### Docker 部署

直接拉取多架构镜像（`linux/amd64` / `linux/arm64`，已内置 `pandoc-cli`），保存为 `docker-compose.yml` 后运行 `docker compose up -d` 即可：

```yaml
services:
  markgo:
    image: ghcr.io/quietseek/markgo:latest
    container_name: markgo
    ports:
      - "8080:8080"
    environment:
      # 首次启动创建管理员账号，留空则免登录启动
      MARKGO_ADMIN_EMAIL: admin@example.com
      MARKGO_ADMIN_PASSWORD: change-me
      # 建议设为固定随机串（如 openssl rand -hex 32），重启不掉登录态
      MARKGO_SECRET_KEY: replace-with-a-random-secret
      TZ: Asia/Shanghai
    volumes:
      - ./notes:/workspace
      - ./data:/data
    restart: unless-stopped
```

如需从源码自行构建，可克隆仓库后复制 `.env.example` 为 `.env`，再运行 `docker compose up -d --build`。

启动后访问 `http://localhost:8080`，浏览器地址栏可直接安装为 **PWA 独立应用**（手机端支持添加到主屏幕）。

| 环境变量 | 说明 |
| --- | --- |
| `MARKGO_ADMIN_EMAIL` / `MARKGO_ADMIN_PASSWORD` | 首次启动自动创建的管理员邮箱、密码（持久化到 `/data/users.db`；留空则免登启动） |
| `MARKGO_SECRET_KEY` | 加密 API Key、签发登录 Cookie 的密钥种子（建议设为固定随机串，重启不掉登录态） |
| `INSTALL_PANDOC` | 构建参数，默认 `1`（内置 `pandoc-cli` 支持全格式导出）；设为 `0` 构建极简镜像（仅保留 PDF / HTML） |
| `ALPINE_MIRROR` | 构建参数，国内构建可设为 `https://mirrors.aliyun.com` 加速 |

> 默认挂载 `./notes:/workspace`（各知识库平级存放在 `/workspace/default` 等子目录）和 `./data:/data`（保存 `settings.json`、`users.db`、`workspaces.db`、`history.db`）。

---

## 核心功能

### 编辑器
- **所见即所得**：基于 Tiptap 3，支持 `⌘/` 源码模式切换、`/` 命令菜单、选区格式栏、表格、代码块格式化、KaTeX 数学公式、Mermaid 实时图表、YAML 元信息折叠。
- **主题外观**：15 套内置排版主题、Typora 主题导入，支持浅色 / 深色 / 跟随系统；内置多文档标签页、大纲折叠及层级过滤、专注模式、打字机模式、三档页宽、图片浮层放大查看。

### AI 辅助
- **双模式接入**：桌面端通过 ACP 连接本机已登录 Agent，无需 API Key；桌面和 Web 端都支持 OpenAI、DeepSeek、OpenRouter、硅基流动、通义千问、Ollama 等 OpenAI 兼容接口。
- **写作全流程**：话题拟大纲 → 流式撰写全文、选区内联润色 / 改写 / 翻译、自然语言生成 LaTeX 公式和 Mermaid 图表、AI 生图及参考图改图、对话历史按文章持久化关联。
- **差异审阅**：AI 对文档的修改一律以段落级 + 词级 Diff 展示，逐处接受或拒绝，随时可撤销。

### 知识库
- **个人多知识库（Web）**：平级目录隔离多个知识库，支持一键切换、新建、重命名、删除，以及**文件/文件夹连同本地图片、附件跨知识库移动**（独享附件自动搬运，共用附件自动复制并重写相对路径）。
- **全局快速搜索（`Ctrl/⌘ + K`）**：跨全部或当前知识库检索文件名、正文内容，支持键盘导航直达。
- **回收站及云端备份**：删除内容统一移入 `.trash`，Web 端内置回收站弹窗一键还原；支持向 S3 兼容存储、WebDAV、GitHub 自动增量备份。

### 发布导出
- **富文本 / 公众号**：`⌘⇧C` 复制带样式富文本；支持直接发布到微信公众号草稿箱（自动转存压缩正文图片、封面，AI 辅助生成标题、摘要）。
- **多格式导出**：按编辑区样式直接生成 PDF（支持纸张、方向、页边距、一级标题分页）、排版 HTML，以及基于 Pandoc 的 Word、OpenOffice、EPUB、PowerPoint、LaTeX 等格式。

---

## 进阶配置

<details>
<summary><b>桌面端 ACP Agent 登录命令</b></summary>

确保本机已安装 Node.js 并在终端完成对应 Agent 登录后，在「设置 → ACP 集成」点击安装即可：

| Agent | 终端登录命令 |
| --- | --- |
| Claude Code | `claude` 后执行 `/login` |
| Codex | `codex login` |
| Gemini CLI | `gemini` 完成授权 |
| OpenCode | `opencode auth login` |
| Qwen Code | `qwen` 完成授权 |
| GitHub Copilot | `copilot` 后执行 `/login` |
| Goose | `goose configure` |

其他支持 ACP 的 Agent 可通过「＋ 添加自定义 Agent」填写启动命令接入。

</details>

<details>
<summary><b>图床 / 公众号配置</b></summary>

- **PicGo / PicList 图床**：在 PicGo「设置 → 设置 Server」开启 HTTP Server（默认 `127.0.0.1:36677`），在 MarkGo「设置 → 图片处理」中选择「PicGo 图床」并测试上传；也可直接保存在文档同级 `assets` 目录。
- **微信公众号草稿箱**：在「设置 → 发布渠道」填写已认证公众号的 AppID、AppSecret（加密保存），并在公众号后台「基本配置 → IP 白名单」添加本机或服务器出口 IP。

</details>

<details>
<summary><b>开发指南</b></summary>

**环境要求**：Go 1.26+ · Node.js 22+ · Wails 3 CLI（`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`）

```bash
wails3 dev                                    # 桌面端开发模式（热更新）
wails3 task build                             # 构建当前平台桌面可执行文件到 bin/
go run ./cmd/markgo-server                    # 启动独立 Web 服务端
go test ./...                                 # Go 单元测试
cd frontend && npm test && npm run typecheck  # 前端单元测试、类型检查
```

**技术栈**：Wails 3 · Go · SQLite（`modernc.org/sqlite`）· React · TypeScript · Vite · Tiptap 3 · KaTeX · Mermaid · Vitest

**双 Bridge 架构**：前端统一依赖 `window.markgo`（`frontend/src/shared/types.ts`）：
- 桌面端 `frontend/src/bridge/wails.ts` → 调用 Go `Bridge` 服务和 Wails 事件；
- Web 端 `frontend/src/bridge/web.ts` → 调用 `cmd/markgo-server` 的 `/api/rpc/<domain>/<action>`、REST API（`/api/workspaces`、`/api/search`、`/api/trash`、`/api/users`）和 SSE（`/api/events`）。

</details>

<details>
<summary><b>版本发布流程（维护者）</b></summary>

1. 在 [`CHANGELOG.md`](CHANGELOG.md) 添加新版本小节及下载地址；
2. 同步更新 `main.go`、`cmd/markgo-server/server.go`、`build/config.yml`（执行 `wails3 task common:update:build-assets`）、`frontend/package.json` 版本号；
3. 推送标签 `git tag vX.Y.Z && git push --follow-tags`，GitHub Actions 自动完成三平台安装包发布和 GHCR 多架构 Docker 镜像构建。

</details>

---

## 开源许可

欢迎通过 [Issues](https://github.com/quietseek/markgo/issues) 反馈问题或提交 Pull Request。提交前请运行 `go test ./...` 和 `cd frontend && npm test && npm run typecheck`。

本项目基于 [MIT License](LICENSE) 开源。排版主题及公众号兼容处理移植自 [MarkNice](https://github.com/willmove/marknice)，感谢 [LINUX DO](https://linux.do/) 社区支持。
