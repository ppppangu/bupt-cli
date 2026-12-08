# 实战：跑一次模型训练

本页用一个完整的 PyTorch 训练闭环，把前面几页的能力串起来：**上传项目 → 验证 CUDA 与依赖 → 后台训练并保留取回窗口 → 核对退出状态并下载权重 → 停机归还算力**。

**前置条件**：
* 已有一台 SSH 就绪的托管 GPU 实例 `lab`，且剩余运行时长充足（见[创建、预设与释放恢复](instances.md)）；
* 本机目录结构为 `training-project/`，内含 `train.py` 与 `requirements.txt`，脚本接受 `--epochs` 并将权重写到 `checkpoints/best.pt`（若路径不同，同步修改下方命令即可）。

## 1. 上传代码并检查 CUDA 环境

在本机 `training-project/` 的**上一级目录**运行，先确认显卡，再递归上传项目：

```sh
bupt exec lab -- nvidia-smi
bupt cp -r ./training-project lab:training-project
bupt exec lab -- ls training-project
```

验证当前 Python 环境中的 PyTorch 能否调用 CUDA（最后一个输出值为 `True` 即正常）：

```sh
bupt exec lab -- python3 -c 'import torch; print(torch.__version__, torch.version.cuda, torch.cuda.is_available())'
```

不同模板预装的 CUDA 与包管理器不同。如果需要补装依赖，安装后再检查一次 CUDA：

```sh
bupt exec lab -- sh -c 'cd "$HOME/training-project" && python3 -m pip install -r requirements.txt'
```

> **大数据集建议**：不要直接用 `bupt cp -r` 反复拷贝几十 GB 数据集，请先上传至[学校持久存储](connect-and-files.md#5-学校持久存储大数据集与长期权重)，在训练配置中直接指向模板挂载路径。

## 2. 提交后台训练（预留权重下载时间）

{% hint style="warning" %}
本例显式指定 `--cleanup none`，确保训练结束后实例保持运行、SSH 仍然可用，方便第 4 步下载权重。**这同时意味着训练结束后算力仍在计费，必须由你在最后一步手动释放。** 如果你想无人值守自动释放，请先让脚本把最终权重写入持久存储，再使用 `--cleanup release`。
{% endhint %}

先获取远端绝对项目路径，用 `--dry-run` 核对工作目录、总时限（本例 `1h`）和清理策略：

```sh
REMOTE_PROJECT="$(bupt exec lab -- pwd)/training-project"
bupt compute job run --instance lab --workdir "$REMOTE_PROJECT" \
  --max-runtime 1h --cleanup none --dry-run -- python3 -u train.py --epochs 10
```

确认无误后正式提交，并保存输出的 **`JOB_ID`**：

```sh
bupt compute job run --instance lab --workdir "$REMOTE_PROJECT" \
  --max-runtime 1h --cleanup none --detach --output id -- python3 -u train.py --epochs 10
```

## 3. 跟踪日志并确认正常退出

将下面的 `JOB_ID` 替换成上一步的返回值。查看日志时按 `Ctrl+C` 只退出查看，不影响远端训练：

```sh
bupt compute job logs JOB_ID --follow
bupt compute job wait JOB_ID --json
```

检查 `job wait` 返回的 `exit_code`：
* `0`：训练脚本正常退出；
* 非零：先用 `bupt compute job logs JOB_ID` 排查报错，并检查是否已生成中间 checkpoint，再决定是否重跑。

若中途发现 1 小时不够，可随时运行 `bupt compute lease set lab --max-runtime 3h` 延长本轮上限（详见[后台作业与时长续期](jobs.md#3-运行中途修改上限与续期lease)）。

## 4. 下载权重并归还算力

先下载权重并确认本机文件非空、大小正常：

```sh
bupt cp lab:training-project/checkpoints/best.pt ./best.pt
ls -lh ./best.pt
```

（若要取回整个目录，运行 `bupt cp -r lab:training-project/checkpoints ./checkpoints`。）

确认本地已妥善保存后，立刻停机并归还算力，核实预留已变为 `false`：

```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```

> **小经验**：首次使用新模板时，先用极小数据跑 1 个 epoch 验证依赖、显存和输出路径，确认整个流程跑通后再开完整训练。

---

**下一步**：核对本次训练的实际扣费与剩余积分 → [余额、账单与续用申请](../account/billing.md)。
