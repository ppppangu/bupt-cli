# 个人项目与隐私

bupt 由 GitHub 用户 `ppppangu` 个人维护，与北京邮电大学及「人人有算力」平台无隶属或委托关系。学校负责账号权限、价格、配额和结算。[项目源码](https://github.com/ppppangu/bupt-cli)

## 数据存在哪里

默认安装使用本机控制器。配置了远程控制器时，学校会话、控制器托管的 Key 和操作回执保存在所选服务器上。导出文件则写在运行 CLI 的电脑上。

| 内容 | 默认本机位置 | 用途 |
| --- | --- | --- |
| 学校会话、已托管的 API Key、显式保存的实例终端密码 | `~/.bupt/data/credentials.db`，主密钥在 `~/.bupt/data/master.key` | 加密保存凭据，供所选控制器取用 |
| 设备和控制器的 SSH 身份 | `~/.bupt/data/keys/` | 登录已配置的实例、验证设备身份 |
| 工作区和界面偏好 | `~/.bupt/config.toml`、`~/.bupt/tui.toml` | 记住配置、控制器和显示选项 |
| 资源状态、作业及操作回执 | `~/.bupt/state/state.db` | 重开终端后续查进度 |
| 导出的完整 API Key | `bupt api key export` 的 `--file` 路径 | 给自己的程序或第三方工具使用，文件权限为 `0600` |

如果设置过 `XDG_CONFIG_HOME`、`XDG_STATE_HOME`、`XDG_DATA_HOME` 或自定义目录，按实际路径查找。备份凭据库时要连同匹配的主密钥一起保存。统一身份认证密码仅用于本次向学校提交登录。工作台生成的 Python 和 curl 示例从环境变量读取模型 Key。[凭据与控制器配置](https://github.com/ppppangu/bupt-cli/blob/main/docs/usage.md)

## 凭据会发给谁

登录由所选控制器向学校 WebVPN、统一身份认证和算力门户完成。调用模型时，控制器把本次输入和选定的 API Key 发到学校网关。选择远程控制器时，那台服务器也会接收并保管相应凭据。把 Key 导入桌面应用后，请求会经过该应用配置的服务。[第三方工具接入](../scenarios/third-party-tools.md)

## 关闭工作台后会发生什么

控制器会跟踪已经提交的作业，按你核对过的运行上限和清理策略停机、释放，或按显式授权申请续期。本机休眠会暂停需要它向学校提交的操作。尚未归还的计算资源仍然计费，恢复后要核对实例的预留状态。[后台作业与日志](../guide/compute/jobs.md)

## 退出登录和清除数据

1. 先取回结果、处理正在运行的作业并归还不再需要的算力。如果还存在活跃托管运行，`bupt logout` 会返回 `ACTIVE_RUNS`。[用完释放](../guide/compute/release.md)
2. 运行 `bupt logout` 清除当前配置的学校会话和已保存的平台本地口令、实例终端密码。要撤销学校端的一把模型 Key，需另行停用或删除它。
3. 如需从这台电脑彻底移除 bupt，先[卸载本机控制器和程序](../quickstart/install.md)。确认已备份需要的配置和回执后，再移除上表对应的 bupt 专用目录及你自己导出的 Key 文件。多个 profile 可能共用同一套目录，删除主密钥会使凭据库无法解密。

## 反馈给谁

CLI 或工作台出错时可用 `bupt feedback --template` 生成反馈正文，检查并移除学工号、Key、令牌和二维码后再发送。账单和配额问题由学校平台处理。[联系维护者](mailto:meidici911@gmail.com) · [GitHub Issues](https://github.com/ppppangu/bupt-cli/issues)
