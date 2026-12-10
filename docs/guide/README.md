# 概览与工作原理

`bupt` 是北京邮电大学「人人有算力」平台的终端工具，提供全屏工作台（`bupt tui`）和命令行（`bupt`）两种用法。登录一次校园账号后，可以直接在终端里调用大模型 API、开关 GPU 实例、跑后台作业以及查看账单。

![bupt tui 工作台界面：顶栏显示双积分状态，按 1–5 切板块、←/→ 切页签、Ctrl+K 全局搜索](.gitbook/assets/workbench.png)

## 平台上能做什么

| 功能 | 常见用途 | 计费方式 | 入口 |
| --- | --- | --- | --- |
| 模型 API | 对话、向量（Embedding）、重排（Rerank），以及接入 Cursor、Cherry Studio 等客户端 | 按模型公布的输入/输出 Token 单价，从模型积分扣减 | 工作台按 `1`（大模型 API），或 `bupt api` |
| GPU 算力服务器 | 查看学校实时算力池负载与排队，开卡训练、微调与自定义环境实验；支持 SSH、端口转发、传文件、后台任务与持久存储 | 分配到算力后开始计费，执行释放算力（`release`）才停止，从算力积分扣减 | 工作台按 `2`（算力服务器）/ `3`（存储资源），或 `bupt compute` |
| 账单与用量 | 分别查看大模型 API 积分与算力服务器积分、消费明细、Token 用量和服务器账单 | 不扣费 | 工作台按 `4`（账单），或 `bupt usage` |

## 工作原理

`bupt` 由前台界面（命令行、工作台或 MCP）和后台常驻进程（控制器 `agent`）两部分组成：

```mermaid
flowchart LR
    CLI["CLI / TUI"] --> C["控制器 agent"]
    MCP["MCP 客户端"] --> C
    C --> P["学校平台：模型门户 / 裸算力"]
    C -->|"SSH / SFTP"| I["GPU 实例"]
```

* 控制器默认运行在本地电脑上，加密保存校园会话和通过 `bupt` 创建的 API Key，重开终端不需要重新登录。
* 提交后台作业或定时实例后，控制器会在后台持续跟踪状态，到期或作业结束时按设定自动停机、归还算力，避免忘记关机继续扣积分。
* 如果希望电脑关机后也能继续托管，或者校外稳定连接 SSH，可以把控制器或 SSH 中继部署到一台 Linux 服务器上（见[脚本、CI 与远程控制器](advanced/automation.md)）。

## 阅读顺序

* 第一次使用：顺着本节往下读，先看[开始前：额度与网络](getting-started/prerequisites.md)，再做[安装与登录](getting-started/install.md)。
* 只用模型 API：装好登录后看[快速开始：调用模型](getting-started/quickstart-model.md)或[接入第三方客户端](api/integrations.md)。
* 只开 GPU 跑代码：装好登录后看[快速开始：跑通 GPU](getting-started/quickstart-gpu.md)。
* 接入 Claude Code、Codex、Cursor 等 AI 助手：见[让 AI 助手操作 bupt](advanced/ai-agent.md)。
* 查命令或排错：见[命令速查](reference/commands.md)和[错误码与断线恢复](reference/errors.md)。

{% hint style="info" %}
`bupt` 是个人维护的开源第三方工具，与北京邮电大学及「人人有算力」平台无隶属关系。账号权限、价格、配额和结算均由学校平台负责，凭据与隐私说明见[数据隐私、更新与卸载](account/privacy.md)。
{% endhint %}
