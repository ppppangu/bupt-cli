# 命令速查

打开全屏工作台运行 `bupt tui`（也可直达 `bupt tui api` 或 `bupt tui compute`）。查看任意子命令的准确参数运行 `bupt help <命令路径> --json`，例如 `bupt help compute instance create --json`。

> 开启终端自动补全可加载 `bupt completion zsh`、`bupt completion bash` 或 `bupt completion fish` 生成的脚本。

## 安装、登录与维护

| 命令 | 用途 |
| --- | --- |
| `bupt --version` / `bupt init` | 查看版本、初始化工作区并启动控制器 |
| `bupt login` / `bupt logout` | 扫码登录（加 `--sso-password` 用账号密码）或退出当前会话 |
| `bupt login --agent` / `bupt auth poll --agent --wait-change 15s` | AI 助手专用的扫码步骤与短时等待轮询 |
| `bupt help --agent` | 一次输出 AI 助手精简语义命令目录与安全标签（JSON） |
| `bupt skill install --claude --codex` / `bupt skill print` | 一键安装或导出官方 Claude Code / Codex / Agent Skills 规范（支持 `--global`） |
| `bupt mcp` / `bupt mcp --read-only` / `bupt mcp --list-tools` | 启动 stdio MCP Server（或查看暴露的核心工具列表） |
| `bupt config set agent_guard.max_points_per_day 20` / `bupt agent reload` | 配置控制器级硬预算护栏并热加载生效 |
| `bupt auth status` / `bupt agent status` | 检查学校认证与控制器运行状态 |
| `bupt auth confirm --take-over` | 显式确认接管学校提示的另一处 WebVPN 会话 |
| `bupt agreement` | 查看学校服务协议（`agreement accept ID --confirm ID` 确认） |
| `bupt doctor --report` / `bupt feedback --template` | 生成脱敏诊断报告或问题反馈模板 |

## 模型 API

| 命令 | 用途 |
| --- | --- |
| `bupt tui api` | 打开大模型 API 工作台（API 密钥、接入代码、模型与价格、对话调试与排行榜） |
| `bupt api model` / `bupt api model show MODEL_ID` | 查看模型列表、类型、上下文与单价 |
| `bupt api guide` | 查看学校模型网关 Base URL |
| `bupt api key create NAME --model MODEL_ID` | 创建限定模型范围的 API Key |
| `bupt api key` / `bupt api key show KEY_ID` | 查看 Key ID、启用状态、模型范围与保管状态 |
| `bupt api key export KEY_ID --file PATH` | 导出完整 API Key 到 `0600` 私有新文件（`-` 输出到管道） |
| `bupt api key disable KEY_ID` / `enable KEY_ID` | 临时停用或恢复 Key |
| `bupt api key delete KEY_ID --confirm KEY_ID` | 永久删除 Key |
| `bupt api model invoke MODEL_ID --key KEY_ID --text '...'` | 直接发送模型请求（向量可多传 `--text`，重排用 `--query`/`--document`） |
| `bupt api model example MODEL_ID --format python` | 生成不扣费的调用示例（`python`/`curl`/`json`/`bupt`） |

## GPU 实例、连接与文件

