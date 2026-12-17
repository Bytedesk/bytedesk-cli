# bytedesk-cli

[bytedesk](https://github.com/Bytedesk/bytedesk) 客服平台的命令行工具——**优先为 AI Agent 设计**，其次才是人工使用。

- Go + Cobra 编译的单一静态二进制，无运行时依赖
- JSON 进、JSON 出：stdout 输出 `{ok, data, meta}`，stderr 输出类型化错误
- 每个命令都声明 **SafetySpec**；高风险操作在用 `--yes` 确认前以退出码 `10` 结束
- 密钥绝不进入 argv 或磁盘：使用 OS keychain，或显式的 stdin/env 注入
- `bytedesk schema` 无需网络请求即可自省所有命令
- 内嵌 **Agent Skills**，一条命令即可安装

[English](./README.md)

## 安装

### 从源码

```bash
git clone https://github.com/Bytedesk/bytedesk-cli
cd bytedesk-cli
make build            # -> ./bytedesk
sudo mv bytedesk /usr/local/bin/
```

### 安装脚本（发布构建）

```bash
curl -fsSL https://raw.githubusercontent.com/Bytedesk/bytedesk-cli/main/scripts/install.sh | sh
```

Linux / macOS / Windows（amd64、arm64）的预编译二进制由 GoReleaser 随每个 tag 发布。

## 功能

每条命令都带一份 **SafetySpec**；最后一列告诉你误跑一次的代价。**read** 不改任何东西；**write** 会改状态但可逆或幂等；**confirm** 是破坏性或大范围操作，不带 `--yes` 时退出码为 `10`。

| 模块 | 能力 | 安全级别 |
| --- | --- | --- |
| 🔐 auth | 导入 access token（经服务端验证）或走 stdin 的密码登录；离线状态查询、`--check` 向服务端验证；登出时服务端撤销 | — |
| 👤 org | 列出用户的组织；切换当前组织；退出组织 | read · switch **confirm** · leave **confirm** |
| 💬 thread | 列出当前用户或整个组织的会话，按状态 / 负责人筛选；查看单个；列出专题会话；星标、静音、置顶、隐藏 | read · star / mute / pin / hide **write** |
| ✉️ message | 列出某个会话或专题的消息；查看单条；未读总数。_刻意不提供发送_ | read |
| 🎫 ticket | 以用户 / 组织 / 工作台三个视图列出工单，按状态、优先级、负责人、报告人、工作组筛选；按 uid 或其会话查看；状态统计；**发现**服务端当前提供的工作流动作；活动历史；评论；按发现的 key 执行动作；经工作流关单（绝不伪造状态） | read · action **confirm** · close **confirm** |
| 📚 kbase | 列出、查看知识库；用完整 JSON 创建；读-合并-写更新字段（未改动的字段得以保留）；删除 | read · create / update **write** · delete **confirm** |
| ❓ faq | 列出（可限定到某个知识库）、查看、创建、更新、删除 | read · create / update **write** · delete **confirm** |
| 🤖 robot | 列出、查看 AI 机器人；创建、更新、删除；设置系统提示词、模型或挂载的知识库 | read · prompt / model / kb **write** · delete **confirm** |
| 🧑 visitor | 列出访客；按内部 uid 或 组织 + 访客 uid 查看；设置备注；替换标签列表 | read · note / tags **write** |
| 🧑‍💻 agent | 列出组织内每个坐席的当前状态 | read |
| 📥 queue | 列出排队；查看单个；当前坐席的排队统计；此刻谁在排队；把所有未回复会话标记为已回复 | read · unreplied **confirm** |
| 🏢 workgroup | 列出工作组 | read |
| 🔌 api | 用 `--params` / `--data` 调用配置服务器上的任意 REST 端点；GET 只读，其余方法一律门禁 | GET read · 其他 **confirm** |
| 🧭 schema | 不发网络请求即可自省每条已声明命令——flag、端点、权限与 SafetySpec | — |
| 🧩 skill | 把内嵌的 Agent Skills（shared + 每个域一个）安装到你的 agent 的 skills 目录 | — |
| ⚙️ profile / config | 多个 服务器 × 账号 的 profile；仅存非敏感的本地设置 | — |
| 🐚 completion | bash、zsh、fish、powershell | — |

按设计不在本版本中：`message send`（唯一端点是内部透传）、`ticket update`（全量替换且字段集很宽）、`agent status set`（状态枚举未从服务端核实）、PAT 登录、SSE 流式。

## 快速开始

```bash
# 1. 通过导入 access token 登录（从浏览器会话中复制）。
#    token 从 stdin 读取并存入 OS keychain。
echo "$TOKEN" | bytedesk auth login --server https://your-bytedesk.example --access-token-stdin

# 2. 查看状态（默认离线；--check 会向服务端验证）。
bytedesk auth status --check

# 3. 查看并切换组织。
bytedesk org list
bytedesk org switch --org <uid> --yes      # user_required → 不带 --yes 时退出码为 10

# 4. 直接调用任意 REST 端点。
bytedesk api GET /api/v1/thread/query --params '{"pageNumber":0,"pageSize":10}'

# 5. 为你的 Agent 安装 Skills。
bytedesk skill install --agent claude
```

密码登录（`--username <u> --password-stdin`）可用，但仅在服务端关闭验证码时有效。导入 token 是最可靠的路径。

## 输出契约

**成功**（stdout，退出码 0）：

```json
{ "ok": true, "data": { "uid": "..." }, "meta": { "count": 1 } }
```

**失败**（stderr，非零退出码）：

```json
{ "ok": false, "error": { "type": "authorization", "subtype": "permission_denied", "code": 403, "message": "...", "hint": "run `bytedesk auth status` to check login", "param": "uid" } }
```

以 `ok == true` 判断。成功信封**刻意不含 `code` 字段**，消费者不会把后端的 `code:200` 误判为错误。`error.type` 和 `error.subtype` 是稳定的；`error.message` 不是。

### 退出码

| 码 | 含义 |
| --- | --- |
| 0 | 成功 |
| 1 | 后端 / API 错误 |
| 2 | 参数无效 |
| 3 | 未登录、无权限或未配置 |
| 4 | 网络 |
| 5 | 内部错误 |
| 6 | 安全策略（不安全 URL、非配置服务器、重定向被拦） |
| **10** | **需要确认** — 不是错误；见下文 |

### 确认门禁

删除、关闭、切换组织，或通过 `bytedesk api` 调用非 GET 端点的命令都是 `user_required`。不带 `--yes` 时退出码为 `10`：

```json
{ "ok": false, "error": { "type": "confirmation", "subtype": "confirmation_required", "risk": "high", "action": "org leave abc123", "message": "...", "hint": "..." } }
```

Agent：向用户展示 `action` 和 `risk`，取得明确同意后，用 `--yes` 重新执行**同一条**命令。绝不自行添加 `--yes`。

完整分类见 [errs/ERROR_CONTRACT.md](./errs/ERROR_CONTRACT.md)。

## 命令

| 命令 | 作用 |
| --- | --- |
| `auth login` | 导入 token 或密码登录（仅 stdin） |
| `auth status [--check]` | 本地登录状态；`--check` 向服务端验证 |
| `auth logout` | 服务端撤销，然后清除 keychain |
| `profile add/use/list/remove` | 服务器 × 账号的 profile（非敏感） |
| `config init/set/get/list` | 本地设置；密钥从不存放在此 |
| `org list` / `org switch` / `org leave` | 组织 |
| `api <METHOD> <path>` | 原始 REST 调用，固定到 profile 服务器 |
| `schema [command]` | 自省已声明的命令、flag 与安全规格 |
| `skill install/list` | 安装内嵌的 Agent Skills |
| `completion bash\|zsh\|fish\|powershell` | Shell 补全 |

### 全局 flag

`--format json|pretty|table|ndjson|csv` · `--jq <expr>` · `--profile <name>` ·
`--dry-run` · `--page-all` · `--page-limit N` · `--page-delay ms` ·
`--allow-insecure-loopback` · `--yes`

全局 flag 放在域命令**之前**：`bytedesk --format table schema`。

## 安全模型

- **密钥**：`--access-token-stdin` / `--password-stdin` 从 stdin 读取（TTY 下关闭回显），或使用 `$BYTEDESK_ACCESS_TOKEN`。存入 OS keychain。绝不写入 `config.json`、绝不记录日志、绝不打印。
- **Host 固定**：Bearer token 只会发往当前 profile 的服务器。`api` 拒绝绝对 URL 和 `//host`；跨 host 重定向在发出第二个请求前即被拒绝。除 loopback 配合 `--allow-insecure-loopback` 外，必须使用 `https://`。
- **不盲目重试**：只有 GET/HEAD 在瞬时失败时重试；POST/PUT/PATCH/DELETE 从不重试。
- **门禁是 UX，不是授权**：部分后端端点没有生效的 `@PreAuthorize`。在 CLI 中确认并不代表服务端允许该操作。

## Agent Skills

```bash
bytedesk skill list                 # 内嵌的 skills
bytedesk skill install              # 所有已存在的 agent 目录
bytedesk skill install --agent claude
```

Skills 安装到 `~/.claude/skills`、`~/.codex/skills`、`~/.cursor/skills` 或 `~/.agents/skills`。`bytedesk-shared` 承载输出契约、退出码 10 门禁和 host 规则；每个域 skill 都会写明 `CRITICAL: read bytedesk-shared first`。

## 环境变量

| 变量 | 用途 |
| --- | --- |
| `BYTEDESK_CLI_CONFIG_DIR` | 覆盖配置目录（测试、CI） |
| `BYTEDESK_ACCESS_TOKEN` | CI / 无头环境下的显式 token 来源 |
| `BYTEDESK_SERVER` | 未配置 profile 时的服务器 URL |

## 开发

```bash
make build           # 构建 ./bytedesk
make test            # go test -race ./...
make lint            # golangci-lint
make quality-gate    # fmt + vet + test
```

需要 Go（见 `go.mod`）。添加命令前请阅读 [AGENTS.md](./AGENTS.md)——它说明了 SafetySpec、门禁和输出规则。

## 状态

**P0（基础设施）** 已实现：auth、profile、config、org、原始 API、schema、skills、补全、输出/错误契约以及安全护栏。thread / message / ticket / kbase / visitor / agent / queue / robot 的域命令按规划逐步加入；在此之前 `bytedesk api` 可以覆盖任意端点。

按设计不在首发范围：`message send`（后端端点是内部透传）、PAT 登录、SSE 流式。

## 许可证

AGPL-3.0 — 见 [LICENSE](./LICENSE)。
