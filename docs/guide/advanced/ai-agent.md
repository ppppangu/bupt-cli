# 让 AI 助手操作 bupt

你可以把 `bupt` 交给 **Claude Code、Codex 或 Pi** 等终端 AI 助手，让它帮你查余额、选 GPU、传代码、跑训练和看日志。整个过程中，**学校扫码认证和每一笔费用授权始终由你本人确认**。

**前置条件**：在助手能执行命令的环境中完成[安装与初始化](../getting-started/install.md)。

## 1. 把操作约定放进项目说明

将下面这段约定复制到项目的 `CLAUDE.md`（Claude Code）或 `AGENTS.md`（Codex）。需要说明的是，费用确认属于给助手的行为约束——登录后的 CLI 本身具备提交权限，请保持对高额操作的核对习惯。

```markdown
## 使用北邮算力平台（bupt）

- 如环境尚未安装 bupt，先提示我安装（或经我同意后执行官方安装器并运行 `bupt init`）。
- 用 `bupt help --all --json` 查命令路径，用 `bupt help <子命令> --json` 查准确参数。全程保持同一控制器和 profile。
- 登录使用 `bupt login --agent`。有 `qr_file` 时展示图片（桌面可用 `--open`；纯终端无法看图时运行 `bupt auth poll --agent --output table` 打印字符码），按 `poll_after_ms` 间隔调用 `bupt auth poll --agent`。仅当同时出现 `stage=complete` 与 `state=authenticated` 时才继续。如提示接管已有 WebVPN 会话，先征得我同意。
- 创建实例、恢复算力或自动开新实例跑作业前，必须先用相同参数加 `--dry-run`。把规格、学校日价、运行时限和清理策略发给我，等我明确同意后再按授权日价提交。
- 在已有实例跑作业也先预览，说明沿用的时限和清理策略。调用模型前先用 `bupt api model show MODEL_ID` 查单价并用 `--dry-run` 预览输入，等我同意后再发。
- 长耗时任务使用 `bupt compute job run --instance NAME --detach --output id -- COMMAND`，保存实例名、操作 ID 和作业 ID；断线后使用原回执续查。
- 训练前明确权重保存方案：若作业结束后会自动释放，需写入持久存储，或先与我约定 `--cleanup none` 并在手动下载验证后再执行 `stop` 与 `release`。
- 遇 `SUBMISSION_UNKNOWN` 时沿用原参数、费用授权和 `idempotency_key` 重试；遇 `MODEL_RESULT_UNKNOWN` 时先查 `bupt api usage` 再让我决定是否重发。
```

## 2. 助手登录时会发生什么

1. 助手执行 `bupt login --agent`，命令立即返回当前阶段 JSON，其中 `qr_file` 指向运行 CLI 那台机器上的私有 PNG（权限 `0600`，后续会自动清理）。
2. 你看到二维码后用手机扫码确认；如果当前阶段暂时没有图片，助手会按 `poll_after_ms` 间隔调用 `bupt auth poll --agent` 推进状态。
3. 在没有图形界面的远程终端里，可以让助手直接打印等宽字符二维码：

```sh
bupt auth poll --agent --output table
```

4. 本机有图形桌面时，也可以让助手运行 `bupt login --agent --open` 自动用系统图片查看器打开二维码。

{% hint style="warning" %}
**注意判断登录完成与保护二维码**：每次轮询退出码为 `0` 只表示成功取到了当前步骤，**登录真正完成以 `stage=complete` 且 `state=authenticated` 为准**。二维码过期后重新运行 `bupt login --agent` 获取新码；切勿把有效二维码发到公开群聊或 Issue 中。
{% endhint %}

## 3. 可以这样给助手派活

* **核对账单**：「查我最近 7 天的模型用量和 GPU 账单；如果算力分页不完整，告诉我缺了哪部分。」
* **完整训练**：「找一台我配额够用的 GPU 跑 `train.py`。先给我看报价、时限和清理策略，等我确认后再上传代码并提交后台作业；跑完取回 `checkpoints/best.pt` 核对大小后再停机释放。」
* **生成调用代码**：「列出当前可用的对话模型和单价，帮我写一段调用示例给我看，先不要真正发请求扣费。」

如果助手在拿到操作 ID 或作业 ID 后中断对话，你可以直接把 ID 交给新对话，或参照[错误码与断线恢复](../reference/errors.md)自行续查。
