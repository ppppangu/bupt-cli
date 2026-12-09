# 让 AI 助手操作 bupt

可以把 `bupt` 接入 **Claude Code、Codex、Cursor、Cherry Studio 或 Claude Desktop** 等 AI 助手，让它帮忙查余额、选 GPU、传代码、跑训练和看日志。学校扫码登录与每一笔扣费确认仍由你本人操作，也可以在控制器设置硬预算上限。

**前置条件**：在助手能执行命令的环境中完成[安装与登录](../getting-started/install.md)。

## 1. 安装内置 Skill / AGENTS.md

`bupt` 内置了随版本同步的官方 Skill 与 `AGENTS.md` 模板，直接运行命令安装即可，默认**只写入当前项目目录**：

```sh
# Claude Code（写入 .claude/skills/bupt/SKILL.md）
bupt skill install --claude

# Codex / AGENTS.md（幂等追加或更新 AGENTS.md 中的托管块，不覆盖你的原有内容）
bupt skill install --codex

# 通用 Agent Skills 标准（写入 .agents/skills/bupt/SKILL.md）
bupt skill install --agents

# 一次安装全部三个目标（支持 --dry-run 预览、--dir PATH 指定项目目录）
bupt skill install --all

# 如需对所有项目生效，显式加 --global（写入 ~/.claude/skills/bupt/SKILL.md 等）
bupt skill install --claude --global

# 仅导出打印模板内容（--format skill 或 agents）
bupt skill print --format agents
```

## 2. 语义化命令目录

助手运行一次 `bupt help --agent` 即可取得精简的高频命令目录（默认输出 JSON），附带关键参数和安全标签（`mutating`、`cost_bearing`、`destructive`、`supports_dry_run`、`requires_confirm`），用来判断是否需要先 `--dry-run` 核价并征得用户确认：

```sh
bupt help --agent
bupt help compute instance create --json
```

## 3. 低轮次扫码登录（`--wait-change`）

1. 助手执行 `bupt login --agent`，命令立即返回当前阶段 JSON，其中 `qr_file` 指向运行 CLI 那台机器上的私有 PNG（权限 `0600`，过期后自动清理）。
2. 你看到二维码后用手机扫码确认；助手调用带短时阻塞等待的轮询命令，阶段切换或出现新二维码时立即返回，最多等指定时长后返回当前态：

```sh
bupt auth poll --agent --wait-change 15s
```

3. 在没有图形界面的远程终端里，可以让助手直接打印等宽字符二维码：

```sh
bupt auth poll --agent --output table
```

4. 本机有图形桌面时，也可以让助手运行 `bupt login --agent --open` 自动用系统图片查看器打开二维码。

{% hint style="warning" %}
**注意判断登录完成与保护二维码**：每次轮询退出码为 `0` 只表示成功取到了当前步骤，**登录真正完成以 `stage=complete` 且 `state=authenticated` 为准**。二维码过期后重新运行 `bupt login --agent` 获取新码；切勿把有效二维码发到公开群聊或 Issue 中。
{% endhint %}

## 4. 控制器硬预算护栏（`[agent_guard]`）

在 `~/.bupt/config.toml` 中配置 `[agent_guard]` 后，控制器会对**所有非 `--dry-run` 算力提交（涵盖 CLI、TUI 与 MCP）**执行硬上限校验。该配置只从全局配置文件读取，项目 `.bupt.toml`、环境变量和命令行选项都不能放宽：

```toml
[agent_guard]
max_points_per_day = "20"
max_runtime = "4h"
allow_auto_renew = false
```

也可以通过命令行写入并通知控制器热加载：

```sh
bupt config set agent_guard.max_points_per_day 20
bupt config set agent_guard.max_runtime 4h
bupt config set agent_guard.allow_auto_renew false
bupt agent reload
```

* `--dry-run` 预览会在结果中返回 `guard` 字段（`allowed` 与 `violations`），提前提示是否超限；
* 非 `--dry-run` 提交若触发上限，控制器直接拒绝并返回 `GUARD_COST_LIMIT_EXCEEDED`、`GUARD_RUNTIME_LIMIT_EXCEEDED` 或 `GUARD_AUTO_RENEW_FORBIDDEN`，同时记录审计事件。

## 5. MCP 模式（`bupt mcp`）

`bupt` 内置了 stdio MCP Server，供 **Cursor、Cherry Studio、Claude Desktop** 等客户端直接对话管理算力，复用同一控制器连接、鉴权和 `[agent_guard]` 预算上限：

```json
{
  "mcpServers": {
    "bupt": {
      "command": "bupt",
      "args": ["mcp"]
    }
  }
}
```

* 查看当前暴露的 10 个核心工具（查登录、查模型、查账、查模板配额、估价、查实例、开卡、跑作业、查状态与尾部日志、停机/释放）：`bupt mcp --list-tools`
* 只读模式（仅暴露 7 个查询工具，隐藏所有变更操作）：`bupt mcp --read-only`
* 计费工具（`bupt_create_instance`、`bupt_run_job`）默认 `dry_run=true`，必须先向你核对报价，再显式传 `dry_run=false` 与 `max_points_per_day` 提交；MCP 默认不暴露不可逆删除磁盘工具。

## 6. 可以这样给助手派活

* **核对账单**：「查我最近 7 天的模型用量和 GPU 账单；如果算力分页不完整，告诉我缺了哪部分。」
* **完整训练**：「找一台我配额够用的 GPU 跑 `train.py`。先给我看报价、时限和清理策略，等我确认后再上传代码并提交后台作业；跑完取回 `checkpoints/best.pt` 核对大小后再停机释放。」
* **生成调用代码**：「列出当前可用的对话模型和单价，帮我写一段调用示例给我看，先不要真正发请求扣费。」

如果助手在拿到操作 ID 或作业 ID 后中断对话，你可以直接把 ID 交给新对话，或参照[错误码与断线恢复](../reference/errors.md)自行续查。
