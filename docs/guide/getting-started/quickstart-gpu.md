# 快速开始：跑通 GPU

下面走一遍 GPU 实例的完整流程：创建名为 `lab` 的实例，SSH 进去查看显卡，跑一个 Python 后台作业，最后停机并归还算力。

开始前请先完成[安装与登录](install.md)，并确认账号有可用 GPU 配额和剩余裸算力积分。校外连接 SSH 需注意网络条件，见[开始前：额度与网络](prerequisites.md)。

{% hint style="warning" %}
**计费提醒**：实例分配到 GPU/CPU/内存后就开始扣费。只停机（`stop`）不会停止计费，必须执行归还算力（`release`）才不再计费。
{% endhint %}

## 1. 创建实例并连接 SSH

下面创建一个名为 `lab`、运行上限 1 小时的实例。这里先把到期清理策略改成 `stop`，方便在第 3 步手动演示释放；平时无人值守跑任务用默认的 `release` 即可（到期或作业结束自动归还算力）。

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui compute`（或按 `2` 切到**「算力服务器」**），用 `←/→` 或 `Tab` 先切到**「算力池」**看学校实时空闲卡与排队情况，再切到**「机型与报价」**查看可用 GPU 机型与日价（在**「配额与配置」**可查看配额）。
2. 在目标机型详情选**「用此机型新建服务器」**（或在首页按 `n` 进入**「新建服务器」**），所有硬件规格档位、运行时长和到期处理均以选择题方式点选，避免手填出错。
3. 服务器名称填 `lab`，运行上限选 `1h`，**「到期处理」**选**「仅停机（继续计费）」**（如果保持默认的「停机并释放」，第 2 步任务跑完后会自动释放）。
4. 选中底部**「新建服务器」**（或按 `F2`）进入确认页，核对 GPU 规格、学校估价（积分/天）、截止时间和到期处理后点**「提交创建请求」**，记下返回的操作 ID。

![创建实例前的核价确认页（演示数据）](../.gitbook/assets/gpu-quote.png)
{% endtab %}

{% tab title="命令行" %}
1. 查看学校实时算力池负载、可用模板和配额，选定一个 `SPEC_ID`：

```sh
bupt compute pools
bupt compute catalog
bupt compute quota
```

2. 先用 `--dry-run` 看规格和学校估算日价（不会真正提交申请）：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup stop --dry-run
```

3. 确认日价没问题后，把 `RATE` 换成你能接受的最高日价（积分/天）正式提交，并保存返回的操作 ID：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup stop \
  --max-points-per-day RATE --output id
```
{% endtab %}
{% endtabs %}

等待实例审批、启动并通过 SSH 检查，然后登录进去看一眼显卡：

```sh
bupt compute instance wait lab
bupt ssh lab
```

进入远端终端后运行 `nvidia-smi` 看到显卡型号和显存，输入 `exit` 返回本机。如果提示需要实例终端密码或校外连不上，参考[连不上时怎么排查](../compute/connect-and-files.md#连不上时怎么排查)。

## 2. 上传脚本并跑一次后台作业

在本机当前目录新建一个测试脚本 `hello_gpu.py`：

```python
import socket

print("running on", socket.gethostname())
```

把脚本传到实例主目录，再作为后台作业提交（`--output id` 只输出一行作业 ID）：

```sh
bupt cp ./hello_gpu.py lab:hello_gpu.py
bupt compute job run --instance lab --detach --output id -- python3 hello_gpu.py
```

把下面的 `JOB_ID` 替换成刚才拿到的作业 ID，等待结束并查看输出：

```sh
bupt compute job wait JOB_ID --json
bupt compute job logs JOB_ID
```

日志里看到 `running on` 和远端主机名，说明上传和后台运行都正常。

## 3. 停机并归还算力

实验结束后，先把实例停机，再归还计算预留：

{% tabs %}
{% tab title="工作台" %}
运行 `bupt tui compute` → **「我的服务器」** → 选中 `lab` → 按 `x` 或选择**「停机并释放」**并确认。如果服务器已停机但仍显示占卡计费，选**「释放算力」**。
{% endtab %}

{% tab title="命令行" %}
```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```
{% endtab %}
{% endtabs %}

查看最后一条命令的输出，确认实例状态为已停机、且计算预留为 `false`。此时 GPU/CPU/内存停止计费，磁盘和环境保留在学校网页的「回收站」里，之后还能通过 `restore` 重新分配算力继续用。

---

下一步：
* 实例状态、回收站和三类 ID 的区别：[实例状态与计费周期](../compute/overview.md)
* 完整训练示例：[实战：跑一次模型训练](../compute/training.md)
* VS Code、Jupyter 端口转发和持久存储：[连接、端口转发与文件传输](../compute/connect-and-files.md)
