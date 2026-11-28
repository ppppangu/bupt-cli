---
description: "让 Claude Code、Codex 这类 AI 助手用 bupt。"
---

# 给 AI agent 用

这里说的 agent 是 Claude Code、Codex、Pi 这类帮你敲命令的 AI 助手。它用的是同一个 `bupt`，但登录仍然要你本人扫码——AI 没法替你决定花钱的事。

先按[安装与登录](README.md)把 bupt 装好。纯命令行环境也可以用 `bupt init` 设置。

## 登录

让 agent 运行：

```sh
bupt login --agent
```

返回 JSON。agent 按内容往下走：

1. 看到 `qr_file`：把这个 PNG 展示给你扫。远程终端没法显图的话，用 `bupt auth poll --agent --output table` 显示字符二维码，本机有桌面可以加 `--open` 直接打开图片。
2. 按 `poll_after_ms` 给的间隔跑 `bupt auth poll --agent`，轮询状态。图片路径变了就展示新的码。
3. 同时出现 `stage=complete` 和 `state=authenticated` 才算登录成功。码过期就重新 `bupt login --agent`。

## 查东西

登录后 agent 可以直接跑这些：

```sh
bupt api model --output id          # 列模型 ID，每行一个
bupt compute instance --json        # 列算力实例
bupt help --all --json              # 命令索引
bupt help compute job run --json    # 某条命令的详细用法
```

涉及花钱的操作（创建实例、提交作业），让 agent 先用 `--dry-run` 报价，你确认后再执行。连接断了或结果不明，看[常见问题](troubleshooting.md#终端断开了怎么办)。
