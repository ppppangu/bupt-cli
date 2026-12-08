# 命令速查

想打开工作台就运行 `bupt tui`。想查某条命令接受哪些参数，运行 `bupt help` 加完整命令路径，例如 `bupt help compute instance create --json`。下表的 `NAME`、`KEY_ID`、`SPEC_ID`、`RATE` 和 `JOB_ID` 都要换成自己的值。

## 安装、认证与反馈

| 命令 | 用途 |
| --- | --- |
| `bupt --version` | 查看客户端版本 |
| `bupt init` | 初始化当前工作区和控制器 |
| `bupt login` / `bupt logout` | 登录学校账号或退出当前会话 |
| `bupt login --agent` / `bupt auth poll --agent` | 获取扫码步骤、轮询登录进度 |
| `bupt auth status` / `bupt agent status` | 查学校认证或控制器状态 |
| `bupt doctor --report` / `bupt feedback --template` | 生成脱敏诊断或反馈正文 |

## 模型 API

| 命令 | 用途 |
| --- | --- |
| `bupt tui api` | 打开模型工作台 |
| `bupt api model` / `bupt api model show MODEL_ID` | 查目录、单个模型的类型和价格 |
| `bupt api guide` | 查门户公布的 Base URL |
| `bupt api key create NAME --model MODEL_ID` | 创建限定模型的 Key |
| `bupt api key` / `bupt api key show KEY_ID` | 查 Key ID、启用状态和授权 |
| `bupt api key export KEY_ID --file PATH` | 把完整 Key 导出到新文件 |
| `bupt api key disable KEY_ID` | 停用一把 Key |
| `bupt api model example MODEL_ID --format python` | 生成示例 |
| `bupt api model invoke MODEL_ID --key KEY_ID --text '你好'` | 实际发送一次对话请求 |

## GPU 实例与作业

| 命令 | 用途 |
| --- | --- |
| `bupt tui compute` / `bupt compute catalog` / `bupt compute quota` | 打开算力工作台、查规格、查配额 |
| `bupt compute instance create NAME --spec SPEC_ID --max-runtime 1h --dry-run` | 创建前核价。正式提交的费用授权见[创建实例](../guide/compute/create.md) |
| `bupt compute instance` / `bupt compute instance show NAME` | 查看实例列表或详情 |
| `bupt compute instance wait NAME` | 等到 SSH 可用 |
| `bupt compute instance wait --operation OPERATION_ID` | 按本次操作的回执续等 |
| `bupt auth access` / `bupt compute instance prepare-ssh NAME` | 补实例终端密码，或为已运行的实例准备 SSH |
| `bupt ssh NAME` / `bupt exec NAME -- nvidia-smi` | 进入远端终端，或执行一条命令 |
| `bupt cp SRC DST` / `bupt cp -r SRC DST` | 传文件或目录，一端写 `NAME:路径` |
| `bupt compute job run --instance NAME --detach --output id -- python3 train.py` | 提交后台作业并返回作业 ID |
| `bupt compute job ls` / `bupt compute job show JOB_ID` | 找回作业 ID、检查状态 |
| `bupt compute job logs JOB_ID --follow` / `bupt compute job wait JOB_ID` | 跟踪日志或等待结束 |
| `bupt compute job cancel JOB_ID` | 取消作业并执行已配置的清理策略 |
| `bupt compute instance stop NAME --wait` | 停机，保留预留和磁盘 |
| `bupt compute instance release NAME --wait` | 为已停机实例归还计算预留 |

## 账单

| 命令 | 用途 |
| --- | --- |
| `bupt usage --days 7` | 查看同一周期的模型用量和裸算力账单 |
| `bupt api usage --field balance` | 读取模型门户余额 |
| `bupt compute usage --page 1` | 查一页实例账单 |

## 脚本选项

| 参数 | 含义 |
| --- | --- |
| `--json` / `--output json` | 支持结构化输出的命令返回 JSON |
| `--output id` / `--output table` | 输出 ID 或可读表格。ID 列表每行一个 |
| `--dry-run` | 预览支持该选项的操作。申请或恢复算力会查询日价，模型调用预览的是请求内容 |
| `--max-points-per-day RATE` | 授权本次申请可接受的最高日价 |
| `--wait` | 实例生命周期操作等到本次操作完成再返回 |
| `--idempotency-key KEY` | 同一次提交重试时复用请求键和原参数 |
| `--agent` | 登录及轮询专用，返回 AI 助手可处理的步骤 |

脚本分别读取 stdout 的结果、stderr 的诊断和进程退出码。运行 `bupt help --all --json` 可读取当前二进制的完整命令路径列表。[错误码](errors.md) · [完整脚本手册](https://github.com/ppppangu/bupt-cli/blob/main/docs/usage.md#用脚本提交作业)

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
