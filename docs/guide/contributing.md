# 帮忙改文档

这本 GitBook 的源文件在仓库 `docs/guide/`。新增或移动页面时更新 `SUMMARY.md`，并在 `.gitbook.yaml` 将旧页面地址直接指向新文件。站内链接使用相对 Markdown 路径，站内图片放在 `.gitbook/assets/`。[文档源文件](https://github.com/ppppangu/bupt-cli/tree/main/docs/guide)

## 新内容放在哪里

| 内容 | 位置 |
| --- | --- |
| 让读者第一次得到模型回复或验证 GPU 的必要步骤 | `quickstart/` |
| 模型 Key、算力资源、账单等日常操作 | `guide/` |
| 一个从准备到验收的完整实验，或第三方工具接入 | `scenarios/` |
| 命令、错误、术语 | `reference/`，常见问题从 `faq.md` 链过去 |
| 已经发布的用户可见变化 | `changelog.md`，附发行说明 |

每页先写读者要做什么、需要什么，再给步骤和成功标志。工作台与 CLI 有对应操作时可并列使用 GitBook tabs。涉及积分或数据删除时，把后果写在提交之前。命令速查保留常用例子，折叠的完整命令索引从发行版的 `bupt help --all --json` 生成。

```sh
make build
python3 scripts/sync_gitbook_commands.py
```

## 发布前查占位符

| 标记 | 什么时候使用 |
| --- | --- |
| `【截图：…】` | 缺静态操作图，写明要看哪个字段 |
| `【动图：…】` | 缺操作录屏，写明起点和可见的成功标志 |
| `【待填：…】` | 缺学校公布的链接、数据或联系方式 |
| `【待确认：…】` | 行为还需核实，写明适用版本和所需证据 |

在仓库根目录运行下面的命令。待补项目放在相应段落的 Markdown 注释里，读者仍可按正文完成操作。核实后把结论或媒体放到该处并删除标记。模型列表和价格等实时数据优先给查询入口。

```sh
rg -n '【' docs/guide --glob '*.md' --glob '!contributing.md'
```

## 截图与终端录屏

沿用现有演示的字体、宽度和配色。截图注明是模拟数据，保持读者要核对的字段清晰。使用模拟账号和无效二维码，遮盖学工号、完整 Key、令牌和私钥。提交前从读者看到的图片尺寸检查文字是否可读。

项目用 VHS 脚本复现终端操作，脚本在 `docs/demo/tapes/`。下面的命令在仓库根目录运行，使用模拟学校服务。生成后，把本次更新且在书中引用的同名 GIF 复制到 `docs/guide/.gitbook/assets/`。检查动图的最后一屏是否确实展示了正文描述的结果。[项目录制说明](https://github.com/ppppangu/bupt-cli/blob/main/docs/demo/README.md) · [VHS](https://github.com/charmbracelet/vhs)

```sh
./docs/demo/record.sh tui-model tui-integration tui-compute
```

修改命令示例时，用同一版 `bupt help 命令路径 --json` 核对参数。涉及计费、数据保留或权限的结论，应注明学校策略或指向能读出当前账号实际值的操作。
