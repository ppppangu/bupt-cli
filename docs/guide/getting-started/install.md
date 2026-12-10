# 安装与登录

装好 `bupt` 后，初始化一次本地目录并扫码登录校园账号即可使用。关于积分规则和校外 VPN 的区别，见[开始前：额度与网络](prerequisites.md)。

## 1. 安装 bupt

{% tabs %}
{% tab title="macOS / Linux" %}
执行安装脚本，会自动匹配系统架构并校验 SHA-256：

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="Windows（WSL2）" %}
先确保已安装 WSL2 Linux 发行版（参考[微软 WSL 安装文档](https://learn.microsoft.com/zh-cn/windows/wsl/install)），在 WSL2 终端运行同一条安装命令：

```sh
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh
```
{% endtab %}

{% tab title="离线 ZIP 安装" %}
无法直接访问 GitHub 时，在[发行页](https://github.com/ppppangu/bupt-cli/releases/latest)下载对应版本的 `bupt-版本号.zip`（包含全平台二进制），解压后进入有 `install.sh` 的目录运行：

```sh
sh ./install.sh
```
{% endtab %}
{% endtabs %}

安装脚本默认把程序放到 `~/.local/bin/bupt`，并自动配置常见 shell 的 `PATH`。重开一个终端检查版本：

```sh
bupt --version
```

如果提示 `command not found`，先用 `~/.local/bin/bupt --version` 确认文件存在，再把 `~/.local/bin` 加入你的 shell `PATH`（当前终端可以临时运行 `export PATH="$HOME/.local/bin:$PATH"`）。

## 2. 初始化并登录

首次使用会在 `~/.bupt/` 创建本地目录、启动本机控制器，然后用校园账号登录。

{% tabs %}
{% tab title="工作台" %}
启动全屏工作台：

```sh
bupt tui
```

1. 在首页选择**「首次设置这台电脑」**，创建本地目录并启动控制器。
   * 如果在 Linux 或 WSL2 中提示用户级服务不可用，选**「作为本机进程启动」**即可（电脑重启后再回到这里启动）。
2. 选择**「登录学校账号」**，按界面提示扫码：
   * 在校外且 WebVPN 会话未建立时，先用绑定企业微信的微信扫描 WebVPN 二维码；
   * 接着按提示完成学校统一身份认证（仍有效的阶段会自动跳过）。
3. 顶栏出现 `算力平台 已登录`（并分别展示 API 积分与算力积分）后，按 `1`–`5` 切换工作区（`1 大模型 API`、`2 算力服务器`、`3 存储资源`、`4 账单`、`5 账户管理`），用 `←/→` 或 `Tab` 切子页签，或按 `Ctrl+K` 全局搜索直达。

![登录后的工作台首页（演示数据）](../.gitbook/assets/workbench.png)
{% endtab %}

{% tab title="命令行" %}
依次初始化、启动控制器并登录：

```sh
bupt init
bupt login
bupt auth status
```

默认使用手机扫码完成统一身份认证。如果想改用学工号和密码登录，把第二步换成：

```sh
bupt login --sso-password --username YOUR_CAMPUS_ID
```

Linux / WSL2 如果没有用户级 systemd，可以改用 `bupt init --install=false` 启动后台进程，或 `bupt init --foreground` 在当前终端前台运行。
{% endtab %}
{% endtabs %}

## 3. 常见登录提示

* **换网络或会话过期**：重新运行 `bupt login` 刷新会话，不会清除已保存的 Key 或作业记录。
* **提示 `AGREEMENT_REQUIRED`**：首次使用需要确认学校最新版服务协议，运行 `bupt agreement` 查看后在工作台同意，或运行 `bupt agreement accept 协议ID --confirm 协议ID`。
* **提示 `AUTH_CONFIRM_REQUIRED`**：账号在另一处有活跃的 WebVPN 会话；确认要由当前设备接管后，运行 `bupt auth confirm --take-over`。

> 更新版本或卸载本机控制器与数据目录，见[数据隐私、更新与卸载](../account/privacy.md)。

---

下一步按需要选一篇继续：
* 调用模型或接入第三方客户端：[快速开始：调用模型](quickstart-model.md)
* 申请 GPU、连 SSH 跑代码：[快速开始：跑通 GPU](quickstart-gpu.md)