| 命令 | 用途 |
| --- | --- |
| `bupt tui compute` / `bupt compute pools` | 打开算力工作台（我的服务器 / 算力池 / 机型与报价 / 后台任务 / 配额与配置）、查学校实时算力池负载与排队 |
| `bupt compute catalog` / `bupt compute quota` | 查可用模板与个人配额 |
| `bupt compute preset set NAME --spec SPEC_ID --max-runtime 2h` | 保存常用规格与运行策略预设（`preset use NAME` 设为默认） |
| `bupt compute instance create NAME --spec SPEC_ID --max-runtime 2h --dry-run` | 预览规格与学校日价（正式提交加 `--max-points-per-day RATE`） |
| `bupt compute instance` / `bupt compute instance show NAME` | 查看实例列表、状态、预留与详情 |
| `bupt compute instance wait NAME` | 等待实例启动并通过 SSH 验证 |
| `bupt compute instance wait --operation OPERATION_ID` | 按操作回执 ID 续等创建/启停/释放进度 |
| `bupt auth access` / `bupt compute instance prepare-ssh NAME` | 保存实例终端密码，或为运行中实例修复 SSH 路由 |
| `bupt ssh NAME` / `bupt ssh NAME --session work --reconnect` | 进入远端终端，或连接可断线重连的 `tmux` 会话 |
| `bupt exec NAME -- nvidia-smi` | 在实例上执行单条命令并透传输出与退出码 |
| `bupt ssh-config install NAME --alias bupt-lab` | 写入受管 OpenSSH 配置供 VS Code Remote-SSH 使用 |
| `bupt forward NAME 8888 --local 127.0.0.1:18888` | 安全转发实例端口到本机回环地址（Jupyter / TensorBoard） |
| `bupt cp SRC DST` / `bupt cp -r SRC DST` / `bupt sftp NAME` | 传输文件或目录（远端写作 `NAME:路径`），或打开 SFTP |
| `bupt compute storage stores` / `push` / `pull` | 管理学校持久存储空间与断点续传大文件 |
| `bupt compute instance stop NAME --wait` | 停机（**保留计算预留，继续计费**） |
| `bupt compute instance release NAME --wait` | 归还计算预留（**停止计算计费**，磁盘保留在回收站） |
| `bupt compute instance restore NAME --max-runtime 2h --dry-run` | 从回收站重新核价分配算力（分配后 `start` 启动） |
| `bupt compute instance delete NAME --confirm INSTANCE_ID --wait` | 永久删除已释放实例及其实例磁盘 |

## 后台作业与托管周期

| 命令 | 用途 |
| --- | --- |
| `bupt compute job run --instance NAME --detach --output id -- CMD` | 提交后台作业并输出作业 ID |
| `bupt compute job ls` / `show JOB_ID` / `logs JOB_ID --follow` | 找回作业 ID、查状态与实时跟踪日志 |
| `bupt compute job wait JOB_ID --json` / `cancel JOB_ID` | 等待作业结束或主动取消 |
| `bupt compute lease status NAME` / `lease set NAME --max-runtime 6h` | 查看当前托管周期、修改总上限或清理策略 |
| `bupt compute lease renew NAME --duration 2h --reason '...'` | 向学校提交延长运行时间的续期申请 |
| `bupt compute lease end NAME --cleanup release --wait` | 主动温和结束托管周期并释放算力 |

## 账单与全局脚本选项

| 命令或选项 | 用途 |
| --- | --- |
| `bupt usage --days 7` / `bupt api usage --field balance` | 查看汇总账单、读取模型余额 |
| `bupt compute usage --page 1` / `storage` / `history` | 查看实例账单、存储详单与账户流水 |
| `--json` / `--jsonl` / `--output id` / `--output table` | 选择结构化输出格式（互斥；诊断与报错始终走 stderr） |
| `--dry-run` / `--max-points-per-day RATE` | 预览操作及学校估价；正式提交时授权最高日价上限 |
| `--wait` / `--non-interactive` / `--idempotency-key KEY` | 等待操作完成、禁止交互提问、绑定幂等重试请求键 |
| `-p, --profile NAME` / `--controller URL` | 指定账号 profile 或控制器地址 |

详细脚本与 CI 契约见[脚本、CI 与远程控制器](../advanced/automation.md)，报错恢复见[错误码与断线恢复](errors.md)。

<details>
<summary>展开此版本的全部命令路径</summary>

