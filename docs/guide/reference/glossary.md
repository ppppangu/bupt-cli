# 术语表

| 术语 | 在 bupt 里的含义 |
| --- | --- |
| 工作区 | 一套配置、状态和控制器连接信息。默认安装使用本机的 `~/.bupt/` |
| profile | 一组命名的账号和连接配置。同一控制器下续查作业时，使用提交时的 profile |
| 本机控制器（agent） | 运行在电脑上的后台程序，负责联系学校、保存会话、跟踪作业并执行已配置的清理 |
| AI 助手 | 使用 CLI 帮你执行命令的工具，例如 Codex、Claude Code。本人仍需完成扫码并授权费用 |
| 模板 / 规格 | 学校发布的硬件、镜像和可调整资源配置。创建实例的 `--spec` 接受模板 ID |
| 实例 | 按所选模板申请的远程机器，可有一个或多个节点 |
| 计算预留 | 学校为实例分配的 GPU、CPU、内存等资源。停机和归还预留是两次不同的状态变化 |
| 作业 | 在实例上托管运行的一次程序，有日志、退出状态和清理策略 |
| 操作 ID | 一次创建、停机或释放等操作的回执编号，用 `compute instance wait --operation` 续等 |
| 作业 ID | 提交后台程序时返回的编号，用 `compute job show`、`logs` 和 `wait` 查同一次运行 |
| API Key / Key ID | 完整 Key 用于请求网关。ID 用于 bupt 命令选择控制器托管的那把 Key |
| Base URL | 学校模型网关的公共地址前缀。用 `bupt api guide` 获取 |
| token | 模型分词器处理文本的单位。不同模型对同一段中文的切分可能不同，用量以网关返回的 token 数为准 |
| dry-run | 在支持的命令中用 `--dry-run` 检查将提交的操作或请求。实例预览包含可核对的日价 |
| SSH / SFTP | 分别用于远程终端连接和文件传输。[OpenSSH 手册](https://www.openssh.com/manual.html) |
| WSL2 | Windows 上运行 Linux 环境的方式。Windows 用户在这个 Linux 环境里安装 bupt。[微软安装说明](https://learn.microsoft.com/zh-cn/windows/wsl/install) |
| WebVPN | 学校的校外 Web 访问入口。bupt 可能先要求完成此处认证，再进行统一身份认证 |
