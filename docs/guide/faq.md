# 常见问题

## 安装

**打开新终端仍然找不到 bupt。** 运行 `~/.local/bin/bupt --version`。有输出说明安装成功，将实际安装目录加入当前 shell 的 `PATH`。GitHub 下载中断时可在其他电脑下载完整 ZIP，拷贝到本机安装。[安装与登录](quickstart/install.md)

**`AGENT_NOT_RUNNING`。** 打开 `bupt tui`，按首页提示选择「首次设置这台电脑」或「启动本机控制器」。没有用户级 systemd 的 Linux 或 WSL2 可选「作为本机进程启动」。用 `bupt agent status` 确认控制器可用。

## 登录

**扫码后没有进入首页。** 看当前标题是 WebVPN 还是统一身份认证，确认已按手机提示批准当前步骤。码过期就重新运行 `bupt login`。学校会话有效时会跳过相应阶段，更换网络出口或会话过期后可能需要重扫。

**提示要替换另一个会话。** `AUTH_CONFIRM_REQUIRED` 表示学校要求接管已有 WebVPN 登录，可能影响另一处正在进行的工作。只有账号本人接受后，才执行 `bupt auth confirm --take-over`。

## GPU 实例

**一直在审批或排队。** 用 `bupt compute instance wait --operation OPERATION_ID` 续等原申请，或在「我的实例」刷新。等待时间取决于审批和可用资源，排队也占托管时限。若已等到截止时间，先核对原回执和实例状态再决定是否重新申请。

**SSH 连不上。** `bupt compute instance show lab` 可确认是否在运行。还在准备时用 `bupt compute instance wait lab`，提示终端密码时运行 `bupt auth access`。若校内可连、校外超时，检查直连或中继条件。[连接与传文件](guide/compute/connect.md)

**关了终端，刚提交的请求还在吗？** 实例操作用操作 ID 续等，后台作业用 `bupt compute job show JOB_ID` 续查。提交后等待超时、还没拿到回执就断线、模型请求结果未知，处理方法各不相同。[错误码](reference/errors.md)

**停机后为什么还有账单？** 停机保留的计算预留会继续计费。释放后 CPU、GPU 和内存停止计费，磁盘仍按天出存储详单，个人和项目账户都不因此扣点。如果回执是 `cleanup_pending`，确认控制器在线、登录有效，再按原操作 ID 核对学校的预留状态。[用完释放](guide/compute/release.md) · [账单与余额](guide/billing.md)

## 模型 API

**积分快用完了，在哪里补？** 门户「我的服务」显示的「算力余额」低于 100 点时，可在网上服务大厅申请续用。每份申请默认 1,000 点，审批通过后自动到账。[续用申请](https://service.bupt.edu.cn/v2/matter/detail?id=1294) · [账单与余额](guide/billing.md)

**调用返回 401 或 403。** 401 时检查客户端收到的是完整且启用的 Key。403 时再核对 Key 是否允许目标模型、账号是否有额度。只有 bupt 自身的 `--key` 参数才填 Key ID。[管理 API Key](guide/api/keys.md)

**选了模型却不能聊天。** 在「模型与价格」检查类型。对话选「对话」模型，向量和重排请用各自的任务。若网关可能已收到请求、只丢了回复，先查 `bupt api usage` 再考虑重新发送。

## AI 助手

**远程终端看不到二维码。** 让助手运行 `bupt auth poll --agent --output table`，展开等宽终端输出后扫码。看到 `stage=complete` 和 `state=authenticated` 才算完成登录。

**怎样让助手先问我再用积分？** 在项目的 `AGENTS.md` 或 `CLAUDE.md` 里写明允许的用量、最高日价、时限和提交条件。让它先预览，保存回执，并在得到你同意后提交。[可复制的助手说明](scenarios/ai-agent.md)

## 反馈问题

```sh
bupt doctor --report
bupt feedback --template
```

反馈请附上命令、时间、错误码和必要的回执。检查诊断和附图，去掉学工号、密码、Key、令牌和二维码后再发。[联系维护者](about/privacy.md)
