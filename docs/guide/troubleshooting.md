---
description: "卡住了来这里找。"
---

# 常见问题

## 找不到 bupt 命令

开新终端再试。还是不行就直接跑 `~/.local/bin/bupt tui`。自定义了安装目录的换成实际路径。

## 提示 AGENT_NOT_RUNNING

这个 agent 不是 AI agent，是 bupt 的本机控制器。打开 `bupt tui`，选「首次设置这台电脑」或「启动本机控制器」。没有 systemd 的 Linux / WSL2 选「作为本机进程启动」。装完用 `bupt agent status` 确认。

## 二维码扫不过去

分清是 WebVPN 还是统一身份认证的码，每一步要在手机上确认。码过期了重新 `bupt login`，AI agent 场景加 `--agent`。学校提示要替换另一个会话的，自己决定。

## SSH 连不上

1. `bupt compute instance show lab`，确认实例状态。
2. 还在准备 SSH：`bupt compute instance wait lab`，等它好。提示要终端密码就跑 `bupt auth access`。
3. 实例在跑但缺 SSH 路由：`bupt compute instance prepare-ssh lab`，然后 `bupt ssh lab`。

把 `lab` 换成你的实例名。

## 终端断开了怎么办

本地终端断了，远端的作业不会停。关键是拿对 ID 去续查：

- **操作 ID**（创建、停止、释放等操作返回的）：`bupt compute instance wait --operation 操作ID`
- **作业 ID**：`bupt compute job show JOB_ID`，或 `bupt compute job wait JOB_ID` 续等

同一台机器可能操作过好几次，要用当时那次操作返回的 ID，不能随便拿一个。

其他情况：

| 碰到什么 | 怎么办 |
| --- | --- |
| 超时报错带 `run_id` | `bupt compute job wait JOB_ID --json` |
| 报 `SUBMISSION_UNKNOWN` | 记下 `idempotency_key`，网络恢复后原参数加 `--idempotency-key` 重试 |
| 模型报 `MODEL_RESULT_UNKNOWN` | `bupt api usage` 看看扣没扣，再决定要不要重发 |
| 退出码 2 + `USAGE` 错误 | 参数写错了，查帮助改 |

脚本里要分开读 stdout（结果）、stderr（诊断）和退出码。花钱的操作先 `--dry-run` 估价。更多脚本用法见 [docs/usage.md](https://github.com/ppppangu/bupt-cli/blob/main/docs/usage.md#用脚本提交作业)。

## 反馈

`bupt feedback --template` 生成反馈模板，`bupt doctor --report` 生成脱敏诊断。发之前去掉密码、Key 和令牌。
