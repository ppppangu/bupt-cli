# 创建、预设与释放恢复

本页覆盖 GPU 实例的完整管理操作：查询模板与配额、核价创建、保存常用预设，以及停机、归还算力、从回收站恢复和永久删除。

## 1. 查询可用模板与配额

模板 ID、GPU 型号、显存、预装镜像和学校日价会随账号和时段变化，创建前先实时查询：

```sh
bupt compute catalog                # 列出当前账号可用模板
bupt compute catalog show SPEC_ID   # 查看模板详情（显存、镜像与可调规格）
bupt compute quota                  # 查看已用配额与上限
```

在工作台 `bupt tui compute` → **「机型与报价」**子标签中，方向键移动到任意机型即可实时查询默认日价。

## 2. 创建实例

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui compute`（或按 `2` 切到**「算力服务器」**），按 **`n`** 进入**「新建服务器」**，选择有可用配额的机型。
2. 填写未占用的服务器名称（如 `lab`）和运行上限（如 `2h`），并确认**「到期自动处理」**；若选项目机型，还需选择所属项目。
3. 默认创建方式为**创建并启动**（分配完成后自动开机并验证 SSH）；如需改成「仅申请或分配」，可在**「高级选项」**中调整。
4. 按 **`F2`** 或打开**「核对新建服务器」**，确认 GPU 规格、日价（积分/天）、截止时间和到期处理后再提交，记下返回的**操作 ID**。

![模拟报价确认页：提交前核对 GPU、日价、时限与到期处理](../.gitbook/assets/gpu-quote.png)
{% endtab %}

{% tab title="命令行" %}
1. 先用 `--dry-run` 预览规格并查询学校实时估价（不会实际提交）：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 2h --cleanup release --dry-run
```

2. 核对估算日价后，将 `RATE` 替换为你同意的**最高日价（积分/天）**正式提交，并保存返回的操作 ID：

```sh
bupt compute instance create lab --spec SPEC_ID --max-runtime 2h --cleanup release \
  --max-points-per-day RATE --output id
```
{% endtab %}
{% endtabs %}

### 跟踪进度、撤回排队与接管已有实例

```sh
bupt compute instance wait --operation OPERATION_ID  # 按操作 ID 续等创建/启停进度
bupt compute instance wait lab                       # 等到实例启动并通过 SSH 验证
bupt compute instance show lab                       # 查看实例状态与预留情况
bupt compute instance cancel-queue lab               # 撤回仍在排队的申请
```

如果之前在学校网页端手动开过一台实例，希望交给 `bupt` 托管时限和清理策略，可以显式接管：

```sh
bupt compute instance adopt INSTANCE_ID --max-runtime 2h --cleanup release
```

![模拟平台中从核价创建、连接 SSH 到停机的工作台完整演示](../.gitbook/assets/tui-compute.gif)

## 3. 保存常用规格预设（Preset）

每次输入长串 `SPEC_ID` 很麻烦。可以把常用模板和策略保存成命名预设（`preset`），甚至直接从现有实例复制配置：

```sh
# 按模板保存预设（也可使用 --from INSTANCE_ID 复制现有实例配置）
bupt compute preset set gpu-small --spec SPEC_ID --max-runtime 2h --cleanup release

# 设为默认预设（加 --project 则写入当前项目的 .bupt.toml）
bupt compute preset use gpu-small
bupt compute preset ls

# 之后创建实例时无需再写 --spec，直接预览并创建
bupt compute instance create lab --dry-run
```

> 显式传入 `--spec` 时不会继承另一模板的默认预设；需要临时禁用默认预设可传 `--preset ''`。

## 4. 停机、归还算力与永久删除

停机前记得趁 SSH 还能连上，先把需要的结果文件下载回本地（见[连接、端口转发与文件传输](connect-and-files.md)）。

{% tabs %}
{% tab title="工作台" %}
运行 `bupt tui compute` → **「我的服务器」** → 选中目标服务器：
* 仍在运行时：按 `x` 或选择**「停止并释放算力」**并确认；
* 已停机但仍占卡计费时：在详情选择**「释放算力（停止计费）」**。
{% endtab %}

{% tab title="命令行" %}
```sh
bupt compute instance stop lab --wait      # 停机（仍保有计算预留，继续计费）
bupt compute instance release lab --wait   # 归还计算预留（停止计算计费，进入回收站）
bupt compute instance show lab             # 核对已停机且预留为 false
```
{% endtab %}
{% endtabs %}

| 操作 | 资源与数据变化 | 后续如何继续 |
| --- | --- | --- |
| `stop` 停机 | 机器关机，**计算预留继续计费** | 直接 `bupt compute instance start lab --wait` |
| `release` 归还算力 | **计算资源停止计费**，磁盘和环境保留在学校「回收站」 | 先 `restore` 核价重新分配，再 `start` |
| `delete` 永久删除 | 删除已释放实例及其实例磁盘（不影响独立的 `compute storage`） | 不可恢复，需重新创建 |

确定彻底放弃实例磁盘数据时，执行永久删除（`--confirm` 后填真实实例 ID）：

```sh
bupt compute instance delete lab --confirm INSTANCE_ID --wait
```

{% hint style="info" %}
**关于回收站与存储**：学校《用户实例》说明可从回收站恢复，但未公布统一的保留天数，学生版用户协议亦将平台存储视为临时存储。重要权重与数据请及时下载到本地或同步至持久存储。
{% endhint %}

### 回执显示 `cleanup_pending` 怎么办

`cleanup_pending` 表示控制器尚未从学校确认清理完成。依次检查：
1. `bupt agent status`（本机休眠过需确保控制器恢复运行）；
2. `bupt auth status`（若会话过期，先运行 `bupt login`）；
3. 若有操作 ID，运行 `bupt compute instance wait --operation OPERATION_ID` 续等；最后用 `bupt compute instance show lab` 确认预留已变为 `false`。

## 5. 从回收站恢复实例（Restore）

已经 `release` 进入回收站的实例保留了原有磁盘和 Python 环境。下次想接着用，先核价重新分配算力，再启动即可：

{% tabs %}
{% tab title="工作台" %}
在「我的服务器」选中显示「已释放（回收站）」的服务器 → 选择**「重新分配算力并恢复」**核对日价与时限并提交 → 分配完成后选**「启动并准备 SSH」**。
{% endtab %}

{% tab title="命令行" %}
```sh
# 1. 预览恢复后的学校日价
bupt compute instance restore lab --max-runtime 2h --dry-run

# 2. 授权日价上限并等待重新分配完成
bupt compute instance restore lab --max-runtime 2h --max-points-per-day RATE --wait

# 3. 启动并等待 SSH 就绪
bupt compute instance start lab --wait
```
{% endtab %}
{% endtabs %}

---

**下一步**：连接实例、用 VS Code、转发 Jupyter 端口及传输文件 → [连接、端口转发与文件传输](connect-and-files.md)。
