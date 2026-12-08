# 更新日志

这里记录影响日常使用的版本变化。用 `bupt --version` 核对已安装的版本，在发行页下载对应的安装包和校验文件。[全部发行版本](https://github.com/ppppangu/bupt-cli/releases)

## v0.2.1（2026-11-27）

默认安装会为常见 shell 配置 `~/.local/bin` 的 PATH。安装后打开新终端，运行 `bupt tui`，按首页提示设置工作区并登录。[v0.2.1 发行说明](https://github.com/ppppangu/bupt-cli/releases/tag/v0.2.1)

## v0.2.0（2026-11-27）

- 支持从 GitHub Release 一条命令安装，会按架构选择二进制并校验 SHA-256。
- AI 助手可用 `bupt login --agent` 取得扫码图片，用 `bupt auth poll --agent` 推进登录。
- 作业提交后等待超时会带回作业 ID 和续等命令。`bupt help --all --json` 可导出命令索引。[v0.2.0 发行说明](https://github.com/ppppangu/bupt-cli/releases/tag/v0.2.0)

## 学校平台改版后怎么办

可以从[学校模型门户](https://myai.bupt.edu.cn/)或[裸算力平台](https://gpuhub.bupt.edu.cn/)登录网页版，核对原来的实例、申请或模型用量。已有操作先按回执查询。CLI 持续出错时，请附上版本、发生时间、出错命令和 `bupt doctor --report` 的脱敏诊断。[反馈方式](about/privacy.md)
