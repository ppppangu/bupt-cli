# 让 AI 助手帮你管服务器

让 Claude Code、Codex 或 Pi 帮你查实例、传代码、跑实验和跟踪结果。先在助手能运行命令的环境[安装 bupt 并设置工作区](../quickstart/install.md)。你用手机完成学校认证，并决定每次资源和费用授权。

## 把操作约定交给助手

将下面这段加入项目的 `AGENTS.md`（Codex）或 `CLAUDE.md`（Claude Code）。其中的费用确认是你给助手的约定，登录后的 CLI 有权限执行实际提交。

```markdown
## 使用北邮算力平台

- 环境中还没有 bupt 时，用发行安装器 `curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh`。新终端中运行 `bupt --version`，首次通过 `bupt init` 设置工作区。
- 用 `bupt help --all --json` 查命令索引，用 `bupt help compute job run --json` 等命令查实际参数。全程使用同一控制器和 profile。
- 登录用 `bupt login --agent`。出现 `qr_file` 就展示图片，按 `poll_after_ms` 的毫秒间隔执行 `bupt auth poll --agent`。同时出现 `stage=complete` 和 `state=authenticated` 才开始操作。若提示替换已有 WebVPN 会话，先让我决定。
- 创建、重新分配算力或用新实例跑作业，先用相同参数加 `--dry-run`。把规格、学校日价、运行时限和清理策略发给我，等我明确同意后再按授权日价提交。
- 在已有实例跑作业也先预览，告诉我会沿用的时限、预留和清理策略。调用模型前，用 `bupt api model show MODEL_ID` 查单价，用 `--dry-run` 预览本次输入，等我同意后再发送。
- 长任务用 `bupt compute job run --instance NAME --detach --output id -- COMMAND`。记录实例、操作 ID 和作业 ID。失去连接时用原回执查询。
- 训练前安排结果保存。若作业结束会自动停机，在结束前把结果写入持久存储，或先跟我约定手动清理。手动停机前先下载并核实结果文件，释放后再查计算预留。
- 返回 `SUBMISSION_UNKNOWN` 时沿用原参数、费用授权和 `idempotency_key`。模型返回 `MODEL_RESULT_UNKNOWN` 时先查用量，再让我决定是否重发。
```

<!-- 【动图：助手展示模拟 GPU 报价和时限，等待用户确认，再提交并保存操作 ID】 -->

## 登录时会看到什么

助手先运行 `bupt login --agent`。`qr_file` 指向运行 CLI 那台机器上的 PNG。码变了就展示新图并按手机提示确认，暂时没有二维码时按返回的间隔继续轮询。本机有桌面时可用 `bupt login --agent --open`。在远程终端可以显示字符码。

```sh
bupt auth poll --agent --output table
```

二维码过期后再运行 `bupt login --agent` 取新码。每次轮询的退出码只表示是否拿到当前步骤，登录完成要看 `stage` 和 `state`。不要把当前有效的码发到公开聊天或反馈里。

## 可以这样交代任务

- 「查我最近七天的模型用量和 GPU 账单。如果数据不完整，告诉我缺哪一部分。」
- 「找一台配额够用的 GPU 跑 `train.py`。先给我报价和时限，等我确认，再上传项目并提交后台作业。取回 `checkpoints/best.pt` 后再释放。」
- 「列出能用的对话模型，生成一个 Python 示例。生成后把代码给我看，先别发送模型请求。」

如果助手拿到 ID 后断开，可按[错误码里的回执说明](../reference/errors.md)续查。后台程序的执行和清理行为见[后台作业与日志](../guide/compute/jobs.md)。
