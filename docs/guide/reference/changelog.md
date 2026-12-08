# 更新日志

记录影响日常使用的正式版本变更。运行 `bupt --version` 核对当前版本，在[GitHub Releases](https://github.com/ppppangu/bupt-cli/releases)下载对应安装包与 SHA-256 校验文件。

## v0.2.1（2026-11-27）

* 默认安装器会自动为常见 shell 配置 `~/.local/bin` 的 `PATH`，安装后新开终端运行 `bupt tui` 按提示完成初始化与扫码登录即可。[查看 v0.2.1 发行说明](https://github.com/ppppangu/bupt-cli/releases/tag/v0.2.1)

## v0.2.0（2026-11-27）

* 支持从 GitHub Release 一条命令在线安装，自动匹配平台架构并校验 SHA-256。
* 新增 AI 助手登录协议：`bupt login --agent` 获取扫码步骤图片，`bupt auth poll --agent` 推进轮询。
* 作业提交等待超时时返回作业 ID 与续等提示；新增 `bupt help --all --json` 导出完整命令索引。[查看 v0.2.0 发行说明](https://github.com/ppppangu/bupt-cli/releases/tag/v0.2.0)

## 学校平台改版后如何应急

如果学校门户或接口改版导致 `bupt` 暂时不可用：

1. 直接通过浏览器访问[学校模型门户](https://myai.bupt.edu.cn/)或[裸算力平台](https://gpuhub.bupt.edu.cn/)核对正在运行的实例、申请进度和账单，及时手动停机释放不需要的算力；
2. 已有 `bupt` 操作先保留原回执 ID；
3. 运行 `bupt doctor --report` 与 `bupt feedback --template`，脱敏后附上版本号、出错命令和发生时间提交反馈（见[数据隐私、更新与卸载](../account/privacy.md#5-问题反馈)）。
