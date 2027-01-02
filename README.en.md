<h1 align="center">MarkGo</h1>

<p align="center"><b>A small and beautiful desktop / self-hosted Markdown workspace</b><br>WYSIWYG layout, reviewable AI writing, multi-workspace notes, one-click publishing — native app or Docker / PWA</p>

<div align="center">
  <a href="https://github.com/quietseek/markgo/actions/workflows/build.yml"><img alt="Build" src="https://github.com/quietseek/markgo/actions/workflows/build.yml/badge.svg"></a>
  <a href="https://github.com/quietseek/markgo/actions/workflows/docker.yml"><img alt="Docker" src="https://github.com/quietseek/markgo/actions/workflows/docker.yml/badge.svg"></a>
  <a href="https://github.com/quietseek/markgo/releases"><img alt="Release" src="https://img.shields.io/github/v/release/quietseek/markgo"></a>
  <a href="LICENSE"><img alt="License: MIT" src="https://img.shields.io/badge/license-MIT-blue"></a>
  <img alt="Go" src="https://img.shields.io/github/go-mod/go-version/quietseek/markgo">
  <img alt="Platforms" src="https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux%20%7C%20Docker-lightgrey">
</div>

<p align="center">
  🌐 <a href="https://quietseek.github.io/markgo/">Website</a> ·
  ⬇️ <a href="#desktop-app">Download Desktop</a> ·
  🐳 <a href="#docker-deployment">Docker Deployment</a> ·
  ✨ <a href="#features">Features</a> ·
  🇨🇳 <a href="./README.md">简体中文</a> | 🇺🇸 <a href="./README.en.md">English</a>
</p>

<img width="1280" height="763" alt="MarkGo workspace" src="https://github.com/user-attachments/assets/f4e34506-5380-4919-9b8d-2ca83fad6066" />

> [!NOTE]
> MarkGo's UI is currently in Simplified Chinese.

---

## Highlights

- **WYSIWYG Layout**: 15 built-in themes applied across the entire app shell, plus imported Typora themes — what you write is what you publish.
- **Reviewable AI Writing**: Reuse local ACP agents (Claude Code, Codex, Gemini CLI, etc.) on desktop, or connect OpenAI-compatible HTTP models on both desktop and web. Every edit goes through paragraph- and word-level diff review before applying.
- **One-Click Publishing**: Copy styled rich text or publish directly to WeChat Official Account drafts (math → SVG, Mermaid → images); export styled PDF, HTML, and Pandoc formats (DOCX / EPUB / PPTX / LaTeX).
- **Plain Markdown, Owned by You**: Standard `.md` files with personal multi-workspace folders, cross-workspace move with local attachments, trash recovery, and incremental backups to S3 / WebDAV / GitHub.
- **Desktop / Self-Hosted Dual Mode**: Compact native installers (~12–23 MB via Wails 3) or a single `docker compose` stack with installable PWA and mobile drawer layout.

---

## Getting Started

### Desktop App

