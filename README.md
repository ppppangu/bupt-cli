# bupt · 北邮算力终端工作台与命令行

在终端一站管理北京邮电大学「人人有算力」的模型 API、GPU 实例与账单——平时开全屏工作台顺手操作，长任务和训练也可以直接交给脚本或 AI 助手（Claude Code / Codex / Pi）自动跑完。

[![最新版本](https://img.shields.io/github/v/release/ppppangu/bupt-cli?label=release)](https://github.com/ppppangu/bupt-cli/releases/latest)
[![源码构建所需 Go 版本](https://img.shields.io/github/go-mod/go-version/ppppangu/bupt-cli?label=source%20build%20%2F%20Go)](go.mod)
[![许可证 Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)
[![在线使用指南](https://img.shields.io/badge/docs-使用指南-0ea5e9)](https://bupt-cli.gitbook.io/bupt-cli-docs/)

[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/) · [快速安装](#安装) · [日常管理](#日常管理速查) · [交给 AI 助手](#交给-ai-助手与脚本自动化) · [离线安装包](packaging/使用说明.txt)

![在工作台核价、创建 GPU 实例、连接 SSH 并停机（演示数据）](docs/demo/assets/tui-compute.gif)

---

## 为什么用 bupt

### 1. 好用、快捷，一站管完校园算力
* **一个入口管两套平台**：运行 `bupt tui` 扫码登录一次，键盘直达 **模型 API（`R`）**、**GPU 裸算力（`S`）** 和 **余额账单（`U`）**，不再在模型门户、裸算力网页和 WebVPN 之间反复切换。
* **从开卡到写代码一条龙**：查模板与实时日价、创建实例、SSH / `tmux` 断线重连、一键写入 VS Code Remote-SSH 配置、安全转发 Jupyter / TensorBoard 端口、传文件与断点续传持久存储全部内置。
* **到期自动释放，防忘关扣光**：实例与后台作业均绑定有限运行时限和清理策略，结束自动停机并归还计算预留（磁盘留在回收站随时可 `restore` 恢复）。
* **模型 API 随取随用**：在线试问、按项目建限定模型权限的 API Key、一键生成调用代码，直接接入 Python（OpenAI SDK）、Cursor 或 Cherry Studio。

### 2. 原生自动化，直接交给 Agent 与脚本
* **一键装好 Skill 与 MCP**：`bupt skill install --claude / --codex / --agents` 一行写入官方操作规范（默认仅项目目录，可选 `--global`）；内置轻量 `bupt mcp`（stdio MCP Server，支持 `--read-only`），Cursor / Cherry Studio / Claude Desktop 零命令直接对话管算力。
* **低轮次扫码登录与语义目录**：`bupt help --agent` 一次返回精简命令目录与 `cost_bearing` / `requires_confirm` 安全标签；`bupt login --agent` 搭配 `bupt auth poll --agent --wait-change 15s` 将多轮空轮询压缩到 1~2 轮。
* **先核价再花钱 + 控制器硬预算护栏**：所有计费操作支持 `--dry-run` 预览日价，非交互提交需传 `--max-points-per-day RATE`；支持在 `~/.bupt/config.toml` 设置 `[agent_guard]` 硬上限（`max_points_per_day`、`max_runtime`、`allow_auto_renew`），控制器直接兜底拦截超额提交。

---

<a id="安装"></a>

## 快速安装与上手

支持 macOS、Linux 与 Windows（WSL2），提供 `x86_64` 与 `arm64` 预编译二进制。无法访问 GitHub 时可使用[离线安装包](packaging/使用说明.txt)。

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```

打开**新终端**，按偏好二选一进入：

```sh
# 方式一：打开全屏工作台，按首页提示初始化工作区并扫码登录（推荐）
bupt tui

# 方式二：纯命令行初始化并登录
bupt init && bupt login
```

完整入门路径（含免费 2,000 积分规则、校外网络要求、5 分钟调通模型与 GPU）请看 **[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/)**。

---

## 日常管理速查

| 我想做什么 | 登录后运行 |
| --- | --- |
| 打开全屏工作台（模型 / GPU / 账单） | `bupt tui`（或直达 `bupt tui api` / `bupt tui compute`） |
| 查可用模型、类型与 Token 单价 | `bupt api model` |
| 创建限定模型的 Key 并导出给程序 / Cursor | `bupt api key create NAME --model MODEL_ID` |
| 查 GPU 模板、配额并核价申请 | `bupt compute catalog` / `bupt compute instance create ... --dry-run` |
| 连接实例、配 VS Code、转发 Jupyter 端口 | `bupt ssh lab` / `bupt ssh-config install lab` / `bupt forward lab 8888` |
| 传代码、提交后台训练并实时看日志 | `bupt cp -r ./src lab:src` / `bupt compute job run --instance lab -d -- ...` |
| 停机并归还算力（停止计算计费） | `bupt compute instance stop lab --wait && bupt compute instance release lab --wait` |
| 查近 7 天模型用量与 GPU 账单 | `bupt usage --days 7` |

---

## 交给 AI 助手与脚本自动化

把 `bupt` 交给 Claude Code、Codex 或 Pi 时，助手会自动按「发现命令 → 弹码让你扫码 → `--dry-run` 报日价等你同意 → 后台运行并跟踪回执」的闭环执行：

```sh
# 1. 一键给当前项目装好 Claude Code / Codex Skill，助手一次读完语义目录并低轮次扫码登录
bupt skill install --claude --codex
bupt help --agent
bupt login --agent
bupt auth poll --agent --wait-change 15s

# 2. 可选：设置控制器级硬预算护栏（防超额提交）
bupt config set agent_guard.max_points_per_day 20
bupt config set agent_guard.max_runtime 4h
bupt agent reload

# 3. 先核价预览，经你同意后按日价上限与幂等键提交后台训练
bupt compute job run --spec "$SPEC_ID" --max-runtime 2h --dry-run --json -- python3 -u train.py
job_id=$(bupt --non-interactive --idempotency-key "$REQ_KEY" \
  compute job run --spec "$SPEC_ID" --max-runtime 2h \
  --max-points-per-day "$RATE" --cleanup release --detach --output id -- python3 -u train.py)
bupt compute job wait "$job_id" --json
```

可以直接这样对 Claude Code / Codex 下达指令：
> 「找一台我配额够用的 GPU 跑 `train.py`。先用 `--dry-run` 给我看日价和时限，等我确认后再上传项目并提交后台作业；跑完取回 `checkpoints/best.pt` 核对大小后再停机并释放算力。」

可直接复制进 `CLAUDE.md` / `AGENTS.md` 的完整操作约定模板、脚本契约、CI 授权与远程控制器部署，见 **[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/)** 与 [完整命令手册](docs/usage.md)。

---

## 更多演示

<details>
<summary>展开查看：在线调试模型 · 生成调用代码 · 纯命令行操作</summary>

#### 在线调试模型（选模型、发问题、查看 Token 用量）
![在线调试模型](docs/demo/assets/tui-model.gif)

#### 一键生成 Python / curl 调用示例
![生成 Python 和 curl 示例](docs/demo/assets/tui-integration.gif)

#### 纯命令行全流程
![命令行操作](docs/demo/assets/cli-demo.gif)

以上演示均使用模拟学校数据录制。

</details>

---

## 安全与使用边界

* **非官方开源项目**：`bupt` 由个人维护（Apache 2.0），与北京邮电大学及「人人有算力」平台无隶属或委托关系；账号权限、价格、配额与结算均由学校平台负责。
* **凭据默认纯本机加密**：默认在本机运行控制器，学校会话与托管 API Key 加密保存在 `~/.bupt/`；统一身份认证密码仅用于本次向学校提交，不落盘。
* **明确确认再扣费**：实例创建与恢复支持先 `--dry-run` 核价再按日价上限提交；请使用本人账号与配额并遵守平台规定。

<details>
<summary>源码构建、架构与开发者文档</summary>

在仓库根目录使用 Go 1.26.0 或更高版本及 Make，构建产物为 `build/bupt`：

```sh
make build
make test
make vet
```

命令行与工作台共用控制器，默认在本机运行，也支持配置校外 SSH 中继或部署远程控制器：

```mermaid
flowchart LR
    CLI["命令行 bupt"] --> C["控制器 agent"]
    TUI["全屏工作台 bupt tui"] --> C
    C --> P["学校算力平台"]
    C -->|"SSH / SFTP"| I["GPU 实例"]
```

[架构说明](docs/architecture.md) · [控制器协议](docs/protocol.md) · [构建与分发](docs/releasing.md) · [演示录制与验证](docs/demo/README.md)

</details>

## 联系作者与问题反馈

<!-- feedback-contact:start -->
**联系邮箱** [meidici911@gmail.com](mailto:meidici911@gmail.com)
<!-- feedback-contact:end -->

遇到问题可用 `bupt doctor --report` 和 `bupt feedback --template` 生成脱敏诊断与反馈正文（或在工作台选择「帮助与反馈」），发送前请务必移除学工号、密码、完整 API Key、令牌和二维码。[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/) · [GitHub Issues](https://github.com/ppppangu/bupt-cli/issues) · [详细命令手册](docs/usage.md)
