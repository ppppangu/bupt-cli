---
description: "安装 bupt，登录校园账号。"
---

# 安装与登录

macOS、Linux 或 WSL2 终端里运行（x86_64 和 arm64 都支持）：

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```

装完开一个**新终端**，运行 `bupt tui` 打开工作台。

第一次打开会引导你创建工作区，然后扫码登录北邮账号。准备好手机，按屏幕提示扫 WebVPN 码和统一身份认证码，每一步在手机上确认。之前登录过的话会自动跳过。

登录之后能看到主界面：

![工作台主界面](.gitbook/assets/workbench.png)

学校的算力平台提供两种东西：

- **模型 API** — 学校部署好的大模型，你发请求、它回复，按调用计费。主界面按 **R** 进入。
- **GPU 实例** — 一台带 GPU 的远程服务器，SSH 进去跑自己的代码，按时长计费。按 **S** 进入。

<table data-view="cards">
  <thead><tr><th></th><th></th><th data-hidden data-card-target data-type="content-ref"></th></tr></thead>
  <tbody>
    <tr><td><strong>调模型</strong></td><td>发一条消息试试，然后接进自己的程序。</td><td><a href="models.md">调模型</a></td></tr>
    <tr><td><strong>用 GPU 跑代码</strong></td><td>申请一台机器，SSH 上去跑自己的脚本。</td><td><a href="gpu.md">用 GPU 跑代码</a></td></tr>
  </tbody>
</table>

如果是让 AI agent（Claude Code、Codex 之类）帮你操作，看[给 AI agent 用](agents.md)。

<details>
<summary>找不到命令 / 离线安装</summary>

新终端还是找不到 `bupt`？直接运行 `~/.local/bin/bupt tui`。

离线 ZIP 包：解压后进目录，运行 `sh ./install.sh`。

WSL2 和 Linux 一样装。首次设置提示无法启动用户服务时，选「作为本机进程启动」。

</details>
