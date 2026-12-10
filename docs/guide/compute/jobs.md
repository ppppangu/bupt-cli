# 后台作业与时长续期

模型训练、数据处理等长耗时任务适合提交为**后台作业（Job）**。提交后即使关闭本机终端，控制器仍会持续记录输出日志并在结束后按策略处理资源；用同一个控制器和 profile 凭作业 ID 随时可以续查。

## 1. 提交后台作业

### 在已有实例上运行

先确认实例处于就绪状态，并用 `bupt compute lease status lab` 检查当前剩余时间和清理策略：

```sh
bupt compute lease status lab
bupt compute job run --instance lab --detach --output id -- python3 -u train.py
```

* `--` 之后是远端实际执行的命令及参数；
* `python3 -u` 关闭 Python 输出缓冲，便于实时看到训练日志；
* `--detach`（`-d`）让命令提交后立即返回本机，`--output id` 只在 stdout 输出一行**作业 ID**（下文记作 `JOB_ID`）；
* 如需在指定目录执行，加 `--workdir /path/to/project`。

{% hint style="warning" %}
**注意清理策略继承**：在已有实例上提交作业时，默认继承该实例当前托管周期的清理策略。如果该策略是 `release`，**作业一旦退出就会自动停机并归还算力**。如果需要等作业结束后再通过 SSH 下载权重，请显式传入 `--cleanup none`（详见[实战：跑一次模型训练](training.md)），或让脚本在退出前把权重写入持久存储。
{% endhint %}

### 一步自动创建新实例并运行作业

也可以直接指定模板或预设，让 `bupt` 自动完成“申请实例 → 启动 → 跑作业 → 按策略清理”全流程。同样先 `--dry-run` 核价，再用 `--max-points-per-day RATE` 授权提交：

```sh
bupt compute job run --preset gpu-small --max-runtime 4h --dry-run -- python3 -u train.py
bupt compute job run --preset gpu-small --max-runtime 4h --max-points-per-day RATE --detach --output id -- python3 -u train.py
```

## 2. 查看日志、等待与取消

```sh
bupt compute job ls                    # 忘了作业 ID 时列出历史作业
bupt compute job show JOB_ID           # 查看当前状态、退出码与时间
bupt compute job logs JOB_ID           # 查看已有输出日志
bupt compute job logs JOB_ID --follow  # 实时跟踪日志
bupt compute job wait JOB_ID --json    # 等待结束并返回结构化结果
bupt compute job cancel JOB_ID         # 主动取消作业并执行既定清理策略
```

### 终端中断与电脑休眠的影响

* **按 `Ctrl+C` 的区别**：
  * 在 `job logs --follow` 或 `job wait` 中按 `Ctrl+C`，**只会停止查看/等待，不会取消远端作业**；
  * 在未加 `--detach` 的前台 `job run` 中按 `Ctrl+C`，**会向控制器请求取消作业**并触发清理。
* **电脑休眠**：远端已经启动的训练进程会在实例时限内继续执行；但本机控制器向学校发起续期或自动释放的动作会推迟到电脑唤醒后执行。需要电脑关机后仍严格按时管理时，可部署[远程控制器](../advanced/automation.md#4-部署远程控制器可选)。

## 3. 运行中途修改上限与续期（Lease）

训练跑了一半发现最初设定的 `--max-runtime` 不够，或想临时把清理策略从 `release` 改成 `none` 以便下载权重，可以直接调整当前托管周期：

```sh
# 查看当前托管周期剩余时间与策略
bupt compute lease status lab

# 调整本轮总上限（从本周期起点算起 6 小时，不是在当前时间上加 6 小时）
bupt compute lease set lab --max-runtime 6h

# 临时改用绝对截止时间（带时区的 RFC3339 格式）
bupt compute lease set lab --until 2026-12-09T02:00:00+08:00

# 修改本轮到期或作业结束后的清理策略
bupt compute lease set lab --cleanup none

# 向学校提交续期申请（加 --extend-deadline 可同步调高本机托管截止时间，需学校审批）
bupt compute lease renew lab --duration 2h --extend-deadline --reason "finish current training"

# 也可以按作业 ID 更新上限
bupt compute job update JOB_ID --max-runtime 6h

# 需要主动提前温和结束本轮托管并释放资源
bupt compute lease end lab --cleanup release --wait
```

{% hint style="info" %}
新建托管运行默认**关闭自动续期**，且默认清理宽限期为 60 秒（自动强制停机默认关闭，除非显式传 `--force-stop`）。运行上限是控制器侧的调度约束，若认证过期或网络中断，实例状态会保留为 `cleanup_pending` 等待确认，不会在未核实前谎称已释放。
{% endhint %}

如果提交时遇到超时或网络断线，按返回中的 `run_id` 或 `idempotency_key` 恢复，详见[错误码与断线恢复](../reference/errors.md)。

---

下一步：[实战：跑一次模型训练](training.md)。
