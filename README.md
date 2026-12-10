# bupt

北京邮电大学「人人有算力」平台的终端工作台与命令行工具，用来管理模型 API、GPU 实例和账单，也支持接入 Claude Code、Codex、Cursor、Cherry Studio 等 AI 助手。

[![最新版本](https://img.shields.io/github/v/release/ppppangu/bupt-cli?label=release)](https://github.com/ppppangu/bupt-cli/releases/latest)
[![Go 版本](https://img.shields.io/github/go-mod/go-version/ppppangu/bupt-cli?label=Go)](go.mod)
[![许可证 Apache 2.0](https://img.shields.io/badge/license-Apache%202.0-blue)](LICENSE)
[![在线使用指南](https://img.shields.io/badge/docs-使用指南-0ea5e9)](https://bupt-cli.gitbook.io/bupt-cli-docs/)

[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/) · [安装](#安装) · [使用方式](#使用方式) · [AI 助手接入](#ai-助手接入) · [离线安装包](packaging/使用说明.txt)

![在工作台查看算力池、选机型核价、新建 GPU 服务器、连接 SSH 并停机（演示数据）](docs/demo/assets/tui-compute.gif)

<a id="安装"></a>

## 安装

支持 macOS、Linux 与 Windows（WSL2，`x86_64` / `arm64`）；无法访问 GitHub 时可使用[离线安装包](packaging/使用说明.txt)。

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```

重开终端后启动工作台，按提示初始化并扫码登录：

```sh
bupt tui
```

如果只用命令行，运行 `bupt init && bupt login`。更多安装和校外网络说明见[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/)。

<a id="使用方式"></a>

## 使用方式

### 1. 终端工作台（`bupt tui`）

登录一次即可在终端里管理两套平台，不用在模型门户、裸算力网页和 WebVPN 之间切换：

- **大模型 API（按 `1`，`←/→` 切页签）**：优先管理限定模型的 API 密钥（`Space` 勾选、`Enter` 确认，点进密钥支持**一键复制完整 API Key** 与临时查看），在「接入代码」一键复制 Base URL、认证 Header、环境变量命令与 Python / curl 示例，查模型与单价，并支持多轮流式对话及向量/相似度/重排直调。
- **算力服务器与存储资源（按 `2` / `3`）**：实时查看学校**算力池**负载与排队进度、按档位选择题选规格核价新建服务器、SSH / `tmux` 断线重连、写入 VS Code Remote-SSH、2 步转发端口、云端网盘（独立持久、开卡自动挂载）与服务器直传；支持设定时限，到期自动停机释放。
- **账单与账户管理（按 `4` / `5`）**：顶栏与总览区分展示**大模型 API 积分**与**算力服务器积分**，分标签查看大模型明细、服务器账单、平台公告与服务协议。

<a id="ai-助手接入"></a>

### 2. AI 助手接入

扫码登录和扣费确认仍由你本人完成，查配额、传代码、跑训练、看日志可以交给助手。

**Claude Code / Codex** — 运行下面命令将使用规范安装到当前项目（加 `--global` 对所有项目生效）：

```sh
bupt skill install --claude --codex   # 也支持 --agents / --all
```

**Cursor / Cherry Studio / Claude Desktop** — 内置 stdio MCP Server，在客户端加入以下配置即可（将 `args` 改为 `["mcp", "--read-only"]` 可限制为只读）：

```json
{
  "mcpServers": {
    "bupt": { "command": "bupt", "args": ["mcp"] }
  }
}
```

**预算上限（可选）** — 如果希望控制器直接拦截超额提交（对 CLI、TUI 和 MCP 同时生效），可以在全局配置设置日价和运行时长上限：

```sh
bupt config set agent_guard.max_points_per_day 20
bupt config set agent_guard.max_runtime 4h
bupt agent reload
```

完整协作流程与 MCP 工具说明见 [AI 助手指南](docs/guide/advanced/ai-agent.md)。

### 3. 命令行与脚本

适合临时查询或写自动化脚本，所有计费命令支持 `--dry-run` 预估价格，查询命令支持 `--json` / `--output id`：

```sh
bupt usage --days 7        # 近 7 天模型余额与 GPU 账单
bupt api model             # 可用大模型与单价
bupt compute pools         # 学校算力池实时负载与排队情况
bupt compute catalog       # GPU 模板与配额
bupt ssh <实例名>           # 连接实例（配套还有 cp / forward / ssh-config）
```

完整子命令与参数见[命令手册](docs/usage.md)。

<details>
<summary>更多演示：模型调试 / 生成调用代码 / 命令行操作（模拟数据）</summary>

**在线调试模型**

![在线调试模型](docs/demo/assets/tui-model.gif)

**生成 Python / curl 示例**

![生成 Python 和 curl 示例](docs/demo/assets/tui-integration.gif)

**纯命令行操作**

![命令行操作](docs/demo/assets/cli-demo.gif)

</details>

## 源码构建与文档

<details>
<summary>展开查看构建方式与架构说明</summary>

需要 Go 1.26.0+ 与 Make，构建产物位于 `build/bupt`：

```sh
make build && make test && make vet
```

```mermaid
flowchart LR
    CLI["CLI / TUI"] --> C["控制器 agent"]
    MCP["MCP 客户端"] --> C
    C --> P["学校算力平台"]
    C -->|"SSH / SFTP"| I["GPU 实例"]
```

[架构说明](docs/architecture.md) · [控制器协议](docs/protocol.md) · [构建与分发](docs/releasing.md) · [演示录制](docs/demo/README.md)

</details>

## 说明与反馈

- 本项目为个人维护的非官方开源工具（Apache 2.0），与北京邮电大学及「人人有算力」平台无隶属关系，配额与计费以学校平台为准。
- 学校会话与托管 API Key 仅在本机加密保存于 `~/.bupt/`，统一身份认证密码不落盘。

<!-- feedback-contact:start -->
**联系邮箱** [meidici911@gmail.com](mailto:meidici911@gmail.com)
<!-- feedback-contact:end -->

遇到问题可运行 `bupt doctor --report` 和 `bupt feedback --template` 生成脱敏诊断（发送前请检查并移除学工号、密码、完整 Key 和二维码）。

[在线使用指南](https://bupt-cli.gitbook.io/bupt-cli-docs/) · [GitHub Issues](https://github.com/ppppangu/bupt-cli/issues) · [命令手册](docs/usage.md)
