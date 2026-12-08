# 用完释放

先取回文件，再停机、归还算力。**释放后，GPU、CPU 和内存停止计费，实例进入学校网页的「回收站」，磁盘数据和软件环境保留。** 只要实例还在回收站，就可以重新分配资源，再次启动。[北邮普惠算力平台《用户实例》](https://gpuhub.bupt.edu.cn/docs/zh/manual/instance)

## 1. 在 SSH 还可用时下载结果

```sh
bupt cp lab:result.txt ./result.txt
bupt cp -r lab:checkpoints ./checkpoints
```

只下载实际生成的文件，并在本机检查结果。如果作业的策略会在退出时自动停机，提前把重要结果写入持久存储，或按[训练教程](../../scenarios/training.md)预留手动取回的时间。

## 2. 停机并归还计算预留

{% tabs %}
{% tab title="工作台" %}
`bupt tui compute` →「我的实例」→ 选中实例。仍在运行时可选「停止并归还算力」并确认。如果已经停机且保有预留，在详情选「归还算力」。
{% endtab %}

{% tab title="命令行" %}
先用 `bupt compute instance show lab` 看状态。若正在运行且可以中断，执行第一条，等成功后再执行第二条。已经停机但仍有预留时从第二条开始。

```sh
bupt compute instance stop lab --wait
bupt compute instance release lab --wait
```
{% endtab %}
{% endtabs %}

## 3. 核实结果

```sh
bupt compute instance show lab
bupt compute instance
```

核对目标实例已停机，列表「预留」为 `false`。如果原先启用了到期或作业完成后自动释放，以这里的学校状态为准。最后可到[账单与余额](../billing.md)核对计算和存储两项。

| 操作 | 资源和数据 | 以后继续使用 |
| --- | --- | --- |
| `stop` 停机 | 实例停止运行，保留的计算资源继续计费 | 有预留时可 `start` |
| `release` 归还算力 | 归还计算预留，磁盘和环境进入回收站 | 先 `restore` 核价并重新分配，再 `start` |
| `delete` 永久删除 | 删除已停机并释放的实例及其实例磁盘。独立存储空间另行管理 | 需要重新创建实例 |

**为什么释放后还能看到存储详单？** 实例磁盘属于块存储。学校按天记录它占用的空间，直到删除实例。按《计费统计》，存储详单不从个人或项目账户扣点。[北邮普惠算力平台《计费统计》](https://gpuhub.bupt.edu.cn/docs/zh/manual/billing)

截至 2026 年 12 月 8 日，《用户实例》写明可以从回收站恢复，未给出统一的保留天数或逐模板期限。学生版用户协议把平台存储列为临时存储，要求用户自行备份。重要文件请在停机前取回。[学校平台用户协议](https://myai.bupt.edu.cn/api/agreement)

<!-- 【待确认：若学校发布回收站自动清除的保留天数及适用模板，在此注明来源】 -->

## 回执显示 cleanup_pending

`cleanup_pending` 表示控制器尚未确认清理完成。检查 `bupt agent status`、`bupt auth status` 和目标实例的状态。本机休眠过就先恢复控制器，学校会话过期时运行 `bupt login`。若返回了操作 ID，用 `bupt compute instance wait --operation OPERATION_ID` 续等。平台拒绝或需人工处理时按回执提示操作，直到预留状态得到确认。
