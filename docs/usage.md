# bupt 使用手册

本手册按「平台功能 → 日常基本操作 → 完整操作流程 → 进阶部署与参考」组织。第一次安装请先看[安装与登录指南](guide/getting-started/install.md)。

---

## 1. 算力平台有哪些功能

北邮「人人有算力」平台主要包含三大常用业务，以及按账号权限开放的扩展模块：

| 模块              | 能做什么                                                      | 计费方式                 | TUI 入口                         | 命令行入口                                          |
| --------------- | --------------------------------------------------------- | -------------------- | ------------------------------ | ---------------------------------------------- |
| **大模型 API**      | 管理 API 密钥（`Space` 勾选、`Enter` 确认）、在「接入代码」复制 Base URL / 认证 Header / 环境变量命令与 Python / curl 示例、查模型与单价、流式对话及向量/重排直调     | 按输入/输出 Token 从模型积分扣减 | `1` 大模型 API（`←/→` 切页签）                         | `bupt api ...`                                 |
| **算力服务器**     | 查学校实时算力池与排队、查机型报价与配额、按档位选规格新建服务器、SSH / `tmux` / VS Code 连接、端口转发、跑后台任务 | 从分配算力到释放预留按日价计费      | `2` 算力服务器（`←/→` 切页签）          | `bupt compute ...`、`ssh`、`forward`        |
| **存储资源**     | 云端网盘（独立持久共享、开卡自动挂载）、服务器直传（SSH）、公共数据集、存储配额 | 块存储详单不扣个人积分      | `3` 存储资源（`←/→` 切页签）          | `bupt cp`、`bupt compute storage`、`dataset`        |
| **账单与账户**       | 区分查看大模型 API 积分与算力服务器积分、查大模型明细与服务器账单、查看平台公告与服务协议、管理登录态                  | 只读，不扣费               | `4` 账单 / `5` 账户管理                | `bupt usage`、`status`、`account`                |
| **扩展模块**（按授权可见） | 平台审批申请、集群调度（HPC）、远程算力租用、项目成员、管理员入口                        | 视具体模块而定              | `2` 算力服务器 → 配额与配置 → 更多算力服务（或 `Ctrl+K`） | `compute scheduler`、`project`、`remote`、`admin` |

---

## 2. 日常基本操作

### 初始化、登录与查状态

```sh
bupt init             # 初始化并启动本机控制器（首次运行一次即可）
bupt login            # 扫码登录（校外会依次提示 WebVPN 与统一身份认证）
bupt status           # 查看当前账号、登录状态与实例概览（--cached 离线查看）
bupt usage --days 7   # 查看近 7 天模型余额、调用扣费与 GPU 账单
```

- 统一身份认证习惯用学工号和密码时，可改用 `bupt login --sso-password`。
- 其他终端登录或退出后，已打开的工作台会自动同步同一控制器的会话状态。

### 终端工作台（`bupt tui`）

直接运行 `bupt tui`（或 `bupt tui api` / `bupt tui compute` 直达对应模块），用 `bupt tui --cached` 可离线浏览上次快照。

```text
顶部常驻板块（任意非输入页按 1–5 切换，在子页再按当前数字回首页；1–4 内用 ←/→ 或 Tab 切第二层）
├─ 1 大模型 API   API 密钥 · 接入代码 · 模型与价格 · 对话调试 · 排行榜
├─ 2 算力服务器   我的服务器 · 算力池 · 机型与报价 · 后台任务 · 配额与配置
├─ 3 存储资源     云端网盘 · 服务器直传 · 公共数据集 · 存储配额
├─ 4 账单         总览 · 大模型明细 · 服务器账单
└─ 5 账户管理     账号与登录、平台与组织（项目/公告/通知/协议/开放情况）、界面与状态栏、帮助与反馈
```

**常用快捷键（核心 5 键即可走通全部流程）**

| 按键 | 作用 |
| --- | --- |
| `1`–`5` / `Ctrl+K` | 切换顶层板块（子页再按当前数字回根页）/ 全局搜索模糊直达 |
| `←` / `→`（或 `Tab` / 鼠标点击） | 切换第二层页签（兼容 `[` / `]`） |
| `↑` / `↓`、`Enter` | 在可操作项间移动与执行/确认（灰字无箭头为只读信息，带 `▸/▶/＋/✕` 为可点操作） |
| `/`、`n`、`r`、`?` | 本页筛选、新建（服务器/密钥）、刷新、查看本页帮助 |
| `Esc` / `q` | 退一步（先清筛选/取消输入，再退页）/ 退出（有未提交内容时会二次确认） |

