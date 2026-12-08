# bupt 是什么

bupt 让北邮师生在终端里用校园账号调模型、申请 GPU、连接服务器和查账单。运行 `bupt tui` 打开工作台。学校会话有效时，可以接着上次的工作继续操作。

![工作台首页，R 进入模型 API，S 进入裸算力服务器，U 查看余额与用量](.gitbook/assets/workbench.png)

## 选一条路线开始

| 你想做什么 | 从这里开始 |
| --- | --- |
| 第一次使用，用手机登录学校账号 | [安装与登录](quickstart/install.md) |
| 问模型一个问题，把回答打印在自己的 Python 程序里 | [5 分钟调通模型](quickstart/first-model.md) |
| 在远程 GPU 上运行自己的代码 | [5 分钟跑通 GPU](quickstart/first-gpu.md) |
| 让 Claude Code、Codex 等助手提交实验并跟踪结果 | [让 AI 助手帮你管服务器](scenarios/ai-agent.md) |
| 已经会用 SSH，想查一条命令 | [命令速查](reference/commands.md) |

## 平台上有什么

**模型 API** 适合聊天、问答和检索。学校运行模型，你用 API Key 发送请求，按模型公布的输入、输出 token 价格结算。首页按 **R** 选模型、管理 Key、试发请求。

**GPU 实例** 适合训练和需要自选软件环境的实验。你按模板申请机器，通过 SSH 上传、运行自己的代码。计算资源从分配起计费，到归还时结束。首页按 **S** 管理实例，按 **U** 核对用量和余额。[账单与余额](guide/billing.md)

在校外连接实例，需要可达的 SSH 地址或已配置的中继。首次登录、日价确认、后台作业和文件传输都有对应的终端命令。[连接与传文件](guide/compute/connect.md)

{% hint style="info" %}
bupt 由个人维护。学校负责账号、审批、配额和结算。登录会话和密钥保存在你选择的控制器上。[个人项目与隐私](about/privacy.md)
{% endhint %}