```text
bupt account
bupt admin
bupt admin approve
bupt admin cluster
bupt admin portal
bupt admin quota
bupt admin quota set
bupt admin quota show
bupt admin reject
bupt admin request
bupt admin usage
bupt admin user
bupt agent
bupt agent install
bupt agent reload
bupt agent run
bupt agent status
bupt agent stop
bupt agreement
bupt agreement accept
bupt api
bupt api guide
bupt api key
bupt api key create
bupt api key delete
bupt api key disable
bupt api key enable
bupt api key export
bupt api key ls
bupt api key show
bupt api leaderboard
bupt api leaderboard display
bupt api leaderboard display set
bupt api model
bupt api model example
bupt api model invoke
bupt api model ls
bupt api model show
bupt api usage
bupt auth
bupt auth access
bupt auth captcha
bupt auth confirm
bupt auth device
bupt auth info
bupt auth poll
bupt auth probe
bupt auth refresh
bupt auth setup
bupt auth status
bupt client
bupt client key
bupt client key generate
bupt client key import
bupt client key ls
bupt client key revoke
bupt client ls
bupt client register
bupt client revoke
bupt cluster
bupt cluster partition
bupt cluster show
bupt completion
bupt compute
bupt compute audit
bupt compute audit ls
bupt compute catalog
bupt compute catalog estimate
bupt compute catalog ls
bupt compute catalog show
bupt compute dataset
bupt compute dataset show
bupt compute features
bupt compute instance
bupt compute instance adopt
bupt compute instance cancel-queue
bupt compute instance clone
bupt compute instance create
bupt compute instance delete
bupt compute instance events
bupt compute instance ls
bupt compute instance prepare-ssh
bupt compute instance release
bupt compute instance resize
bupt compute instance restart
bupt compute instance restore
bupt compute instance show
bupt compute instance start
bupt compute instance stop
bupt compute instance wait
bupt compute job
bupt compute job attach
bupt compute job cancel
bupt compute job logs
bupt compute job ls
bupt compute job run
bupt compute job show
bupt compute job update
bupt compute job wait
bupt compute lease
bupt compute lease end
bupt compute lease ls
bupt compute lease renew
bupt compute lease set
bupt compute lease status
bupt compute lease wait
bupt compute llm
bupt compute llm key
bupt compute llm model
bupt compute llm spend
bupt compute notice
bupt compute notice show
bupt compute pools
bupt compute preset
bupt compute preset ls
bupt compute preset rm
bupt compute preset set
bupt compute preset show
bupt compute preset use
bupt compute quota
bupt compute quota request
bupt compute request
bupt compute scheduler
bupt compute scheduler job
bupt compute scheduler job logs
bupt compute scheduler job ls
bupt compute scheduler job show
bupt compute scheduler request
bupt compute scheduler request show
bupt compute scheduler template
bupt compute scheduler template show
bupt compute service
bupt compute service add
bupt compute service delete
bupt compute service ls
bupt compute snapshot
bupt compute snapshot create
bupt compute snapshot delete
bupt compute snapshot ls
bupt compute snapshot restore
bupt compute storage
bupt compute storage ls
bupt compute storage mkdir
bupt compute storage pull
bupt compute storage push
bupt compute storage rename
bupt compute storage rm
bupt compute storage stores
bupt compute task
bupt compute task ls
bupt compute task show
bupt compute task wait
bupt compute usage
bupt compute usage account
bupt compute usage history
bupt compute usage hpc
bupt compute usage prepayment
bupt compute usage storage
bupt config
bupt config explain
bupt config get
bupt config set
bupt config unset
bupt config validate
bupt console
bupt cp
bupt doctor
bupt exec
bupt feedback
bupt forward
bupt help
bupt init
bupt login
bupt logout
bupt mcp
bupt news
bupt news read
bupt news show
bupt profile
bupt profile add
bupt profile ls
bupt profile show
bupt profile use
bupt project
bupt project show
bupt proxy
bupt remote
bupt remote catalog
bupt remote catalog show
bupt remote instance
bupt remote instance show
bupt remote order
bupt remote order cancel
bupt remote order create
bupt remote order payment-code
bupt remote order renew
bupt remote order show
bupt sftp
bupt skill
bupt skill install
bupt skill print
bupt ssh
bupt ssh-config
bupt ssh-config export
bupt ssh-config install
bupt status
bupt tui
bupt usage
bupt version
```

</details>
