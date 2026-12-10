# 术语表

| 术语 | 在 `bupt` 中的含义 |
| --- | --- |
| **控制器（agent）** | 在后台运行的守护进程（默认在本机），负责维护学校会话、加密保管托管密钥、跟踪作业并在到期时执行清理策略 |
| **工作区** | `bupt` 保存配置、状态库与控制器连接信息的目录，本机默认位于 `~/.bupt/` |
| **profile** | 一组命名的账号和连接配置；续查作业或恢复状态时需与提交时使用同一个 profile 和控制器 |
| **WebVPN** | 学校提供的校外 Web 访问入口；校外执行 `bupt login` 时会先完成此步扫码，再进行统一身份认证 |
| **API Key / Key ID** | **Key ID** 是供 `bupt` 命令选择控制器托管密钥的编号；**完整 API Key** 是导出后填进程序或第三方客户端的真实密钥 |
| **Base URL** | 学校模型网关的接口地址前缀（可用 `bupt api guide` 查询，例如 `https://myai.bupt.edu.cn/llm-gw/v1`） |
| **Token** | 模型分词器处理文本的计量单位；不同模型对同一段中文的切分数量不同，计费以网关实际返回的 Token 数为准 |
| **模板 / 规格（Spec）** | 学校发布的硬件资源、镜像及可调配置组合；创建实例的 `--spec` 接受模板 ID 或精确名称 |
| **算力池（Compute Pool）** | 学校按 GPU/CPU 硬件划分的物理调度池；通过 `bupt compute pools` 或工作台「算力池」可查看可调度宿主机负载、维护节点、排队位次与预计释放时间 |
| **预设（Preset）** | 本地或项目 `.bupt.toml` 中保存的常用模板与运行策略组合，避免每次手写长串 `SPEC_ID` |
| **实例** | 按模板申请的远程计算节点（单节点或多节点） |
| **计算预留** | 学校分配给实例的 GPU、CPU 和内存资源；**停机（`stop`）保留预留继续计费，归还（`release`）后停止计算计费** |
| **回收站** | 实例释放计算预留后的存放状态，保留实例磁盘与软件环境，可通过 `restore` 重新核价分配算力 |
| **持久存储** | 独立于单个实例磁盘的学校存储空间（`bupt compute storage`），适合大数据集与长期权重备份 |
| **操作 ID** | 单次创建、停机、释放或恢复等生命周期请求的回执编号，供 `compute instance wait --operation` 续等 |
| **作业 / 作业 ID** | 由控制器托管在实例上运行的一次后台程序及其编号，供 `compute job show / logs / wait / cancel` 追踪 |
| **托管周期（Lease）** | 绑定在实例上的有限运行时限和到期清理策略，可用 `bupt compute lease` 查看、调整或续期 |
| **dry-run** | 预览模式（`--dry-run`），用于在不实际花钱或提交的前提下校验参数、查询学校实时日价或预览请求体 |
| **SSH / SFTP** | 远程安全终端与文件传输协议，分别对应 `bupt ssh` 与 `bupt cp` / `sftp` |
| **SSH 中继** | 校外连接无法直连的校内 GPU 实例时，用作反向隧道跳板的自备 Linux 服务器 |
| **agent_guard** | 写在全局 `~/.bupt/config.toml` 中的控制器硬预算上限（日价、运行时长、是否允许自动续期），项目配置不可覆盖 |
| **MCP（`bupt mcp`）** | Model Context Protocol；通过 `bupt mcp` 启动的 stdio 服务，供 Cursor、Cherry Studio、Claude Desktop 等客户端直接调用算力工具 |
| **WSL2** | Windows 下的原生 Linux 运行环境；Windows 用户在 WSL2 终端内安装和运行 `bupt` |
