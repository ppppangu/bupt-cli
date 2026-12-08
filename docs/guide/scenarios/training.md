# 跑一次模型训练

这次实验把一个 PyTorch 项目上传到 GPU 实例，用后台作业训练，下载权重后手动归还算力。准备一台 SSH 已就绪的托管实例 `lab`，并确认还有足够的运行时间。[创建实例](../guide/compute/create.md)

示例假设本地项目目录为 `training-project/`，其中有 `train.py` 和 `requirements.txt`，训练脚本接受 `--epochs` 并将结果写入 `checkpoints/best.pt`。如果你的项目使用其他参数或输出路径，下面的提交和下载命令要一起改。

## 1. 检查镜像并上传代码

在本机的项目**上一级**目录运行。先看显卡，再把项目目录原样复制到远端用户主目录。

```sh
bupt exec lab -- nvidia-smi
bupt cp -r ./training-project lab:training-project
bupt exec lab -- ls training-project
```

检查项目所需的 Python 和 PyTorch。下面命令的最后一个值是 `True` 时，当前 Python 环境中的 PyTorch 可以调用 CUDA。

```sh
bupt exec lab -- python3 -c 'import torch; print(torch.__version__, torch.version.cuda, torch.cuda.is_available())'
```

镜像里的 CUDA、PyTorch 和包管理器取决于模板。如需补依赖，在选定的远端 Python 环境里执行以下命令，然后再检查一次 CUDA。大数据集可以预先放到模板可访问的持久存储，再在项目配置中指定数据路径。

```sh
bupt exec lab -- sh -c 'cd "$HOME/training-project" && python3 -m pip install -r requirements.txt'
```

## 2. 提交训练，保留下载结果的时间

{% hint style="warning" %}
本例显式使用 `--cleanup none`，便于训练结束后通过 SSH 下载权重。保留的计算资源会继续计费，需要你在最后一步手动归还。如果要让控制器自动释放，请先让脚本把结果写入持久存储，再使用 `release` 策略。
{% endhint %}

在本机终端取得远端登录目录。下面以 **1 小时**为本轮总运行上限，从托管周期开始计时，包含之前的等待和准备。按实验需要修改时长，先预览参数。

```sh
REMOTE_PROJECT="$(bupt exec lab -- pwd)/training-project"
bupt compute job run --instance lab --workdir "$REMOTE_PROJECT" \
  --max-runtime 1h --cleanup none --dry-run -- python3 -u train.py --epochs 10
```

确认后用同一工作目录、时限和策略提交，保存输出的作业 ID。

```sh
bupt compute job run --instance lab --workdir "$REMOTE_PROJECT" \
  --max-runtime 1h --cleanup none --detach --output id -- python3 -u train.py --epochs 10
```

## 3. 看日志，核对退出状态

把 `JOB_ID` 换成上一步的 ID。用 `--follow` 查看训练日志，按 Ctrl+C 结束查看。可以在同一工作区的新终端继续等待。

```sh
bupt compute job logs JOB_ID --follow
bupt compute job wait JOB_ID --json
```

作业的 `exit_code` 为 `0` 表示程序正常退出。如果返回非零，先看日志和实际生成的 checkpoint，再决定是否重跑。[后台作业与日志](../guide/compute/jobs.md)

## 4. 下载权重，再归还算力

```sh
bupt cp lab:training-project/checkpoints/best.pt ./best.pt
ls -lh ./best.pt
```

确认本地文件存在、大小符合预期后，再依次运行以下命令。需要整份结果目录时可以用 `bupt cp -r lab:training-project/checkpoints ./checkpoints`。

```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
bupt compute instance show lab
```

检查实例已停机且没有计算预留。第一次用新模板时，可先用少量数据跑一个 epoch，确认依赖和输出路径，再安排完整训练。[用完释放](../guide/compute/release.md) · [账单与余额](../guide/billing.md)
