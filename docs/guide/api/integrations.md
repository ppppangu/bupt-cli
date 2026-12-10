# 接入第三方客户端

任何支持 **OpenAI Chat Completions** 自定义服务商的客户端（Cherry Studio、Cursor、ChatBox 等），都可以直接使用学校模型 API。

建议先在[API Key 管理](keys.md)里为每个客户端单独建一把 Key，并导出完整值，方便日后核对消耗或单独吊销。

## 准备三项配置

| 客户端字段 | 填写内容 | 获取方式 |
| --- | --- | --- |
| **Base URL / API 地址** | `https://myai.bupt.edu.cn/llm-gw/v1` | 运行 `bupt api guide` 核对最新值 |
| **API Key** | 导出的**完整 API Key**（不是 `KEY_ID`） | 工作台「API 密钥」点进密钥按 `c` 一键复制，或 `bupt api key export KEY_ID --file ...` |
| **模型 ID** | 该 Key 有权调用的对话模型调用 ID，严格按原样填写 | `bupt api model` |

{% hint style="warning" %}
**校外使用提醒**：请求由客户端直接发往学校模型网关。在校外使用时，请先在**发出请求的那台电脑**上连接学校 VPN。此外，如果客户端使用云端服务器中转你的请求（而非本地直连），中转服务器将无法访问校内网关。
{% endhint %}

## Cherry Studio

1. 打开 **设置 → 模型服务**，添加自定义服务商（例如命名为 `北邮`），接口类型选择 **OpenAI 兼容**。
2. 填入导出的完整 API Key 与 Base URL，然后观察界面下方显示的**最终请求地址预览**：
   * 最终地址应恰好以 `/llm-gw/v1/chat/completions` 结尾；
   * 如果当前版本的 Cherry Studio 自动追加 `/v1/chat/completions`，地址栏只需填到 `https://myai.bupt.edu.cn/llm-gw`，避免出现重复的 `/v1/v1`。（参考[Cherry Studio 自定义服务商文档](https://cherryai.com/docs/zh-cn/pre-basic/providers/zi-ding-yi-fu-wu-shang/)）
3. 手动添加学校目录中的模型 ID，打开服务商开关，新建对话并选中该模型发一句测试问题。

## Cursor

1. 打开 **Cursor Settings → Models → API Keys**，填入导出的完整 API Key，开启 **Use OpenAI API Key**。
2. 开启 **Override OpenAI Base URL**，填入完整 Base URL（结尾保留 `/v1`，即 `https://myai.bupt.edu.cn/llm-gw/v1`）。
   > 注意：覆盖 OpenAI Base URL 可能会影响其他依赖默认 OpenAI 端点的模型；若使用团队版账号且禁用了个人 Key，需先确认团队策略。
3. 在模型列表中添加名称与学校调用 ID 完全一致的自定义模型并勾选启用。
4. 新开一个普通聊天窗口，手动切换到该模型发一句短问题。

{% hint style="info" %}
目前建议在第三方客户端中仅用于**普通文本对话**。学校网关对生产模型的工具调用（Agent/Tool Calling）和 OpenAI Responses 协议尚未公布完整兼容验证，开启依赖这些特性的高级代理模式可能报错。
{% endhint %}

## 验证是否接通

客户端收到正常回复后，运行下面命令核对今天是否新增了对应调用记录（注意客户端的「测试连接」按钮有时也会发一次实际推理请求并产生极少量扣费）：

```sh
bupt api usage --days 1
```

如果遇到 `401` 或 `403`，依次检查：① 是否填了完整 Key（而非 `KEY_ID`）；② Key 是否启用且勾选了该模型；③ Base URL 是否拼错或重复了 `/v1`。更多报错见[错误码与断线恢复](../reference/errors.md)。