Download the installer from [Releases](https://github.com/quietseek/markgo/releases) (supports one-click in-app updates):

| Platform | Package | Requirements |
| --- | --- | --- |
| macOS (Apple Silicon & Intel) | `MarkGo-<version>-mac-universal.dmg` | macOS 11+ |
| Windows | `MarkGo-<version>-win-x64-setup.exe` | Windows 10/11 (auto-installs WebView2 if missing) |
| Linux | `MarkGo-<version>-linux-amd64.deb` | Ubuntu 24.04+ / Debian 13+ (GTK 4 + WebKitGTK 6.0) |

> [!NOTE]
> Installers are not yet code-signed: on **macOS**, run `xattr -cr /Applications/MarkGo.app` if Gatekeeper reports the app as damaged; on **Windows**, choose "More info → Run anyway" if SmartScreen appears.

### Docker Deployment

Pull the prebuilt multi-arch image (`linux/amd64` / `linux/arm64`, with `pandoc-cli` included), save the following as `docker-compose.yml`, and run `docker compose up -d`:

```yaml
services:
  markgo:
    image: ghcr.io/quietseek/markgo:latest
    container_name: markgo
    ports:
      - "8080:8080"
    environment:
      # Initial admin account on first boot; leave empty for no-login mode
      MARKGO_ADMIN_EMAIL: admin@example.com
      MARKGO_ADMIN_PASSWORD: change-me
      # Set a fixed random string (e.g. openssl rand -hex 32) to keep sessions across restarts
      MARKGO_SECRET_KEY: replace-with-a-random-secret
      TZ: Asia/Shanghai
    volumes:
      - ./notes:/workspace
      - ./data:/data
    restart: unless-stopped
```

To build from source instead, clone the repo, copy `.env.example` to `.env`, and run `docker compose up -d --build`.

Open `http://localhost:8080` and install it as a standalone **PWA** from your browser address bar (or "Add to Home Screen" on mobile).

| Variable | Description |
| --- | --- |
| `MARKGO_ADMIN_EMAIL` / `MARKGO_ADMIN_PASSWORD` | Initial admin email and password (persisted in `/data/users.db`; leave empty for no-login mode) |
| `MARKGO_SECRET_KEY` | Secret seed for encrypting API keys and signing session cookies (set a fixed random string to keep sessions across restarts) |
| `INSTALL_PANDOC` | Build arg, `1` by default (`pandoc-cli` for DOCX/EPUB/PPTX); set `0` for a minimal PDF/HTML-only image |
| `ALPINE_MIRROR` | Optional build arg to mirror Alpine packages during Docker builds |

> By default `./notes` is mounted to `/workspace` (flat sibling workspaces under `/workspace/default`, etc.) and `./data` to `/data` (`settings.json`, `users.db`, `workspaces.db`, `history.db`).

---

## Features

### Editor
- **Tiptap 3 WYSIWYG**: Instant Markdown source toggle (`⌘/`), `/` slash commands, selection formatting bar, tables, code block formatting, KaTeX math, live Mermaid diagrams, and collapsible YAML front matter.
- **Themes**: 15 built-in themes, Typora theme import, light/dark/system appearance, document tabs, collapsible/filterable outline, focus and typewriter modes, image lightbox zoom/pan, and Typora-compatible shortcuts.

### AI Assistant
- **ACP + OpenAI-Compatible Models**: Connect local ACP CLI agents on desktop without an API key, or use OpenAI, DeepSeek, OpenRouter, SiliconFlow, Qwen, Ollama, etc. on both desktop and web.
- **End-to-End Writing**: Topic → outline → streamed full draft, inline rewrite/polish/translation, natural-language LaTeX and Mermaid generation, AI image generation, and per-document conversation history.
- **Safe Diff Review**: All agent edits appear as interactive diffs you can accept or reject hunk by hunk and undo anytime.

### Workspaces
- **Personal Multi-Workspace (Web)**: Flat sibling directories under `/workspace/`, sidebar switching/creation/renaming/deletion, and **cross-workspace move of notes/folders with local attachments** (unique assets move, shared assets copy, relative links rewrite automatically).
- **Global Quick Search (`Ctrl/⌘ + K`)**: Search filenames and full text across all workspaces or the active one, with keyboard navigation and recent notes.
- **Trash / Cloud Backup**: Deleted items go safely to `.trash` with one-click restore in the web trash dialog; incremental backups to S3-compatible storage, WebDAV, and GitHub.

### Publishing
- **Rich Text / WeChat**: Copy styled rich text (`⌘⇧C`) or publish directly to WeChat Official Account drafts with automatic image upload/compression and AI title/digest suggestions.
- **Multi-Format Export**: Styled PDF (paper size, orientation, margins, H1 page breaks), styled HTML, plus DOCX, ODT, EPUB, PPTX, LaTeX, etc. via Pandoc.

---

## Advanced Configuration

<details>
<summary><b>Desktop ACP Agent Sign-in Commands</b></summary>

Install Node.js, sign in to your preferred agent in a terminal, then install/connect it under Settings → ACP Integrations:

| Agent | Terminal Sign-in |
| --- | --- |
| Claude Code | Run `claude`, then `/login` |
| Codex | `codex login` |
| Gemini CLI | `gemini` |
| OpenCode | `opencode auth login` |
| Qwen Code | `qwen` |
| GitHub Copilot | Run `copilot`, then `/login` |
| Goose | `goose configure` |

</details>

<details>
<summary><b>PicGo / WeChat Setup</b></summary>

- **PicGo / PicList**: Enable the built-in HTTP Server (`127.0.0.1:36677`) in PicGo, then select PicGo in MarkGo image settings (or keep images locally in `assets/`).
- **WeChat Drafts**: Configure your verified Official Account AppID and AppSecret (stored encrypted) and add your machine/server egress IP to the WeChat IP allowlist.

</details>

<details>
<summary><b>Development</b></summary>

**Requirements**: Go 1.26+ · Node.js 22+ · Wails 3 CLI (`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.0.0`)

```bash
wails3 dev                                    # Desktop dev mode
wails3 task build                             # Build desktop binary to bin/
go run ./cmd/markgo-server                    # Run standalone web server
go test ./...                                 # Go unit tests
cd frontend && npm test && npm run typecheck  # Frontend tests and typecheck
```

**Dual-Bridge Architecture**: The React UI talks exclusively to `window.markgo` (`frontend/src/shared/types.ts`):
- **Desktop** (`frontend/src/bridge/wails.ts`) → Wails runtime `Bridge` methods and events;
- **Web** (`frontend/src/bridge/web.ts`) → `cmd/markgo-server` via `/api/rpc/<domain>/<action>`, REST endpoints (`/api/workspaces`, `/api/search`, `/api/trash`, `/api/users`), and SSE (`/api/events`).

</details>

---

## License

Issues and Pull Requests are welcome. Please run `go test ./...` and `cd frontend && npm test && npm run typecheck` before submitting.

Licensed under the [MIT License](LICENSE). Layout themes and WeChat formatting compatibility are adapted from [MarkNice](https://github.com/willmove/marknice). Thanks to the [LINUX DO](https://linux.do/) community.
