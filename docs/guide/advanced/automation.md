# 脚本、CI 与远程控制器

本页说明如何在脚本和 CI 里调用 `bupt`、通过 `.bupt.toml` 共享项目配置，以及配置校外 SSH 中继或远程控制器。

## 1. 编写稳定脚本（输出契约与幂等重试）

所有面向脚本的命令遵循统一契约：**stdout 只输出纯净数据**，诊断和错误统一写到 stderr。

* `--json` / `--output json`：输出单个 JSON 对象；
* `--jsonl` / `--output jsonl`：逐行输出 JSON 记录；
* `--output id`：每行只输出一个 ID，适合管道与变量捕获；
* `--non-interactive`：禁止任何交互提问，缺少必填授权时直接返回非零退出码；
* `--idempotency-key KEY`：为创建实例、提交作业等变更请求绑定唯一请求键；遇到网络中断返回 `SUBMISSION_UNKNOWN` 时，沿用**相同参数、日价授权和请求键**安全重试，避免重复申请。

### 非交互式提交作业范例

```sh
# 1. 预览规格与学校日价
bupt compute job run --spec "$SPEC_ID" --max-runtime 1h --dry-run --json -- python3 --version

# 2. 按已核对的最高日价与唯一幂等键提交，并等待结果
job_id=$(bupt --non-interactive --idempotency-key "$REQUEST_KEY" \
  compute job run --spec "$SPEC_ID" --max-runtime 1h \
  --max-points-per-day "$AUTHORIZED_RATE" --cleanup release \
  --detach --output id -- python3 --version)

bupt compute job wait "$job_id" --json
```

完整的退出码和错误码恢复方式见[错误码与断线恢复](../reference/errors.md)。

## 2. 项目配置（`.bupt.toml`）与多 Profile

配置生效优先级从低到高为：**内置默认 → 全局配置 → 当前 profile → 项目 `.bupt.toml` → 环境变量 → 命令行参数**。

可以在项目根目录提交一份 `.bupt.toml`，统一团队成员的默认运行策略和规格预设（出于安全限制，项目配置文件**不能**覆盖控制器地址、SSH 私钥、任何 Secret 或全局 `[agent_guard]` 预算上限）：

```toml
# .bupt.toml（可安全提交到 Git）
version = 1
profile = "bupt"

[policy]
max_runtime = "2h"
auto_renew = false
cleanup = "release"
stop_grace = "60s"
force_stop = false

[presets.gpu-small]
spec_id = "SPEC_ID"
```

常用配置与多账号（profile）命令：

```sh
bupt config explain --json                 # 查看当前每项配置的最终生效来源
bupt config get policy.cleanup             # 读取某项配置
bupt config set policy.max_runtime 2h      # 修改默认配置（加 --project 写入 .bupt.toml）
bupt profile ls                            # 列出全部账号 profile
bupt profile use bupt                      # 切换当前 profile
```

> 修改配置文件只影响**后续新建**的任务，不会悄悄改变正在运行的实例或作业策略（修改运行中策略请用 `bupt compute lease set`）。

## 3. 配置校外 SSH 中继（保留本机控制器）

如果你在校外使用 GPU，且实例没有校外可达的直连 SSH 地址，可以准备一台**你自己拥有、能被校园网实例访问到的 Linux 服务器**作为 SSH 中继。

此模式下，控制器、学校会话与状态库仍留在你的个人电脑上；安装器会在中继服务器上创建专用的 `bupt` 受限用户与 systemd 服务，实例反向隧道仅绑定中继的 `127.0.0.1`，不对外网公开实例端口，也不会修改系统 `sshd_config` 或防火墙。

1. 先事先核验中继服务器的 SSH 主机公钥并保存为 `verified-relay-host.pub`（`bupt` 不会自动跳过主机指纹校验）。
2. 准备与中继服务器架构匹配的 Linux `bupt` 二进制（例如离线包 `bin/bupt-linux-amd64` 或源码构建的 `./dist/bupt-linux-amd64`）。
3. 先用 `--dry-run` 检查同一组参数，确认无误后再去掉 `--dry-run` 执行安装（需要 root 或免交互 `sudo` 权限）：

```sh
bupt init --mode local --relay-install --dry-run \
  --relay-address relay.example.edu:22 \
  --relay-user root \
  --relay-identity-file ~/.ssh/relay-admin \
  --relay-host-key "$(cat ./verified-relay-host.pub)" \
  --instance-address relay.example.edu:22 \
  --agent-binary ./bupt-linux-amd64
```

* 如果中继已经安装完成，只需在新电脑上关联它时，去掉 `--relay-install`，并将 `--relay-user` 与 `--relay-identity-file` 替换为已注册的受限客户端身份。

## 4. 部署远程控制器（可选）

如果希望个人电脑关机或休眠后，控制器仍能持续在线向学校提交续期与按时释放，或者供多台设备 / CI 共同连接，可以把控制器本身部署到一台**能访问学校 WebVPN 的 Linux 服务器**上：

```sh
bupt init --mode remote \
  --relay-address relay.example.edu:22 \
  --relay-user root \
  --relay-identity-file ~/.ssh/relay-admin \
  --relay-host-key "$(cat ./verified-relay-host.pub)" \
  --instance-address relay.example.edu:22 \
  --agent-binary ./bupt-linux-amd64

bupt agent status
bupt login --device --wait
```

{% hint style="warning" %}
**不要用两个控制器同时管理同一台实例**：本机控制器与远程控制器各自维护独立的状态库和凭据库，切换模式不会自动迁移活跃任务。切换前请先处理完原控制器上的活跃运行，避免两个控制器同时管理同一台实例。
{% endhint %}

## 5. CI 受限访问授权（`bupt client`）

在 CI 流水线中连接远程控制器时，**不要把校园密码或所有者私钥放进 CI**。由控制器所有者为 CI 单独注册一把受限 SSH 公钥（可限定 profile 或设为 `--read-only` 只读监控）：

```sh
bupt client register ci-train --public-key-file ./bupt-ci.pub --allow-profile bupt --json
bupt client register ci-monitor --public-key-file ./bupt-monitor.pub --allow-profile bupt --read-only
bupt client ls
bupt client revoke CLIENT_ID
```

在 CI 环境中通过 Secret 挂载专用私钥并配置三个环境变量后，即可无交互提交作业：

```sh
export BUPT_CONTROLLER='ssh://bupt@relay.example.edu:22'
export BUPT_CONTROLLER_IDENTITY_FILE="$CI_KEY_FILE"
export BUPT_CONTROLLER_HOST_KEY="$VERIFIED_RELAY_HOST_KEY"

bupt --non-interactive --idempotency-key "$CI_PIPELINE_ID:train" \
  compute job run --name ci-train --preset gpu-small --max-runtime 2h \
  --max-points-per-day "$AUTHORIZED_POINTS_PER_DAY" --cleanup release \
  -- python3 /workspace/train.py
```

> 区分三类密钥命令：`bupt client` 管理控制器 RPC 身份，`bupt client key` 管理实例登录公钥，`bupt api key` 管理模型调用密钥。学校会话过期时仍需由账号所有者完成重新登录。
