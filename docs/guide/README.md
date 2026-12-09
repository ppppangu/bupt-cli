# 概览与工作原理

`bupt` 是面向北京邮电大学「人人有算力」平台的终端工具与全屏工作台。用一套校园登录会话，你可以在终端里直接调用大模型 API、申请并连接 GPU 实例、提交后台训练作业以及核对余额和账单。

运行 `bupt tui` 即可进入全屏工作台；习惯命令行的用户也可以通过 `bupt` 子命令完成全部操作。

![全屏工作台：按 1–5 切换五大工作区，Ctrl+K 打开全局命令面板（顶栏中的 — 表示数值尚未载入或未知，真实零值会显示为 0）](.gitbook/assets/workbench.png)

## 平台上能做什么

| 业务模块 | 适合做什么 | 计费方式 | 入口 |
| --- | --- | --- | --- |
| **模型 API** | 多轮流式对话、向量检索（Embedding）、结果重排（Rerank），以及接入 Cursor、Cherry Studio 等客户端 | 按模型公布的输入/输出 Token 单价，从**模型积分**扣减 | 工作台按 **1**，或 `bupt api` |
| **GPU 裸算力** | 模型训练、微调及自定义软件环境实验；支持 SSH、端口转发、传文件、后台作业与持久存储 | 从分配计算资源起到归还预留止，从**裸算力积分**扣减 | 工作台按 **2**（实例与作业）/ **3**（存储与资源），或 `bupt compute` |
| **账单与用量** | 查看模型余额、周期扣费、Token 趋势与实例计量详单 | 只读查询，不扣费 | 工作台按 **4**，或 `bupt usage` |

## 30 秒看懂工作原理

与普通单次请求型 CLI 不同，`bupt` 由**前台客户端**（命令行或 TUI 工作台）和一个轻量后台程序——**控制器（agent）**协同工作：

```mermaid
flowchart LR
    CLI["命令行 bupt"] --> C["控制器 agent"]
    TUI["全屏工作台 bupt tui"] --> C
    C --> P["学校平台：模型门户 / 裸算力"]
    C -->|"SSH / SFTP"| I["GPU 实例"]
```

* **统一保管登录态与密钥**：默认安装在你自己的电脑上（本机控制器），加密保存学校会话与托管 API Key，重开终端即可接着操作。
* **跨终端托管任务与自动释放**：后台作业提交后由控制器持续跟踪状态，并在到期或作业结束时按你核对过的策略自动停机、归还算力，避免忘关实例持续扣费。
* **支持远程部署**：需要电脑关机后继续托管或校外稳定连 SSH 时，也可以把控制器或 SSH 中继部署到自己的 Linux 服务器（见[脚本、CI 与远程控制器](advanced/automation.md)）。

## 选择你的入口

* **第一次使用，从零开始**：按顺序读完本板块即可——先看[开始前：额度与网络](getting-started/prerequisites.md)，再完成[安装与登录](getting-started/install.md)。
* **熟悉 OpenAI API，想立刻调模型**：直接跳到[API Key 管理](api/keys.md)、[对话补全（Chat）](api/chat.md)或[接入第三方客户端](api/integrations.md)。
* **熟悉 Linux / SSH，想立刻开 GPU**：直接跳到[创建、预设与释放恢复](compute/instances.md)和[连接、端口转发与文件传输](compute/connect-and-files.md)。
* **让 Claude Code / Codex 帮你管服务器**：直接看[让 AI 助手操作 bupt](advanced/ai-agent.md)。
* **已安装，只想查一条命令或报错**：直接查[命令速查](reference/commands.md)或[错误码与断线恢复](reference/errors.md)。

{% hint style="info" %}
`bupt` 是由个人维护的开源第三方工具，与北京邮电大学及「人人有算力」平台无隶属或委托关系。账号权限、价格、配额和结算均由学校平台负责。凭据与隐私细节见[数据隐私、更新与卸载](account/privacy.md)。
{% endhint %}