**服务器详情页单键动作**：`s` 连接 SSH（未就绪时自动准备并连接）、`c` 更多连接方式（`tmux` 防断线 / VS Code Remote-SSH 一键配置 / 学校终端 / SFTP）、`f` 转发端口到本机、`u` 上传本地文件、`t` 提交后台任务、`x` 停机并释放（已停机占卡时为释放算力）、`l` 运行历史与日志、`b` 本机账单；回收站中的服务器可直接选「调整规格」改配后再「恢复服务器」，在工作台执行永久删除只需输入实例 ID 后 4 位确认。

**对话台快捷键**（`1 大模型 API → ←/→ 切到「对话调试」→ 开始多轮流式对话`）：直接打字 `Enter` 流式发送（无密钥时直接引导创建或选择），`Ctrl+J`/`Alt+Enter` 换行，`Esc` 切到浏览态后可按 `m` 换模型、`t` 换任务（向量/相似度/重排直调）、`k` 换密钥、`g` 接入代码、`c` 新对话、`u` 核查用量、`y` 复制末条回复、`s` 另存对话。对话正文仅存内存，不落盘。

---

## 3. 完整操作流程

### 流程 A：使用大模型 API（查模型 → 建 Key → 调试/接入 → 查账）

**第 1 步：查看模型与单价**

```sh
bupt api model                  # 列出全部可见模型、能力、上下文和输入/输出单价
bupt api model show MODEL_ID    # 查看单个模型详情和采样健康状态
```

**第 2 步：创建并导出 API Key**

```sh
bupt api key create research --model MODEL_ID        # 创建限定模型范围的 Key
bupt api key                                         # 查看 Key ID、状态、允许模型和保管状态
bupt api key export KEY_ID --file ./research.key     # 导出完整 Key 到 0600 新文件（--file - 接管道）
bupt api key disable KEY_ID                          # 停用 Key（恢复用 enable）
bupt api key delete KEY_ID --confirm KEY_ID          # 永久删除 Key
```

> 学校只在创建时返回一次完整 Key，控制器会按账号加密保管。在 TUI「1 大模型 API → API 密钥」点进任意本机保管的密钥，可直接按 `c`（或点**「复制 API 密钥」**）一键复制到剪贴板，也可点**「查看完整密钥」**临时弹窗查看；若 Key 是在网页端创建的，控制器仍可查看与启停，但无法复制或导出完整值。

**第 3 步：生成接入代码或命令行试问**

```sh
# 仅生成调用代码（不扣费，支持 python / curl / json / bupt）
bupt api model example bge-m3 --text '今天去图书馆' --format python

# 先用 --dry-run 预览请求，确认后再发送（均按学校用量计费）
bupt api model invoke MODEL_ID --key KEY_ID --text '请用一句话解释向量检索。' --dry-run
bupt api model invoke MODEL_ID --key KEY_ID --text '请用一句话解释向量检索。'

# 向量（传多个 --text；恰好两段时附带余弦相似度）与重排
bupt api model invoke bge-m3 --key KEY_ID --text '怎样借书？' --text 'How can I borrow a book?'
bupt api model invoke jina-reranker-m0 --key KEY_ID --query '去哪借书？' --document '食堂供应早餐。' --document '图书馆提供借阅服务。'
```

- 在 TUI「1 大模型 API → 接入代码」（快捷键 `g`）可选择模型和密钥，直接复制 Base URL、认证 Header、环境变量设置命令，以及已自动嵌入导出命令的 Python（仅用标准库）或 curl 示例，也可按 `s` 保存为新文件。
- 若调用超时返回 `MODEL_RESULT_UNKNOWN`，先运行 `bupt api usage` 核对是否已扣费；确认重发时带上错误给出的 `--resend-after REQUEST_ID`。

**第 4 步：查余额与用量**

```sh
bupt api usage --days 30             # 余额、调用次数、Token 趋势与按模型分布
bupt api usage --field balance       # 仅输出余额数值（适合脚本）
```

> 门户查询 1 分钟内会复用同账号快照；加 `--refresh` 强制刷新，加 `--cached` 离线查看。

---

### 流程 B：租用 GPU 跑一次完整实验（查配额 → 开卡 → 开发 → 作业 → 释放）

**第 1 步：查算力池、配额与可选模板**

