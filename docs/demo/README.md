# README 与 GitBook 演示录制

每个动图和截图都用 [VHS](https://github.com/charmbracelet/vhs) 驱动真实编译的 `cmd/bupt`。录制使用私有 Unix Socket、实际控制器、模拟学校平台和回环 SSH 服务；模型、算力池、价格、问题及回答均为演示数据。

## 重录

安装 Go 1.26、VHS、ttyd、FFmpeg、jq 和 Chrome 或 Chromium。终端字体优先用 Noto Sans Mono CJK SC。3 段 TUI GIF 以 104×30（12 fps）录制，`cli-demo` 以 120×30 录制以完整展示算力池表格，`gitbook-shots` 以 108×30 截取 7 张 GitBook 静态 PNG。

```sh
./docs/demo/record.sh
./docs/demo/record.sh tui-compute
./docs/demo/record.sh tui-model tui-integration cli-demo gitbook-shots
```

脚本可分别运行任一 tape，同一仓库内无需事先安装 `bupt` 或登录。每次使用新建的临时配置、控制器和密钥，录制完成后由测试框架关闭并清理。所有断言通过后，原子替换 `docs/demo/assets/` 下的对应 GIF，并同步 TUI 动图与 7 张 PNG 截图到 `docs/guide/.gitbook/assets/`。

## 验证

| 工作流 | 输出与断言 |
| --- | --- |
| `tui-compute` | 按真实键盘流程查看「算力池」与「机型与报价」、新建并核价确认 GPU 服务器、等待就绪、连接 SSH（校验收到 `hostname` 和 `exit`）并仅停机保留分配。同步至 `docs/demo/assets/` 与 `docs/guide/.gitbook/assets/`。 |
| `tui-model` | 进入「对话调试」流式工作台，选密钥发问并校验模拟账本仅新增一次调用，终端显示回答和 Token 用量。 |
| `tui-integration` | 在「接入代码」选择调用密钥并切换 Python 标准库与 `curl`，验证终端复制反馈、导出的 `example.py`/`example.sh` 含 Base URL / 模型 ID / `BUPT_API_KEY`，且不含私密值、不触发推理。 |
| `cli-demo` | 跑真实的模型列表、示例代码、`bupt compute pools`、`catalog`、`estimate`、创建、等待、SSH 和停机，核对模拟平台和 SSH 服务收到的操作。 |
| `gitbook-shots` | 一次截取 7 张文档 PNG（`workbench.png`、`key-scope.png`、`model-catalog.png`、`model-reply.png`、`compute-pools.png`、`gpu-quote.png`、`billing-overview.png`）并校验均为合法 PNG 后同步到 `docs/guide/.gitbook/assets/`。 |

数据与断言位于 [readme_demo_test.go](../../internal/control/readme_demo_test.go)，共用 [真实终端验收夹具](../../internal/control/tui_session_test.go)。普通 `go test ./...` 不依赖浏览器或 VHS。
