# 错误码

终端的 `BUPT[CODE]` 或 JSON 诊断中的 `error.code` 说明哪里出了问题。脚本要分别读取 stdout 和 stderr，并记录退出码。看到回执时，先保存 ID 再决定下一步。

## 退出码

| 退出码 | 含义 |
| --- | --- |
| `0` | 命令成功。后台提交成功只代表拿到回执，登录轮询成功只代表取到当前步骤 |
| `1` | 本地操作失败、控制器或 RPC 超时等。按 stderr 的具体错误处理 |
| `2` | CLI 用法错误，通常为 `USAGE`。用 `bupt help` 查对应子命令 |
| `124` | 托管作业到期，CLI 报 `JOB_DEADLINE`。程序自身也可能返回 `124` |
| `130` | 等待被中断，或作业已取消。根据产生此退出码的命令核对状态 |

`bupt exec` 透传远端程序的退出码和 stderr。托管作业已有非零程序退出码时会优先返回它。因此从程序返回的 `1` 或 `2` 也可能是训练脚本自身的错误。

## 常见错误

| 错误名或现象 | 如何处理 |
| --- | --- |
| `AGENT_NOT_RUNNING` | 在 `bupt tui` 选择「首次设置这台电脑」或「启动本机控制器」。WSL2 无用户服务时选「作为本机进程启动」 |
| `GATEWAY_AUTH_EXPIRED` | WebVPN 会话已过期，运行 `bupt login`，再续查原操作 |
| `AUTH_CONFIRM_REQUIRED` | 学校要求替换另一个 WebVPN 会话。由账号本人决定是否接管 |
| `AGREEMENT_REQUIRED` | 运行 `bupt agreement` 阅读学校当前的服务协议。本人同意后在工作台确认，再重新打开模型目录 |
| `MODEL_KEY_SCOPE` / `KEY_NOT_STORED` | 分别检查模型授权，或改用当前控制器保存了完整值的 Key |
| `MODEL_KEY_REJECTED`（401） | 检查 Key 是否正确、启用，程序是否传了完整值 |
| `MODEL_ACCESS_DENIED`（403） | 检查这把 Key 的模型范围和账号可用额度 |
| `MODEL_BALANCE_INSUFFICIENT`（402） | 学校网关报告余额或可用额度不足，先查 `bupt api usage` |
| `MODEL_RATE_LIMITED`（429） | 按网关等待时间再试，并检查额度 |
| `SSH_NOT_READY` / `RELAY_REQUIRED` | 核实实例状态、SSH 路由和校外中继条件。[连接与传文件](../guide/compute/connect.md) |
| `CLEANUP_PENDING` | 作业可能已经退出，但学校侧清理待确认。核对控制器、登录状态和实例预留。[用完释放](../guide/compute/release.md) |

## 超时、断线和结果未知

| 收到了什么 | 用哪个标识继续 |
| --- | --- |
| 实例操作已经返回操作 ID | `bupt compute instance wait --operation OPERATION_ID` 等待原操作 |
| 前台 `compute job run` 提交后的等待超时，错误中有 `run_id` | 这里的 `run_id` 就是这次作业的 `JOB_ID`。用 `bupt compute job wait JOB_ID --json` 续等 |
| `SUBMISSION_UNKNOWN` 带 `idempotency_key` | 提交响应丢失。恢复连接后以相同参数、费用授权和 `--idempotency-key` 重试，让控制器匹配原提交 |
| `MODEL_RESULT_UNKNOWN` | 请求可能已到模型网关。先用 `bupt api usage` 核账。确认接受再次调用后，才在原 `api model invoke` 命令上加 `--resend-after REQUEST_ID`，采用错误提示给出的请求键 |

实例 ID 标识机器，操作 ID 标识一次生命周期操作，作业 ID 标识程序运行。错误字段 `run_id` 的含义取决于产生它的命令。[术语表](glossary.md)
