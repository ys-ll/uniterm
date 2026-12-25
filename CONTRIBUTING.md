# Contributing to uniTerm

Thank you for your interest in contributing to uniTerm! This guide covers how to report issues, suggest features, and submit code changes.

---

## Reporting Bugs

Found a bug? Please open an issue on [GitHub Issues](https://github.com/ys-ll/uniterm/issues). To help us fix it quickly, include:

- uniTerm version (find it in **Settings → About**)
- Operating system and version
- Steps to reproduce the bug
- Expected vs actual behavior
- Screenshots or logs if available

## Suggesting Features

Feature suggestions are also welcome via [GitHub Issues](https://github.com/ys-ll/uniterm/issues). Please search existing issues first to avoid duplicates. Describe the use case and why it would be valuable.

## Setting Up Development Environment

### Prerequisites

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+
- [wails3 CLI](https://wails.io/docs/) v3.1.0 (install with `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`)
- **macOS**: Xcode Command Line Tools
- **Linux**: `libgtk-3-dev` and `libwebkit2gtk-4.1-dev`
- **Windows**: WebView2 runtime (included in Windows 10+)

### Build & Run

```bash
git clone https://github.com/ys-ll/uniterm.git
cd uniTerm
cd frontend && npm install && cd ..
wails3 dev                  # Development mode
wails3 build                # Production build
```

> **Note:** After modifying frontend code, clear the cache and rebuild manually before running `wails3 dev`, otherwise changes may not take effect:
> ```bash
> cd frontend && rm -rf dist node_modules/.vite && npm run build && cd .. && wails3 dev
> ```

## Development Workflow

1. **Fork** the repository
2. Create a new branch from `main`: `git checkout -b feature/your-feature` or `fix/your-bugfix`
3. Make your changes
4. Test locally with `wails3 dev`
5. Commit your changes (see [Commit Guidelines](#commit-guidelines) below)
6. Push and open a pull request to the `main` branch

## Commit Guidelines

- Write commit messages in **English**
- Keep commits focused and atomic
- Use the present tense ("Add feature", not "Added feature")
- Do not include AI attribution or `Co-Authored-By` lines in commits

## Pull Request Guidelines

- PR descriptions are recommended to be **bilingual**: English first, then Chinese, separated by `---`
- Link related issues if applicable
- Ensure the code compiles and passes local testing
- Do not include AI attribution lines in PR descriptions
- `CHANGELOG.md` is maintained by the project maintainers; contributors do not need to edit it

## Code Conventions

### Comments

- Write code comments in English.
- Explain why, not what; keep comments concise and up to date.
- Do not put issue numbers or ticket IDs in code comments or test names. Put that context in the PR description or commit message instead.

### Tests

- One test file per source file: `foo.go` → `foo_test.go`, `foo.ts` / `foo.vue` → `foo.test.ts`, placed next to the source file. Group related cases with `describe` / `it` (or Go subtests) instead of adding extra files such as `foo.a.test.ts` or `foo.b.test.ts`.
- Test the real implementation directly rather than copying production code into the test.
- Tests must be hermetic: mock external dependencies and do not rely on local machine state, external services, or the network.
- New features and bug fixes should include tests.
- Run the relevant tests before submitting:
  - Frontend: `cd frontend && npm test`
  - Backend: `go test ./...`

### Internationalization

- Add every new or changed UI string to `frontend/src/i18n/locales/en.json` and all other locale files in the same PR. Key sets must match `en.json` exactly, values must be non-empty, and `{placeholder}` names must be identical across locales.
- Do not create translation keys for protocol or technology names (for example SSH, RDP, VNC, Telnet); display them as-is.
- `frontend/src/i18n/index.test.ts` checks locale consistency and verifies that literal `t('...')` keys used in source exist in `en.json`.

### Settings Schema

- When adding a key to frontend `DEFAULT_SETTINGS`, add the matching `json` tag to `backend/store/settings_store.go` and map it in `mergeSettings` (`frontend/src/stores/settingsStore.ts`). `frontend/src/types/settings.test.ts` verifies this parity.

## Project Structure

```
uniTerm/
├── main.go                       # Entry point
├── app.go                        # Wails bindings, LLM API proxy, SFTP API
├── backend/
│   ├── session/                  # SSH/SFTP/database session management
│   ├── database/                 # SQL execution, schema introspection, DSN builders
│   ├── store/                    # Persistent config (connections, AI, settings)
│   └── log/                      # File-based logging
├── frontend/
│   └── src/
│       ├── components/           # Vue components
│       ├── composables/          # Terminal composables
│       ├── stores/               # Pinia stores
│       ├── services/             # AI agent loop, LLM client
│       ├── i18n/                 # Translations
│       └── types/                # TypeScript type definitions
└── wails.json
```

| Layer | Technology |
|-------|-----------|
| Desktop Framework | Wails v3 |
| Backend | Go |
| Frontend | Vue 3 + Pinia + Element Plus |
| Terminal | xterm.js |
| AI Protocol | Anthropic Messages API / OpenAI Chat Completions API |

## Questions?

Feel free to ask in [GitHub Issues](https://github.com/ys-ll/uniterm/issues) or start a discussion in [GitHub Discussions](https://github.com/ys-ll/uniterm/discussions).

Thanks again for contributing! ❤️

---

# 参与贡献 uniTerm

感谢你对 uniTerm 的关注！本文档介绍如何报告问题、建议功能和提交代码。

---

## 报告 Bug

发现 Bug 请在 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提交 issue。为帮助我们快速定位问题，请包含以下信息：

- uniTerm 版本（在 **设置 → 关于** 中查看）
- 操作系统及版本
- 复现步骤
- 预期行为与实际行为
- 如有截图或日志请一并附上

## 建议功能

功能建议也请通过 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提交。提交前请先搜索是否已有类似建议，避免重复。请描述使用场景以及为什么这个功能有价值。

## 搭建开发环境

### 环境要求

- [Go](https://go.dev/dl/) 1.26+
- [Node.js](https://nodejs.org/) 20+
- [wails3 CLI](https://wails.io/docs/) v3.1.0（安装：`go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`）
- **macOS**：Xcode Command Line Tools
- **Linux**：`libgtk-3-dev` 和 `libwebkit2gtk-4.1-dev`
- **Windows**：WebView2 运行时（Windows 10+ 已内置）

### 构建与运行

```bash
git clone https://github.com/ys-ll/uniterm.git
cd uniTerm
cd frontend && npm install && cd ..
wails3 dev                  # 开发模式
wails3 build                # 生产构建
```

> **注意：** 修改前端代码后，必须先清理缓存并手动构建再启动 `wails3 dev`，否则修改可能不生效：
> ```bash
> cd frontend && rm -rf dist node_modules/.vite && npm run build && cd .. && wails3 dev
> ```

## 开发流程

1. **Fork** 本仓库
2. 从 `main` 分支创建新分支：`git checkout -b feature/your-feature` 或 `fix/your-bugfix`
3. 进行修改
4. 使用 `wails3 dev` 本地测试
5. 提交代码（见下方[提交规范](#提交规范)）
6. 推送并创建 Pull Request 到 `main` 分支

## 提交规范

- 提交信息使用 **英文**
- 保持每次提交聚焦且原子化
- 使用现在时态（"Add feature" 而非 "Added feature"）
- 提交信息中不要包含 AI 署名或 `Co-Authored-By` 行

## PR 规范

- PR 描述建议使用 **英文 + 中文双语**：先写英文，后写中文，中间用 `---` 分隔
- 如有相关 issue 请注明链接
- 确保代码可编译通过并经过本地测试
- PR 描述中不要包含 AI 署名行
- `CHANGELOG.md` 由项目维护者维护，贡献者无需修改

## 代码规范

### 注释

- 代码注释使用英文。
- 注释说明"为什么"而不是"做了什么"，并保持简洁、与代码同步。
- 代码注释和测试名称中不要写 issue 编号或任务编号，相关背景写在 PR 描述或提交信息中即可。

### 测试

- 一个源文件对应一个测试文件：`foo.go` → `foo_test.go`，`foo.ts` / `foo.vue` → `foo.test.ts`，且与源文件放在同一目录。相关用例用 `describe` / `it`（或 Go 子测试）分组，不要新增 `foo.a.test.ts`、`foo.b.test.ts` 之类拆分的测试文件。
- 直接测试真实实现，不要把生产代码复制到测试里。
- 测试要保持自包含：mock 外部依赖，不依赖本机状态、外部服务或网络。
- 新功能和 Bug 修复应包含对应测试。
- 提交前运行相关测试：
  - 前端：`cd frontend && npm test`
  - 后端：`go test ./...`

### 国际化

- 新增或修改的界面文案必须在同一个 PR 中同步更新 `frontend/src/i18n/locales/en.json` 及所有其他语言文件。各语言的 key 集合必须与 `en.json` 完全一致，值不能为空，`{placeholder}` 占位符名称在各语言间必须一致。
- 协议或技术名词（如 SSH、RDP、VNC、Telnet）不要新增翻译项，直接按原文显示。
- `frontend/src/i18n/index.test.ts` 会校验语言文件一致性，以及源码中字面量 `t('...')` key 是否都存在于 `en.json`。

### 设置项 Schema

- 在 frontend 的 `DEFAULT_SETTINGS` 中新增 key 时，需要同步在 `backend/store/settings_store.go` 中添加对应的 `json` tag，并在 `mergeSettings`（`frontend/src/stores/settingsStore.ts`）中映射。`frontend/src/types/settings.test.ts` 会校验两边的一致性。

## 项目结构

```
uniTerm/
├── main.go                       # 入口文件
├── app.go                        # Wails 绑定、LLM API 代理、SFTP API
├── backend/
│   ├── session/                  # SSH/SFTP/数据库 会话管理
│   ├── database/                 # SQL 执行、表结构查询、DSN 构建
│   ├── store/                    # 持久化配置（连接、AI、设置）
│   └── log/                      # 文件日志
├── frontend/
│   └── src/
│       ├── components/           # Vue 组件
│       ├── composables/          # 终端组合式函数
│       ├── stores/               # Pinia 状态管理
│       ├── services/             # AI 代理循环、LLM 客户端
│       ├── i18n/                 # 国际化翻译
│       └── types/                # TypeScript 类型定义
└── wails.json
```

| 层级 | 技术 |
|------|------|
| 桌面框架 | Wails v3 |
| 后端 | Go |
| 前端 | Vue 3 + Pinia + Element Plus |
| 终端引擎 | xterm.js |
| AI 协议 | Anthropic Messages API / OpenAI Chat Completions API |

## 有问题？

如有疑问，欢迎在 [GitHub Issues](https://github.com/ys-ll/uniterm/issues) 提问或在 [GitHub Discussions](https://github.com/ys-ll/uniterm/discussions) 发起讨论。

再次感谢你的贡献！❤️
