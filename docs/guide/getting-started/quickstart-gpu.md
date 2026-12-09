# 快速开始：跑通 GPU

本页演示一次完整流程：开一台名为 `lab` 的 GPU 实例，SSH 进去查看显卡，提交一段 Python 后台作业，最后停机并归还算力（不含学校审批与排队等待时间）。

**前置条件**：已完成[安装与登录](install.md)，账号拥有 GPU 配额和可用裸算力积分。校外连接 SSH 请先确认网络条件（见[开始前：额度与网络](prerequisites.md)）。

{% hint style="warning" %}
**务必记住一条计费底线**：实例分配到 GPU/CPU/内存后即开始计费；**只停机（`stop`）仍会占用并计费**，只有执行**释放/归还算力（`release`）**后计算资源才停止计费。
{% endhint %}

## 1. 创建实例并等待 SSH 就绪

下面演示创建一个名为 `lab`、上限 1 小时的实例。为了让你在第 3 步亲手体验“停机”和“释放”的区别，本例先将到期清理策略设为 `stop`；日常无人值守实验建议使用默认的 `release` 策略（到期或作业结束自动归还算力）。

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui compute`（或按 `3` 切到**「存储与资源」**），先在**「资源与价格」**查看可用 GPU 模板、日价和你的配额。
2. 按 `n` 进入**「创建实例」**，选一个带 NVIDIA GPU、支持 Python 3 且有配额的模板。
3. 实例名称填 `lab`，运行上限填 `1h`，**「到期清理策略」**先切换为**「仅停机」**（或保持默认，注意若保持默认“停止并归还算力”，第 2 步作业跑完后会自动释放；创建方式默认即为“创建并启动”，如需修改可在「高级选项」中调整）。
4. 按 **`F2`** 或进入**「核对创建实例」**，核对 GPU 规格、学校估价（积分/天）、截止时间与计费口径后确认提交，并记下返回的**操作 ID**。

![模拟报价确认页：提交前核对 GPU、学校估价、截止时间与到期处理](../.gitbook/assets/gpu-quote.png)
{% endtab %}

{% tab title="命令行" %}
1. 查询可用模板与配额，选定一个 `SPEC_ID`：

```sh
bupt compute catalog
bupt compute quota
```

2. 先用 `--dry-run` 预览规格与学校估算日价（不发起真实申请）：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup stop --dry-run
```

3. 核对日价后，将 `RATE` 替换为你同意的最高日价（积分/天）正式提交，并保存输出的操作 ID：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup stop \
  --max-points-per-day RATE --output id
```
{% endtab %}
{% endtabs %}

等待实例审批、启动并通过 SSH 验证，然后登录进去看一眼显卡：

```sh
bupt compute instance wait lab
bupt ssh lab
```

进入远端终端后运行 `nvidia-smi` 看到显卡型号和显存，再输入 `exit` 返回本机。
（如果提示需要实例终端密码或校外连不上，看[连接、端口转发与文件传输](../compute/connect-and-files.md#连不上时怎么排查)。）

## 2. 上传脚本并跑一次后台作业

在本机当前目录新建一个测试脚本 `hello_gpu.py`：

```python
import socket

print("running on", socket.gethostname())
```

把脚本传到实例主目录，并作为后台作业提交（`--output id` 只输出一行**作业 ID**）：

```sh
bupt cp ./hello_gpu.py lab:hello_gpu.py
bupt compute job run --instance lab --detach --output id -- python3 hello_gpu.py
```

将下面的 `JOB_ID` 替换成刚才拿到的作业 ID，等待作业结束并查看输出：

```sh
bupt compute job wait JOB_ID --json
bupt compute job logs JOB_ID
```

日志中出现 `running on` 和远端主机名，说明上传与远端执行全部打通。

## 3. 停机并归还算力（停止计费）

实验结束后，先把实例停机，再归还计算预留：

{% tabs %}
{% tab title="工作台" %}
运行 `bupt tui compute` → **「我的实例」** → 选中 `lab` → 选择**「停止并归还算力」**并确认。如果实例已停机但仍显示保有预留，选**「归还算力」**。
{% endtab %}

{% tab title="命令行" %}
```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```
{% endtab %}
{% endtabs %}

检查最后一条命令的输出，确认满足两项：
1. 实例状态为**已停机**；
2. **计算预留**为 `false`。

此时 GPU/CPU/内存已停止计费，实例磁盘和环境保留在学校网页的「回收站」里，之后仍可通过 `restore` 重新分配算力继续使用。

---

**下一步**：
* 彻底搞懂实例状态流转、回收站与三类 ID → [实例状态与计费周期](../compute/overview.md)
* 想直接跑一个完整 PyTorch 训练项目 → [实战：跑一次模型训练](../compute/training.md)
* 想用 VS Code / Jupyter / 持久存储 → [连接、端口转发与文件传输](../compute/connect-and-files.md)
