# 创建实例

先用 `bupt compute catalog` 查当前账号能申请的模板，用 `bupt compute quota` 看已用量和上限。模板 ID、GPU 型号、可选资源和学校日价随账号和时间变化。`bupt compute catalog show SPEC_ID` 可展开模板说明，包括学校公布的显存和镜像信息。

## 申请一台名为 lab 的机器

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui compute`，在「资源与价格」比较模板。回到「创建实例」，选择有配额的 GPU 模板。
2. 起一个未占用的名字，例如 `lab`。填运行上限，例如 `1h`，项目模板还要选所属项目。
3. 「创建方式」选 **创建并启动**，控制器会在分配后启动实例并验证 SSH。「仅申请或分配」会停在分配阶段。拿到计算资源后即开始计费，即使机器还没启动。稍后可在详情里选「启动并准备 SSH」。[计费说明](../billing.md)
4. 打开「核对价格与时限」，检查规格、**积分/天**、截止时间和到期处理。接受后再确认提交并保存操作 ID。

![模拟报价页，提交前可核对 GPU、日价、时限与清理策略](../../.gitbook/assets/gpu-quote.png)
{% endtab %}

{% tab title="命令行" %}
把 `SPEC_ID` 换成可用的模板 ID。先预览，这一步会查询学校估价。

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup release --dry-run
```

核对估算后，将 `RATE` 换成**你同意的最高日价**（积分/天），其余参数沿用同一次预览。下列命令会实际提交，输出的是本次操作 ID。非交互提交需要日价上限。

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 1h --cleanup release \
  --max-points-per-day RATE --output id
```
{% endtab %}
{% endtabs %}

## 运行上限和到期处理

时限从本次托管周期开始，审批、排队、启动都占用这段时间。日价是每天的报价，`--max-runtime` 是时长，两者都需要核对。工作台确认页会显示生效策略，命令行可用 `--cleanup` 指定。

| 策略 | 到期或托管作业结束时 |
| --- | --- |
| `release`（默认配置） | 停机并归还计算预留，实例数据和环境保存在学校回收站 |
| `stop` | 停机，保留计算预留和磁盘 |
| `none` | 结束本轮托管，保留资源，后续由你负责停机、归还 |
| `delete` | 停机、归还算力并永久删除实例及实例磁盘。只有确定放弃磁盘数据时才选 |

## 找回申请进度

```sh
bupt compute instance wait --operation OPERATION_ID
bupt compute instance show lab
```

`OPERATION_ID` 指这一次申请的回执。停机、释放也会各自返回操作 ID。要连接实例，在本机执行 `bupt compute instance wait lab` 等到 SSH 就绪。实例重名时，后续命令用实例 ID。[连接与传文件](connect.md)

![模拟平台里从核价、连接 SSH 到停机的工作台演示，最后一步保留计算预留](../../.gitbook/assets/tui-compute.gif)
