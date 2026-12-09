# 错误码与断线恢复

终端报错的 `BUPT[CODE]` 或 JSON 输出中的 `error.code` 指明了具体失败原因。编写脚本时，请分别读取 stdout、stderr 和进程退出码；收到任何回执 ID 时，先保存 ID 再决定下一步。

## 1. 进程退出码

| 退出码 | 含义 |
| --- | --- |
| `0` | 命令成功。注意：后台提交成功仅代表拿到回执，`auth poll` 成功仅代表取到当前登录步骤 |
| `1` | 本地操作失败、控制器错误或 RPC 超时，按 stderr 中的错误码处理 |
| `2` | CLI 用法或参数错误（通常为 `USAGE`），用 `bupt help <子命令>` 核对 |
| `124` | 托管作业达到运行上限（`JOB_DEADLINE`）；注意远端程序自身也可能返回 `124` |
| `130` | 等待被 `Ctrl+C` 中断，或作业被取消，请核对实际状态 |

> `bupt exec` 会原样透传远端程序的退出码和 stderr；托管作业如果已有非零程序退出码也会优先返回它。因此退出码 `1` 或 `2` 也有可能来自你的训练脚本本身。

## 2. 常见错误码速查

| 错误码 | 原因与处理方式 |
| --- | --- |
| `AGENT_NOT_RUNNING` | 本机控制器未运行。打开 `bupt tui` 选「启动本机控制器」（无用户级 systemd 的 Linux/WSL2 选「作为本机进程启动」），或命令行运行 `bupt init` / `bupt agent status` |
| `GATEWAY_AUTH_EXPIRED` | WebVPN 或学校会话过期。运行 `bupt login` 重新认证，再用原回执 ID 续查 |
| `AUTH_CONFIRM_REQUIRED` | 学校要求确认是否接管另一处活跃的 WebVPN 会话。仅在本人确认后运行 `bupt auth confirm --take-over` |
| `AGREEMENT_REQUIRED` | 需要确认学校最新版服务协议。运行 `bupt agreement` 阅读后在工作台同意，或运行 `bupt agreement accept ID --confirm ID` |
| `ACTIVE_RUNS` | 退出登录时存在活跃托管实例或作业。先完成或归还算力后再执行 `bupt logout` |
| `MODEL_KEY_SCOPE` / `KEY_NOT_STORED` | Key 未授权目标模型、已停用，或当前控制器未保管该 Key 的完整值（多见于网页端创建的 Key）。详见[API Key 管理](../api/keys.md) |
| `MODEL_KEY_REJECTED`（401） | 网关拒绝 Key。检查是否误填了 `KEY_ID` 而非导出后的完整 Key，以及 Key 是否启用 |
| `MODEL_ACCESS_DENIED`（403） | 检查该 Key 是否勾选了目标模型，以及账号配额权限 |
| `MODEL_BALANCE_INSUFFICIENT`（402） | 模型账户余额不足。运行 `bupt api usage --field balance` 核对并按[余额、账单与续用申请](../account/billing.md)续用 |
| `MODEL_RATE_LIMITED`（429） | 触发网关限流，按返回的等待时间退避重试 |
| `COST_AUTH_REQUIRED` / `COST_LIMIT_EXCEEDED` | 创建或恢复算力缺少 `--max-points-per-day RATE`，或学校最新日价高于授权上限。重新 `--dry-run` 核价后再提交 |
| `GUARD_COST_LIMIT_EXCEEDED` / `GUARD_RUNTIME_LIMIT_EXCEEDED` / `GUARD_AUTO_RENEW_FORBIDDEN` | 触发 `~/.bupt/config.toml` 中的 `[agent_guard]` 控制器硬护栏拦截。降低申请规格/时限，或由本人调整 `[agent_guard]` 后运行 `bupt agent reload` |
| `SSH_NOT_READY` / `RELAY_REQUIRED` | 实例尚未完成 SSH 准备、缺少终端密码或校外缺少直连/中继通路。详见[连接、端口转发与文件传输](../compute/connect-and-files.md#连不上时怎么排查) |
| `CLEANUP_PENDING` | 作业可能已退出，但学校侧停机/释放尚未确认。检查控制器在线、登录有效并用原操作 ID 续等，直到预留状态确认为 `false` |

## 3. 超时、断线与结果未知怎么恢复

遇到网络抖动、关错终端或请求超时时，**不要盲目重新提交**（以免重复开卡或重复扣费），按收到的回执标识对照恢复：

| 遇到了什么情况 | 正确的恢复方式 |
| --- | --- |
| 实例创建/启停/释放已返回**操作 ID** | 用原回执续等：`bupt compute instance wait --operation OPERATION_ID`，并用 `bupt compute instance show NAME` 核实 |
| 前台 `compute job run` 提交后等待超时，报错中给出 `run_id` | 该 `run_id` 即本次作业的 `JOB_ID`。运行 `bupt compute job wait JOB_ID --json` 续等 |
| 提交变更返回 `SUBMISSION_UNKNOWN` 并附带 `idempotency_key` | 响应在半路丢失，控制器不确定是否送达。恢复网络后**沿用原参数、原日价授权和 `--idempotency-key`** 重试，控制器会自动去重匹配原提交 |
| 模型调用返回 `MODEL_RESULT_UNKNOWN` | 请求可能已到达模型网关并扣费。先运行 `bupt api usage` 核对账单；确认接受再次调用后，在原 `bupt api model invoke` 命令中显式加 `--resend-after REQUEST_ID`（填入错误给出的请求编号）重发 |

> **提示**：错误字段 `run_id` 的语义随来源命令而定——实例生命周期命令对应托管周期，作业命令对应作业 ID。概念区分见[术语表](glossary.md)。
