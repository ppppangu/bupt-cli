# 安装与登录

本页包含安装 `bupt`、启动本机控制器和登录学校账号三个步骤。如还不清楚校外网络和免费额度规则，建议先看[开始前：额度与网络](prerequisites.md)。

## 1. 安装 bupt

{% tabs %}
{% tab title="macOS / Linux" %}
在终端执行官方安装脚本，会自动匹配系统架构并校验 SHA-256：

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="Windows（WSL2）" %}
先确保已安装 WSL2 Linux 发行版（参考[微软 WSL 安装文档](https://learn.microsoft.com/zh-cn/windows/wsl/install)），打开 WSL2 终端运行同一条安装命令：

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="离线 ZIP 安装" %}
无法直接访问 GitHub 时，在[发行页](https://github.com/ppppangu/bupt-cli/releases/latest)下载对应版本的 `bupt-版本号.zip`（内含全平台二进制），拷贝到目标电脑完整解压，进入包含 `install.sh` 的目录运行：

```sh
sh ./install.sh
```
{% endtab %}
{% endtabs %}

安装器默认把程序装到 `~/.local/bin/bupt` 并自动配置常见 shell 的 `PATH`。**打开一个新终端**检查版本：

```sh
bupt --version
```

若提示 `command not found`，先用 `~/.local/bin/bupt --version` 确认文件存在，再将 `~/.local/bin` 加入你的 shell `PATH`（当前终端可临时运行 `export PATH="$HOME/.local/bin:$PATH"`）。

## 2. 初始化工作区并登录

首次使用需要创建本地工作区（默认在 `~/.bupt/`）、启动本机控制器，然后用校园账号完成认证。

{% tabs %}
{% tab title="工作台（推荐新手）" %}
运行全屏工作台：

```sh
bupt tui
```

1. 在首页选择**「首次设置这台电脑」**，创建个人工作区并启动控制器。
   * 如果在 Linux 或 WSL2 中提示用户级服务不可用，选择**「作为本机进程启动」**即可（电脑重启后再回到此处启动）。
2. 选择**「登录学校账号」**，按界面提示扫码：
   * 校外网络且 WebVPN 会话未建立时，先用绑定企业微信的微信扫描 WebVPN 二维码；
   * 随后按提示完成学校统一身份认证（已有效的阶段会自动跳过）。
3. 回到界面看到顶栏显示 `算力平台 已登录`，即可按 **`1`–`5`** 切换顶层工作区（`1 模型`、`2 实例与作业`、`3 存储与资源`、`4 账单`、`5 账户`），或按 **`Ctrl+K`** 打开全局命令面板直达功能。

![登录后的工作台首页](../.gitbook/assets/workbench.png)
{% endtab %}

{% tab title="命令行" %}
依次初始化工作区、启动控制器并登录：

```sh
bupt init
bupt login
bupt auth status
```

* 默认使用手机扫码完成统一身份认证。如果想在第二步改用学工号和密码，可运行：

```sh
bupt login --sso-password --username YOUR_CAMPUS_ID
```

* Linux / WSL2 若无用户级 systemd，可改用 `bupt init --install=false` 启动独立后台进程，或 `bupt init --foreground` 在当前终端前台运行。
{% endtab %}
{% endtabs %}

## 3. 登录常见情况速查

* **换网络或会话过期**：重新运行 `bupt login` 即可刷新会话，不会清除已保存的 Key 或作业记录。
* **首次使用提示 `AGREEMENT_REQUIRED`**：运行 `bupt agreement` 阅读学校当前服务协议，确认后在工作台同意，或运行 `bupt agreement accept 协议ID --confirm 协议ID`。
* **提示 `AUTH_CONFIRM_REQUIRED`**：说明你的账号在另一处有活跃 WebVPN 会话。确认由本人接管后，再运行 `bupt auth confirm --take-over`。

> 需要更新版本或彻底卸载本机控制器与数据目录时，见[数据隐私、更新与卸载](../account/privacy.md)。

---

**下一步**：按需要选一篇继续：
* 调用大模型或接入代码 / 聊天客户端 → [快速开始：调用模型](quickstart-model.md)
* 申请 GPU、连 SSH 跑代码 → [快速开始：跑通 GPU](quickstart-gpu.md)