```sh
bupt compute pools                           # 查看学校实时算力池负载、空闲卡与排队情况
bupt compute quota                           # 查看个人算力与存储配额
bupt compute catalog                         # 查看资源池与模板列表
bupt compute catalog show SPEC_ID --json     # 查看模板可选的 CPU/GPU/内存/磁盘范围
bupt compute catalog estimate --spec SPEC_ID # 在不分配资源的前提下估算学校日价
```

**第 2 步：先核价，再创建并等待实例就绪**

```sh
# 1. 先预览规格、日价、截止时间和清理策略
bupt compute instance create lab --spec SPEC_ID --max-runtime 2h --dry-run --json

# 2. 确认接受日价 RATE（积分/天）后提交创建
bupt compute instance create lab --spec SPEC_ID --max-runtime 2h --max-points-per-day RATE

# 3. 等待实例启动并通过实际 SSH 验证
bupt compute instance wait lab
```

- 终端交互创建时会自动展示估价和到期策略并询问确认，未填 `--max-runtime` 时会提示输入。
- 需要先占预留而不立即启动时可加 `--allocate-only`，后续运行 `bupt compute instance start lab` 启动。
- 提交后会返回操作 ID；终端关闭或等待超时后，用 `bupt compute instance wait --operation 操作ID` 续等，不会重复开卡。

> **保存常用配置为预设**（之后创建不用反复填 `--spec` 和资源参数）：
> ```sh
> bupt compute preset set small --spec '模板名称@版本' --max-runtime 2h   # 或 --from INSTANCE_ID 复制已有实例
> bupt compute preset use small
> bupt compute instance create lab2
> ```
> 加 `--project` 可写入项目 `.bupt.toml`；显式传 `--spec` 时不会套用另一模板的默认预设。

**第 3 步：连接实例、配 VS Code 与转发端口**

```sh
bupt ssh lab                                       # 进入交互终端
bupt ssh lab --session work --reconnect            # 连接或恢复实例上的 tmux 长会话（断线可重连）
bupt exec lab -- nvidia-smi                        # 执行单条远端命令并保留退出码
bupt ssh-config install lab --alias bupt-lab       # 写入 OpenSSH 配置，之后可用 ssh bupt-lab 或 VS Code Remote-SSH
bupt forward lab 8888 --local 127.0.0.1:18888      # 安全转发 Jupyter / TensorBoard 端口到本机回环地址
```

> 多节点实例请加 `--node NODE_ID`。若首次连接提示缺少实例终端密码，运行 `bupt auth access` 保存后再 `bupt compute instance prepare-ssh lab`。

**第 4 步：传代码与管理数据（实例磁盘 vs 平台持久存储）**

- **传到运行中实例的本地磁盘**（走已缓存 SSH 路由，不依赖学校会话）：
  ```sh
  bupt cp ./train.py lab:work/train.py
  bupt cp -r ./src lab:work/src
  bupt cp lab:work/best.pt ./best.pt
  bupt sftp lab
  ```
- **传到平台持久存储**（独立于实例生命周期，支持大文件 SHA-256 断点续传）：
  ```sh
  bupt compute storage stores
  bupt compute storage ls --store STORE
  bupt compute storage push ./dataset.tar datasets/dataset.tar --store STORE
  bupt compute storage pull results/best.pt ./best.pt --store STORE
  ```
- 如果实例到期或作业结束后设置为自动释放（`--cleanup release`），训练权重应写入平台持久存储，或在释放前用 `bupt cp` 下载到本地核对。

**第 5 步：提交后台作业与看日志**

```sh
# 在已有实例上提交后台作业并输出作业 ID
bupt compute job run --instance lab --detach --output id -- python3 train.py

# 跟踪与管理作业
bupt compute job ls
bupt compute job show JOB_ID --json
bupt compute job logs JOB_ID --follow       # 实时看日志（Ctrl+C 仅退出查看，不取消作业）
bupt compute job wait JOB_ID                # 等待作业结束并返回其退出码
bupt compute job cancel JOB_ID              # 主动取消并按策略清理
```

- 不传 `--instance` 时，`job run` 会自动按 `--spec` / `--preset` 新建实例跑作业；正式提交前同样先加 `--dry-run` 核价，再带 `--max-points-per-day RATE` 提交。
- 前台运行（不加 `--detach`）时按 `Ctrl+C` 会请求取消作业；需要交互式长会话请使用 `bupt ssh lab --session work --reconnect`。

**第 6 步：调整时限与续期**

每个托管实例和作业都绑定有限截止时间（准备与排队时间计入周期内），自动续期默认关闭：

