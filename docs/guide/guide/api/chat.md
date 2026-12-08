# 对话模型

先选一项类型为「对话」的模型，把调用 ID 填入下面的 `MODEL_ID`。准备好一把允许该模型的 Key，将完整值导出为 `BUPT_API_KEY`。[管理 API Key](keys.md)

## 接口地址与鉴权

| 项目 | 填什么 |
| --- | --- |
| Base URL | 运行 `bupt api guide`，复制 `Base URL` 一行。2026 年 12 月 8 日学校指南显示 `https://myai.bupt.edu.cn/llm-gw/v1` |
| 对话接口 | `POST /chat/completions`，拼在 Base URL 后面 |
| 鉴权 | `Authorization: Bearer <完整 API Key>` |
| 请求与回复 | OpenAI Chat Completions 格式。发 `model` 和 `messages`，从 `choices[0].message.content` 取回答 |

把查到的地址设为 `BUPT_BASE_URL`。例如，查询结果与上表相同时，运行 `export BUPT_BASE_URL='https://myai.bupt.edu.cn/llm-gw/v1'`。装有 `jq` 时，可以让终端直接读取门户公布的值。

```sh
BUPT_BASE_URL="$(bupt api guide --json | jq -er '.data.base_url')" && export BUPT_BASE_URL
```

在校外运行自己的脚本时，学校接入指南要求先连接学校 VPN。请在实际运行 Python 或 curl 的电脑上确认能访问网关。[学校 API 接入指南](https://myai.bupt.edu.cn/apikeys/guide)

## 发送一句话

{% tabs %}
{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL%/}/chat/completions" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 Key}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"MODEL_ID","messages":[{"role":"user","content":"你好"}],"max_tokens":128}'
```
{% endtab %}

{% tab title="Python（OpenAI SDK）" %}
在项目的 Python 环境中安装 `python3 -m pip install openai`。沿用同一终端的两个环境变量，把示例里的 `MODEL_ID` 换成模型 ID。`max_retries=0` 关闭 SDK 的自动重试，方便按一次请求核对用量。[OpenAI Python SDK](https://github.com/openai/openai-python)

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ["BUPT_BASE_URL"],
    api_key=os.environ["BUPT_API_KEY"],
    max_retries=0,
)
reply = client.chat.completions.create(
    model="MODEL_ID",
    messages=[{"role": "user", "content": "你好"}],
    max_tokens=128,
)
print(reply.choices[0].message.content)
```
{% endtab %}
{% endtabs %}

## 用工作台生成同一份请求

在「在线调试」发出问题后选「生成调用代码」。选 **Python 标准库** 或 **curl**，按 **s** 保存新文件。只看示例也可运行下面的命令，预览不会触发模型调用。

```sh
bupt api model example MODEL_ID --text '你好' --format python
```

![模拟工作台里选择模型、切换 Python 和 curl 并预览调用代码](../../.gitbook/assets/tui-integration.gif)

## 文本多轮、流式和工具调用

2026 年 12 月 8 日，学校 Chat Completions 示例列出 `deepseek-v4-flash`、`deepseek-v4.1-flash` 和 `qwen3.8-27b`。bupt 工作台每次发送一条文本消息、显示完整回复。要管理对话历史或边生成边显示，可在自己的程序里使用下面的接口字段。[学校模型与计费目录](https://myai.bupt.edu.cn/apikeys/models) · [学校 API 接入指南](https://myai.bupt.edu.cn/apikeys/guide)

| 需求 | 学校接入指南给出的用法或验证范围 |
| --- | --- |
| 文本多轮 | 客户端保存历史。下一次请求时按顺序把此前的用户问题、`assistant` 回答和本次新问题放入 `messages` |
| 流式文本 | 在 Chat Completions 请求中设置 `stream: true`，逐块读取新增的回复文本 |
| 工具调用、图片输入 | 指南给出的基础 `content` 示例是文本。目前未公布上述三个生产模型逐个支持工具调用或图片输入的验证结果 |
| Responses API / Codex 接口 | 学校将生产兼容性标为「未验证」。文档中列出的工具调用等测试来自模拟上游的桥接测试 |

<!-- 【待确认：学校公布生产模型的工具调用、图片输入或 Responses 兼容清单后，更新对应模型及支持范围】 -->

HTTP 401 时检查 Key 和启用状态，403 时检查模型授权和额度。若 bupt 报 `MODEL_RESULT_UNKNOWN`，先查最近用量再决定是否重发。[错误码](../../reference/errors.md)
