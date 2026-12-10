# 常见问题

按具体现象快速定位原因；详细操作步骤请点击对应章节链接。

## 安装与登录

### 打开新终端提示 `bupt: command not found`
先运行 `~/.local/bin/bupt --version`。如果能输出版本号，说明安装成功只是当前 shell 未加载 `~/.local/bin`，将其加入你的 shell `PATH` 即可。GitHub 下载受阻时可改用离线 ZIP 安装（见[安装与登录](../getting-started/install.md)）。

### 提示 `AGENT_NOT_RUNNING`
本机控制器未启动。打开 `bupt tui` 按提示启动控制器；Linux 或 WSL2 缺少用户级 systemd 时选择「作为本机进程启动」（CLI 可用 `bupt init --install=false`）。完成后用 `bupt agent status` 确认。

### 扫码后没有进入首页
留意当前扫码标题是 **WebVPN** 还是 **统一身份认证**，确认手机端已点击允许。二维码过期重新运行 `bupt login` 即可；有效阶段会自动跳过，更换网络出口或会话过期时会重新要求扫码。

### 提示 `AUTH_CONFIRM_REQUIRED` 要替换另一个会话
说明你的校园账号在另一台设备或浏览器上有活跃 WebVPN 登录，强行接管可能让另一处会话失效。仅在你本人确认接管时执行 `bupt auth confirm --take-over`。

## 模型 API

### 校外 `bupt` 能查模型，为什么我自己的 Python / Cursor 连不上？
`bupt` 管理命令通过 WebVPN 扫码通信，但你自己的 Python 脚本、Cursor 或 Cherry Studio 是**直接向学校模型网关发请求**，在校外必须先在发起请求的电脑上连接学校 VPN（详见[开始前：额度与网络](../getting-started/prerequisites.md#2-校外网络要求)）。

### 调用返回 HTTP 401 或 403
* **401**：检查传给程序或客户端的是不是**导出的完整 API Key**（常见错误是把 `bupt api key` 列表里的 `KEY_ID` 填了进去），以及该 Key 是否仍处于启用状态。
* **403**：检查该 Key 是否勾选授权了目标 `MODEL_ID`，以及账号配额。

### 选了模型却无法聊天，或输入长文本报 HTTP 413
* 先在 `bupt api model` 中确认模型类型：对话用「对话」模型，向量和重排模型不能走 `/chat/completions`。
* 部分向量/重排模型（如 `bge-large-zh-v1.5`、`bge-reranker-large`）单条输入上限为 **512 token**，超限会返回 HTTP 413，长文本请切块或换用支持 8,192 token 的模型（见[向量与重排](../api/embedding-rerank.md)）。

### 积分快用完了怎么补充？
模型与 GPU 积分独立扣减、不能互通。当门户「算力余额」低于 **100 点**时，可在网上服务大厅提交续用申请（每份默认 1,000 点），详见[余额、账单与续用申请](../account/billing.md#3-初始积分与续用申请)。

## GPU 实例

### 为什么我已经 `stop` 停机了，账单还在涨？
**停机（`stop`）只关闭机器，不会归还 GPU/CPU/内存预留，计算资源仍按原价计费。** 必须执行 `bupt compute instance release NAME --wait` 归还算力，计算资源才停止计费。释放后仍会每天出现实例磁盘的存储详单，按学校《计费统计》该存储详单不扣点（见[实例状态与计费周期](../compute/overview.md)）。

### 一直在审批或排队怎么办？怎么看学校有没有空卡？
先运行 `bupt compute pools`（或在工作台按 `2` → `←/→` 切到**「算力池」**，排队实例详情页也可直接点**「查看算力池排队」**）查看当前各资源池的真实负载：
* 列表按 **`已用 / 总量`** 显示可调度宿主机的占用情况，标有「维护（暂停分配）」的宿主机即使有空卡也不会参与调度；
* 点进池详情可以看到完整排队队列（自己的实例会以 `★ 我的排队` 高亮当前位次）以及最快预计释放时间；
* 用 `bupt compute instance wait --operation OPERATION_ID` 可续等，在工作台按 `r` 可随时刷新；注意排队时间也计入托管运行上限，不想继续等时可用 `bupt compute instance cancel-queue NAME`（或在工作台点「取消排队」）撤回。

### SSH 连不上，或者校内能连、校外超时？
在工作台连接失败时会自动按原因给出对应的一键修复按钮（如输入实例终端密码、刷新主机指纹、切换 `tmux` 防断线重连或改用校外免中继的「学校终端」）；也可以按 `c` 打开「更多连接方式」一键配置 VS Code Remote-SSH 或进入「学校终端」。命令行排查：先用 `bupt compute instance show NAME` 确认运行状态，缺终端密码运行 `bupt auth access` 后重新 `wait`，校外应急可用 `bupt console NAME`，长期校外直连见[连接、端口转发与文件传输](../compute/connect-and-files.md#连不上时怎么排查)。

### 为什么 ARM 资源池报价显示 0 积分？
学校裸算力平台目前对 `ARM资源池`（纯 CPU 机型）的计费单价配置为 `0 积分/天`（平台免费），因此实时估价与实际结算均为 0 分，界面会标注「平台免费」以区别于报价加载失败。注意 ARM 实例仍占用个人实例数量和 CPU/内存配额，用完记得释放或删除。

### 关掉终端后，刚提交的申请或训练作业还在吗？
在。实例操作凭操作 ID 续等，后台作业凭作业 ID 用 `bupt compute job show / logs` 续查（忘了 ID 用 `bupt compute job ls` 找回）。若提交时断线没拿到回执，见[错误码与断线恢复](errors.md#3-超时断线与结果未知怎么恢复)。

## AI 助手

### 远程终端看不到扫码图片怎么办？
让助手执行 `bupt auth poll --agent --output table` 打印等宽字符二维码，在终端直接扫码；平时轮询可用 `bupt auth poll --agent --wait-change 15s` 减少空轮询。确认完成看 `stage=complete` 且 `state=authenticated`（详见[让 AI 助手操作 bupt](../advanced/ai-agent.md)）。

### 如何防止助手未经我同意就花积分？
可以叠加两层保护：
1. 运行 `bupt skill install --claude --codex` 安装官方 Skill / `AGENTS.md` 规范，约定所有计费操作先 `--dry-run` 展示日价和时限，经你确认后再提交；
2. 在全局 `~/.bupt/config.toml` 配置 `[agent_guard]` 硬上限（`bupt config set agent_guard.max_points_per_day 20`、`agent_guard.max_runtime 4h` 后执行 `bupt agent reload`），由控制器直接拦截超额请求（详见[让 AI 助手操作 bupt](../advanced/ai-agent.md)）。

---

## 问题反馈

运行下面两条命令收集脱敏诊断与反馈模板，检查并删除学工号、密码、完整 API Key、令牌和二维码后再发送给维护者（联系方式见[数据隐私、更新与卸载](../account/privacy.md#5-问题反馈)）：

```sh
bupt doctor --report
bupt feedback --template
```
