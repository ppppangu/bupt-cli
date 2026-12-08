# 接入 Cursor、Cherry Studio 等工具

先在工作台[调通一个对话模型](../quickstart/first-model.md)。下面使用学校网关的 **OpenAI Chat Completions** 接口。给客户端单独建一把只授权目标模型的 Key，方便之后停用和核对用量。

| 客户端所需信息 | 从哪里取 |
| --- | --- |
| Base URL | `bupt api guide` 输出的学校网关地址，保留完整服务路径，例如 `https://myai.bupt.edu.cn/llm-gw/v1` |
| API Key | 从已托管的 Key 导出完整值。`bupt api key` 显示的 ID 只供 bupt 命令使用。[管理 API Key](../guide/api/keys.md) |
| 模型 ID | `bupt api model` 里该 Key 有权调用的对话模型 ID，按原样填写 |

学校要求校外访问先连接学校 VPN。检查连接时要看实际发送请求的那一端能否访问网关。下面的设置用于普通文本对话。使用 Responses 或工具调用的功能，还要核对对应协议和模型的支持范围。[学校 API 接入指南](https://myai.bupt.edu.cn/apikeys/guide)

## Cherry Studio

1. 在「设置」→「模型服务」中添加自定义服务商，例如命名为 `北邮`，选择 OpenAI 兼容的对话端点。
2. 填入完整 Key 和网关地址。看客户端的最终请求地址，应恰好以 `/llm-gw/v1/chat/completions` 结尾。如果该版本会自动追加 `/v1/chat/completions`，在地址栏填到 `/llm-gw`，避免重复 `/v1`。[模型服务设置](https://cherryai.com/docs/zh-cn/pre-basic/settings/providers/)
3. 手动添加学校目录里的模型 ID，启用服务商。新建对话，选刚添加的模型，发一句短问题，拿到回答后到 bupt 里核对用量。[添加自定义服务商](https://cherryai.com/docs/zh-cn/pre-basic/providers/zi-ding-yi-fu-wu-shang/)

<!-- 【截图：Cherry Studio 自定义服务商、最终请求地址和模型 ID，密钥打码】 -->

## Cursor

1. 打开 **Cursor Settings → Models → API Keys**。填入学校 Key，启用 **Use OpenAI API Key**。
2. 启用 **Override OpenAI Base URL**，填写 `bupt api guide` 给出的完整 Base URL，结尾保留 `/v1`。这项覆盖设置可能影响其他 OpenAI 模型。
3. 在模型列表添加或选中名称与学校调用 ID 完全一致的模型。新开聊天，手动选中它并发一句短问题。如果团队禁用了个人 API Key，请先确认团队设置。[Cursor 支持团队的配置说明](https://forum.cursor.com/t/how-to-adjust-settings-for-custom-added-models/173253)

<!-- 【截图：Cursor 模型页的 Base URL 开关与自定义模型，密钥打码】 -->

## 怎么判断接通了

普通对话返回回答后，用 `bupt api usage --days 1` 查看对应时段的调用。连接检查和对话都可能消耗积分。这里给出的是客户端配置方法，学校对生产环境 Responses/Codex 的兼容性仍标为「未验证」。出现 401 或 403 时，检查完整 Key 和模型授权。[对话模型的能力说明](../guide/api/chat.md) · [错误码](../reference/errors.md)
