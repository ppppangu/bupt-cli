# 5 分钟跑通 GPU

开一台名为 `lab` 的 GPU 实例，验证显卡，跑一段 Python，再归还算力。五分钟是操作时间，学校审批和排队另计。先[登录](install.md)，确认账号有相应配额，并选用带 NVIDIA GPU、可运行 Python 3 的模板。

{% hint style="warning" %}
分配到 GPU 等计算资源后就开始计费，只停机仍会占用算力。提交前核对**日价、运行上限和到期处理**，实验结束后确认算力已归还。
{% endhint %}

## 1. 创建并等到 SSH 就绪

运行 `bupt tui compute`，在「资源与价格」查看可用 GPU、日价和配额。返回「裸算力服务器」→「创建实例」，选模板，填写尚未占用的名字 `lab` 和足够完成实验的运行上限。

将「创建方式」设为 **创建并启动**，进入「核对价格与时限」。核对 GPU、日价、截止时间和清理策略后再提交。这个打印主机名的实验可以使用默认的停止并释放策略。保存返回的**操作 ID**，可用它续查审批进度。[创建实例](../guide/compute/create.md)

![模拟实例的创建确认页，显示 GPU、学校估价和截止时间](../.gitbook/assets/gpu-quote.png)

在**本机**运行下面两条命令，第二条会进入实例。若提示终端密码或校外无法连接，按[连接与传文件](../guide/compute/connect.md)检查 SSH 路由。

```sh
bupt compute instance wait lab
bupt ssh lab
```

在**实例里**运行 `nvidia-smi`，看到显卡型号和显存后，输入 `exit` 回到本机。

## 2. 在实例上跑一个脚本

在本机新建 `hello_gpu.py`。

```python
import socket

print("running on", socket.gethostname())
```

在脚本所在目录上传并提交。最后一条命令输出的那一行是**作业 ID**。

```sh
bupt cp ./hello_gpu.py lab:hello_gpu.py
bupt compute job run --instance lab --detach --output id -- python3 hello_gpu.py
```

将 `JOB_ID` 换成刚拿到的值。等作业结束后看日志，出现 `running on` 和远端主机名，就说明上传的脚本在实例上执行成功。

```sh
bupt compute job wait JOB_ID --json
bupt compute job logs JOB_ID
```

## 3. 确认算力已归还

```sh
bupt compute instance show lab
```

如果作业沿用的清理策略已经将实例停机并释放，到这里就完成了。如果仍在运行且实验已结束，依次运行下面的命令。若已停机但仍保有预留，从 `release` 开始。

```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```

最后核对**已停机、计算预留已归还**两项。实例磁盘和软件环境保存在学校回收站，计算资源停止计费。要保留实验结果，请趁 SSH 仍可用时下载。[跑一次模型训练](../scenarios/training.md) · [用完释放](../guide/compute/release.md) · [让 AI 助手帮你管服务器](../scenarios/ai-agent.md)
