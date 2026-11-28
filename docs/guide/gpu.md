---
description: "申请一台 GPU 实例，SSH 进去跑代码。"
---

# 用 GPU 跑代码

和调模型不一样，这里是给你一台真正的远程服务器，带 GPU，能 SSH 登录，装什么跑什么都行。按 GPU 型号和时长计费——机器开着就在扣钱，用完记得还。

## 创建实例

运行 `bupt tui compute` 进入算力界面。

先打开「资源与价格」看看有哪些模板和你的配额。然后回到「裸算力服务器」→「创建实例」，选模板，给实例起个名字（比如 `lab`）。

![创建确认页](.gitbook/assets/gpu-quote.png)

注意核对 GPU 型号、日价、运行上限和到期处理。选一种会自动准备 SSH 的创建方式，提交。

提交后会返回一个**操作 ID**，存好——后面查进度要用。审批和排队可能要等一会儿，去「我的实例」刷新看状态。

## SSH 进去

实例跑起来之后，在本机终端：

```sh
bupt compute instance wait lab
bupt ssh lab
```

第一条等 SSH 准备好，第二条连上去。连上后跑个 `hostname` 确认是远端机器，`exit` 回本机。

SSH 连不上？看[常见问题](troubleshooting.md#ssh-连不上)。

## 传文件、跑任务

在本机建一个测试脚本 `hello_bupt.py`：

```python
import socket
print("running on", socket.gethostname())
```

传到实例上：

```sh
bupt cp ./hello_bupt.py lab:hello_bupt.py
bupt exec lab -- ls -l hello_bupt.py
```

确认文件到了，提交后台作业：

```sh
bupt compute job run --instance lab --detach --output id -- python3 hello_bupt.py
```

输出的一行就是**作业 ID**。`--detach` 表示提交完就返回，不用一直盯着。

换个终端查结果（同一个工作区就行）：

```sh
bupt compute job wait JOB_ID --json
bupt compute job logs JOB_ID
```

日志里出现 `running on` 加主机名，说明跑成功了。作业时间长可以用 `--follow` 看实时日志，Ctrl+C 退出查看不会杀作业。

## 用完了要还

**机器开着就在计费**，实验做完及时处理。

先看当前状态：

```sh
bupt compute instance show lab
```

如果到期策略已经自动停机释放了，确认一下状态就行。还在跑的话，手动停机并释放：

```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```

最后确认状态是「已停机、算力已归还」。卡在 `cleanup_pending` 的话，可能是登录过期了，重新登录后等控制器继续处理。

SSH 还通的时候记得先把要的文件拿下来：`bupt cp lab:result.txt ./result.txt`。

花了多少钱去[查账单](usage.md)。
