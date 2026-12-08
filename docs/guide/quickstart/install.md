# 安装与登录

准备一台 macOS、Linux 或装有 WSL2 的 Windows 电脑，以及能完成学校认证的手机。发布包提供 x86_64 和 arm64 两种架构。校外 WebVPN 提示使用已绑定学校企业微信的微信扫码。[北邮 WebVPN 登录说明](https://webvpn.bupt.edu.cn/)

## 1. 安装 bupt

{% tabs %}
{% tab title="macOS / Linux" %}
在终端运行安装器。

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="Windows（WSL2）" %}
打开 WSL2 的 Linux 终端，运行同一条安装命令。还没配置 WSL2 时，先按微软的说明安装 Linux 发行版。[安装 WSL](https://learn.microsoft.com/zh-cn/windows/wsl/install)

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="离线 ZIP" %}
从发行页下载 `bupt-版本号.zip`（包含预编译程序），也可以从能访问 GitHub 的电脑拷贝整包。在目标电脑完整解压，进入含 `install.sh` 的目录后运行下面的命令。[下载正式发行包](https://github.com/ppppangu/bupt-cli/releases/latest)

```sh
sh ./install.sh
```
{% endtab %}
{% endtabs %}

打开一个**新终端**确认安装。

```sh
bupt --version
```

默认位置是 `~/.local/bin/bupt`。若终端提示 `command not found`，先用 `~/.local/bin/bupt --version` 验证，再运行 `export PATH="$HOME/.local/bin:$PATH"` 让当前终端找到它。自定义过安装目录时换成实际路径。

<!-- 【动图：在干净的终端安装，重新打开终端并检查版本】 -->

## 2. 设置工作区，用手机登录

```sh
bupt tui
```

1. 首页选择「首次设置这台电脑」，创建个人工作区并启动控制器。Linux 或 WSL2 提示用户服务不可用时，选「作为本机进程启动」。系统重启后可回到这里再次启动。
2. 选择「登录学校账号」。校外 WebVPN 会话过期时，先扫 WebVPN 码，再按提示完成统一身份认证。每个阶段按手机提示确认，仍有效的阶段会跳过。
3. 回到首页，按 **R** 查看模型，**S** 查看 GPU 实例，**U** 查看用量。也可以运行 `bupt auth status` 核对当前登录状态。更换网络出口或学校会话过期后，用 `bupt login` 重新认证。

<!-- 【截图：首次设置及用户服务不可用时的本机进程入口】 -->
<!-- 【截图：WebVPN 和统一认证两个扫码阶段的标题，遮盖完整二维码和账号】 -->

![登录后的工作台首页](../.gitbook/assets/workbench.png)

只用命令行时，先运行 `bupt init`，再运行 `bupt login`。已有工作区、只需扫码时，直接运行登录命令。

## 更新或卸载

**更新。** 等正在托管的任务结束后，重新运行在线安装命令，或在新版 ZIP 的解压目录运行 `sh ./install.sh`。再运行 `bupt init`，用 `bupt --version` 和 `bupt agent status` 检查客户端和控制器。

**卸载本机安装。** 先处理实例和作业，再运行 `bupt logout`。初始化结果的 `recovery.uninstall` 给出本次安装的卸载步骤，默认工作区的服务记录在 `~/.bupt/state/service.json`。

- 在 macOS 上，运行 `bupt agent stop`，再移除记录中列出的 LaunchAgent 文件。
- 在 Linux 或 WSL2 的用户服务模式下，按记录禁用用户级 systemd 服务，移除对应 unit 后运行 `systemctl --user daemon-reload`。
- 使用本机进程模式时，运行 `bupt agent stop`。

最后移除实际安装的 `bupt` 可执行文件。若还需要清除登录记录和私钥，请按实际工作区路径核对。[工作区数据和导出文件](../about/privacy.md)

接下来可以[调通第一个模型](first-model.md)或[跑通第一台 GPU](first-gpu.md)。安装或扫码遇到问题时看[常见问题](../faq.md)。