```sh
bupt compute lease status lab --json
bupt compute lease set lab --max-runtime 6h         # 把总上限改为从本周期开始算 6 小时（不是再加 6 小时）
bupt compute lease set lab --cleanup stop           # 调整到期清理策略（release / stop / none）
bupt compute lease renew lab --duration 2h --extend-deadline --reason "finish training"
bupt compute lease end lab --cleanup release        # 主动温和结束周期并释放算力
```

**第 7 步：停机、释放、恢复与删除（注意计费差异）**

| 命令 | 发生了什么 | 计费与磁盘 |
| --- | --- | --- |
| `compute instance stop lab --wait` | 停机（急停加 `--force`） | 保留实例磁盘和计算预留，**计算预留继续计费** |
| `compute instance release lab --wait` | 归还停机实例的 GPU/CPU/内存 | **停止计算计费**；实例与磁盘进入回收站（块存储按学校规则计费） |
| `compute instance restore lab --max-runtime 2h --dry-run` | 为回收站实例重新核价分配算力 | 保留原磁盘；正式提交带 `--max-points-per-day RATE`，分配完再 `start` |
| `compute instance delete lab --confirm INSTANCE_ID` | 永久删除已释放实例（工作台内仅需输入实例 ID 后 4 位确认） | **不可恢复**，永久清除实例及其本地磁盘（不影响持久存储） |
| `compute instance cancel-queue lab` | 撤回排队申请 | 取消未分配完成的队列请求 |

> 其他按模板支持的维护命令：`compute instance adopt`（纳管网页创建的实例）、`restart`、`clone`、`resize`（如 `--size-gb 100` 表示扩到总计 100 GB）、`snapshot`、`service`、`events`。详见[实例计费与存储说明](guide/account/billing.md)。

---

### 流程 C：交给 AI 助手操作（Skill / MCP / 硬预算护栏）

**1. 终端 Agent 一键装 Skill**（默认仅写当前项目目录，加 `--global` 写入主目录）：

```sh
bupt skill install --claude           # .claude/skills/bupt/SKILL.md
bupt skill install --codex            # 幂等更新 AGENTS.md 托管块，不覆盖原有内容
bupt skill install --agents           # .agents/skills/bupt/SKILL.md
bupt skill install --all --dry-run    # 预览全部三个目标
bupt skill print --format skill       # 仅打印内置模板
```

**2. 桌面客户端接入 MCP**（Cursor / Cherry Studio / Claude Desktop）：

```json
{
  "mcpServers": {
    "bupt": { "command": "bupt", "args": ["mcp"] }
  }
}
```

- `bupt mcp --list-tools` 查看内置的 10 个核心工具（查状态、查模型、查账、查模板配额、估价、查实例、开卡、跑作业、查状态与尾部日志、停机/释放）；
- `bupt mcp --read-only` 仅暴露 7 个只读查询工具；计费工具默认 `dry_run=true`，且默认不暴露不可逆删盘工具。

**3. 控制器级硬预算护栏**（仅信任全局 `~/.bupt/config.toml`，项目 `.bupt.toml` 和环境变量不可放宽）：

```sh
bupt config set agent_guard.max_points_per_day 20
bupt config set agent_guard.max_runtime 4h
bupt config set agent_guard.allow_auto_renew false
bupt agent reload
```

设置后，控制器会对所有非 `--dry-run` 算力提交（涵盖 CLI、TUI、MCP）强制兜底拦截，超限时返回 `GUARD_COST_LIMIT_EXCEEDED` / `GUARD_RUNTIME_LIMIT_EXCEEDED` / `GUARD_AUTO_RENEW_FORBIDDEN` 并写入审计日志；`--dry-run` 预览则会提前返回 `guard` 校验明细。

**4. Agent 命令发现与低轮次扫码**

```sh
bupt help --agent                             # 一次输出精简语义目录、关键参数与安全标签（JSON）
bupt login --agent                            # 获取当前阶段与私有 qr_file（0600，自动清理）
bupt auth poll --agent --wait-change 15s      # 阻塞等待阶段切换或新二维码（有变化立即返回）
bupt auth poll --agent --output table         # 无图形界面时打印等宽字符二维码
```

仅当返回 `stage=complete` 且 `state=authenticated` 时登录完成；遇到 `AUTH_CONFIRM_REQUIRED` 需先征得用户同意再运行 `bupt auth confirm --take-over`。更多细节见 [AI 助手指南](guide/advanced/ai-agent.md)。

