# 后台作业与日志

长时间训练可以作为后台作业运行。终端断开后，用同一个控制器和 profile，凭作业 ID 仍可查询状态和输出。实例或作业达到运行上限后会按已设置的策略处理。

## 提交作业

假设 `lab` 是已经就绪的托管实例，`train.py` 已上传到远端主目录。先用 `bupt compute lease status lab` 查剩余时间和清理策略。作业复用现有实例时默认继承这一轮的策略，程序结束就可能开始停机和释放。需要从 SSH 取回模型权重时，先按[训练教程](../../scenarios/training.md)安排取回方式。

```sh
bupt compute job run --instance lab --detach --output id -- python3 -u train.py
```

`--` 后面是远端命令和参数，`python3 -u` 让 Python 及时输出日志。`--detach` 让本机在提交后返回，`--output id` 让 stdout 只输出一行作业 ID。请保存这行，下面用 `JOB_ID` 表示它。

## 查看和等待

```sh
bupt compute job show JOB_ID
bupt compute job logs JOB_ID
bupt compute job logs JOB_ID --follow
bupt compute job wait JOB_ID --json
```

在 `logs --follow` 或 `job wait` 中按 Ctrl+C，只结束本次查看或等待。前台 `job run` 收到中断会请求取消作业。电脑休眠时远端已启动的程序可在时限内继续执行，本机控制器向学校提交续期或释放会推迟到恢复后。

<!-- 【动图：在模拟实例跟踪作业日志，退出查看后用 job show 查同一次运行】 -->

## 忘了 ID 或想停止作业

用 `bupt compute job ls` 找回 ID。决定中止时运行 `bupt compute job cancel JOB_ID`，控制器会按该作业原有策略处理资源。用 `bupt compute job show JOB_ID` 查看结果，再确认实例的预留状态。[用完释放](release.md)

前台提交后的等待超时，诊断中的 `run_id` 就是这次作业 ID。若提交响应丢失、只返回 `idempotency_key`，恢复方法见[错误码](../../reference/errors.md)。
