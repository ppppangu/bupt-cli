# 数据隐私、更新与卸载

`bupt` 由 GitHub 用户 `ppppangu` 个人开源维护，与北京邮电大学及「人人有算力」平台无隶属或委托关系。账号权限、价格、配额和结算均由学校平台负责。[查看项目源码](https://github.com/ppppangu/bupt-cli)

## 1. 数据与凭据存在哪里

默认安装使用**本机控制器**，所有学校会话、托管 API Key 与操作回执都保存在你自己的电脑上。如果你显式配置了远程控制器，会话与状态库则保存在所选服务器上；导出的 `.key` 文件始终写在运行 CLI 的本机。

| 数据类别 | 默认本机路径 | 说明 |
| --- | --- | --- |
| 学校会话、托管 API Key、实例终端密码 | `~/.bupt/data/credentials.db`（主密钥 `~/.bupt/data/master.key`） | 加密保存，供所选控制器读取 |
| 设备与控制器的 SSH 身份 | `~/.bupt/data/keys/` | 登录已配置实例、验证客户端身份 |
| 工作区配置与界面偏好 | `~/.bupt/config.toml`、`~/.bupt/tui.toml` | 保存 profile、控制器地址与显示偏好 |
| 资源状态、作业记录、操作回执与草稿 | `~/.bupt/state/state.db`、`~/.bupt/state/tui-drafts/` | 供重开终端后续查进度 |
| 导出的完整 API Key | `bupt api key export --file` 指定路径 | 权限自动设为 `0600`，给外部程序或客户端使用 |

* 若设置过 `XDG_CONFIG_HOME`、`XDG_STATE_HOME`、`XDG_DATA_HOME` 或自定义参数，目录按实际路径定位。
* 备份凭据库前先运行 `bupt agent stop`，并且**必须连同匹配的 `master.key` 一起备份**；丢失主密钥将无法解密已有凭据库。

## 2. 凭据流向与离线行为

* **凭据发给谁**：登录由所选控制器直接向学校 WebVPN、统一身份认证与算力门户完成。统一身份认证密码仅在本次向学校提交登录时使用，不会写入磁盘。把完整 API Key 填进第三方桌面客户端后，请求流向取决于该客户端自身配置。
* **关掉终端后会发生什么**：本机控制器会在后台持续跟踪已提交作业，并按你核对过的上限与策略执行停机、释放或续期。但如果电脑休眠或关机，需要本机向学校发起的清理和续期会推迟到唤醒后执行，尚未归还的算力在休眠期间仍然计费，唤醒后请务必核对实例预留状态。

## 3. 更新 bupt

等当前正在托管的作业结束后，按原安装方式覆盖安装即可保留配置、状态和凭据：

```sh
# 在线更新（离线安装包则在新版 ZIP 解压目录运行 sh ./install.sh）
curl -fsSL https://github.com/ppppangu/bupt-cli/releases/latest/download/install.sh | sh

# 重载控制器并确认客户端与控制器版本一致
bupt init
bupt --version
bupt agent status
```

## 4. 退出登录与彻底卸载

### 仅退出当前账号会话

1. 先下载需要的结果，结束活跃作业并归还不再使用的算力（若仍有活跃托管运行，`bupt logout` 会返回 `ACTIVE_RUNS` 拒绝退出）。
2. 运行 `bupt logout`，清除当前配置的学校会话、平台本地口令与实例终端密码。
   > 如需撤销学校服务端的一把模型 API Key，请另行执行 `bupt api key disable` 或 `delete`。

### 彻底移除本机安装

完成上面的 `bupt logout` 后，查看 `~/.bupt/state/service.json`（或初始化返回的 `recovery.uninstall`）中记录的服务信息，再按系统停止并移除服务：

* **macOS**：运行 `bupt agent stop`，然后删除记录中列出的 LaunchAgent `.plist` 文件；
* **Linux / WSL2（systemd 用户服务）**：按记录禁用并移除用户级 systemd unit 文件，随后运行 `systemctl --user daemon-reload`；
* **本机进程模式**：直接运行 `bupt agent stop`。

最后删除 `bupt` 可执行文件（默认 `~/.local/bin/bupt`）；确认已备份必要记录后，再删除 `~/.bupt/` 及你自行导出的 `.key` 文件。（注意：多个 profile 可能共用同一套目录。）

## 5. 问题反馈

CLI 或工作台遇到故障时，可用下面两条命令生成脱敏诊断与反馈模板：

```sh
bupt doctor --report
bupt feedback --template
```

发送前请**亲自检查并移除**学工号、密码、完整 API Key、令牌与二维码截图。账单、配额和权限审批问题请直接联系学校算力平台。

* 维护者邮箱：[meidici911@gmail.com](mailto:meidici911@gmail.com)
* 问题追踪：[GitHub Issues](https://github.com/ppppangu/bupt-cli/issues)