---

## 4. 进阶部署、配置与 CI

### 本地控制器、SSH 中继与远程控制器

| 模式 | 适用场景 | 启动方式 |
| --- | --- | --- |
| **本机控制器（默认）** | 校内直连实例，或日常本机开发 | `bupt init`（不需要额外服务器；无 `systemd --user` 时可用 `bupt init --foreground` 或 `--install=false`） |
| **本机控制器 + SSH 中继** | 离开校内网络后无法直连实例端口，但希望凭据和状态仍留在本机 | 见下方 `--mode local --relay-install` |
| **远程控制器** | 笔记本合盖/休眠后仍需持续自动续期、跟踪作业与按时释放 | 见下方 `--mode remote` |

> 中继或远程控制器需要一台可被实例主动连接的 Linux（systemd）服务器，并提前核验其 SSH 主机公钥文件 `verified-relay-host.pub`。下方 `./dist/bupt-linux-amd64` 为源码构建路径，使用离线安装包时改为对应架构的 `bin/bupt`。执行前先加 `--dry-run` 检查参数。

**本机控制器 + 配置 SSH 中继**（实例反向端口仅绑定中继 `127.0.0.1`，不改系统 `sshd_config`）：

```sh
bupt init --mode local --relay-install \
  --relay-address relay.example.edu:22 \
  --relay-user root \
  --relay-identity-file ~/.ssh/relay-admin \
  --relay-host-key "$(cat ./verified-relay-host.pub)" \
  --instance-address relay.example.edu:22 \
  --agent-binary ./dist/bupt-linux-amd64
```

**部署远程控制器**（凭据与运行状态保存在服务器，本机通过受限 SSH RPC 连接）：

```sh
bupt init --mode remote \
  --relay-address relay.example.edu:22 \
  --relay-user root \
  --relay-identity-file ~/.ssh/relay-admin \
  --relay-host-key "$(cat ./verified-relay-host.pub)" \
  --instance-address relay.example.edu:22 \
  --agent-binary ./dist/bupt-linux-amd64
bupt agent status
bupt login --device --wait
```

> 本地与远程控制器各自维护独立状态库，切换前请先处理活跃运行，不要让两个控制器同时管理同一实例。

### 登录与凭据进阶

- **实例终端密码**（仅用于首次通过控制台安装 SSH 公钥，与扫码登录无关）：`bupt auth access`（脚本可用 `--password-stdin`），随后 `bupt compute instance prepare-ssh INSTANCE`。
- **平台本地口令与密码管理器**：
  ```sh
  bupt login --local --username LOCAL_ACCOUNT
  secret-provider read campus-password | bupt login --sso-password --username CAMPUS_ID --password-stdin
  secret-provider read platform-password | bupt login --username LOCAL_ACCOUNT --password-stdin --non-interactive
  ```
- **其他认证维护命令**：`bupt auth info --json`（查看平台登录方式）、`bupt auth probe --json`（用独立副本探测会话）、`bupt auth setup`（设置/修改平台本地密码）、`bupt logout`（清除当前 profile 会话与保存密码；存在活跃托管运行时会返回 `ACTIVE_RUNS`）。
- **扩展模块命令**：`bupt compute features`、`bupt project show GROUP`、`bupt compute scheduler job`、`bupt remote`（先 `--dry-run` 再用 `--quote` 确认）、`bupt admin`、`bupt news`、`bupt agreement`。

### 分层配置

配置优先级从低到高：`内置默认 < 全局 ~/.bupt/config.toml < profile 默认 < 项目 .bupt.toml < 环境变量 < 命令行参数`。项目 `.bupt.toml` 只能设置 `profile`、`presets` 和 `policy`，**不可改写可信服务器地址、路径或 `[agent_guard]`**。

```sh
bupt config explain --json
bupt config get policy.cleanup
bupt config set policy.max_runtime 2h
bupt config unset agent_guard.allow_auto_renew
bupt profile ls
bupt profile use bupt
```

```toml
# 项目根目录 .bupt.toml 示例
version = 1
profile = "bupt"

[policy]
max_runtime = "2h"
auto_renew = false
cleanup = "release"
stop_grace = "60s"

[presets.gpu-small]
spec_id = "SPEC_ID"
```

### 用脚本提交作业

```sh
bupt status --json
bupt compute catalog ls --jsonl
# 从目录选取 SPEC_ID，查看预计日价
bupt compute job run --spec "$SPEC_ID" --max-runtime 1h --dry-run --json -- python3 --version

# AUTHORIZED_RATE 是你接受的日价上限（积分/天）。每次提交用唯一的 REQUEST_KEY，重试时复用。
job_id=$(bupt compute job run --spec "$SPEC_ID" --max-runtime 1h \
  --max-points-per-day "$AUTHORIZED_RATE" --idempotency-key "$REQUEST_KEY" \
  --detach --output id -- python3 --version) && bupt compute job wait "$job_id" --json
```

等待超时后，用同一 `job_id` 运行 `bupt compute job wait "$job_id" --json` 续等；遇 `SUBMISSION_UNKNOWN` 沿用原参数、`AUTHORIZED_RATE` 和 `REQUEST_KEY` 重试。

### CI 受限身份接入

由控制器所有者为 CI 注册独立的 SSH 公钥身份，限定 profile 与只读/普通权限，CI 本身不存学校密码：

```sh
bupt client register ci-train --public-key-file ./bupt-ci.pub --allow-profile bupt --json
bupt client register ci-monitor --public-key-file ./bupt-monitor.pub --allow-profile bupt --read-only
bupt client ls
bupt client revoke CLIENT_ID
```

CI 环境中通过 Secret 挂载私钥并传入控制器参数：

```sh
export BUPT_CONTROLLER='ssh://bupt@relay.example.edu:22'
export BUPT_CONTROLLER_IDENTITY_FILE="$CI_KEY_FILE"
export BUPT_CONTROLLER_HOST_KEY="$VERIFIED_RELAY_HOST_KEY"

bupt --non-interactive --idempotency-key "$CI_PIPELINE_ID:train" \
  compute job run --name ci-train --preset gpu-small --max-runtime 2h \
  --max-points-per-day "$AUTHORIZED_POINTS_PER_DAY" --cleanup release \
  -- python3 /workspace/train.py
```

---

## 5. 本地目录、排错与反馈

### 默认文件路径

| 内容 | 本地默认路径 |
| --- | --- |
| 非 Secret 配置（含 `[agent_guard]`） | `~/.bupt/config.toml` |
| 状态库与本地 RPC socket | `~/.bupt/state/state.db`、`~/.bupt/state/agent.sock` |
| 加密凭据与主密钥 | `~/.bupt/data/`、`~/.bupt/data/master.key` |
| TUI 界面偏好与表单草稿 | `~/.bupt/tui.toml`、`~/.bupt/state/tui-drafts/`（0600，14 天失效） |

> 可通过 `XDG_CONFIG_HOME`、`XDG_STATE_HOME`、`XDG_DATA_HOME` 分别覆盖；远程控制器默认使用 `/etc/bupt/` 与 `/var/lib/bupt/`。备份状态库前请先执行 `bupt agent stop`，并妥善同步备份 `master.key`（丢失主密钥将无法解密已存凭据）。

### 排错与脱敏反馈

```sh
bupt doctor --offline              # 离线检查本地配置与环境
bupt agent status                  # 检查控制器是否运行
bupt auth status --json            # 检查 WebVPN 与学校会话
bupt compute task ls --json        # 查看平台任务回执
bupt compute audit ls --limit 50   # 查看本地审计日志
bupt doctor --report               # 生成脱敏诊断报告
bupt feedback --template           # 生成问题反馈正文（发送前请核对不含凭据或二维码）
```

> 更换网络出口导致 WebVPN 失效时重新执行 `bupt login` 即可，已就绪的实例 SSH 路由不受影响。实现细节与协议范围见[架构说明](architecture.md)与[协议说明](protocol.md)。

---

## 6. 脚本契约与自动补全

- **输出格式**（互斥）：`--output table|json|jsonl|id`（兼容 `--json` / `--jsonl`），模型余额可直接 `bupt api usage --field balance`。原始字节流命令（`ssh`、`exec`、`cp` 到 `-`、`mcp`）不接受格式化选项。
- **错误与退出码**：诊断一律输出到 stderr（JSON 模式下为 `{"error":{"code":"...","message":"..."}}`，普通模式以 `BUPT[CODE]` 开头）。退出码：`0` 成功、`1` 操作失败或超时、`2` 用法错误、`124` 作业到时限、`130` 中断取消；`bupt exec` 原样透传远端退出码。
- **命令发现与补全**：`bupt help --agent`（精简语义 JSON）、`bupt help --all --json`（完整路径列表）、`bupt help COMMAND --json`（单命令参数与安全标签）；终端补全用 `bupt completion bash|zsh|fish`。
