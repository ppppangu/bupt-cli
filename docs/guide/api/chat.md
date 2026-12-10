# 对话补全（Chat）

学校模型网关提供兼容 **OpenAI Chat Completions** 协议的对话接口。开始前请准备一个类型为「对话」的 `MODEL_ID` 及已授权该模型的 API Key（见[API Key 管理](keys.md)）。

## 接口规范

| 配置项 | 值 |
| --- | --- |
| **Base URL** | `https://myai.bupt.edu.cn/llm-gw/v1`（可用 `bupt api guide` 实时核对） |
| **端点路径** | `POST /chat/completions` |
| **鉴权头** | `Authorization: Bearer <完整 API Key>` |
| **校外访问** | 自写程序直连网关前，请在本机**连接学校 VPN**（参考[学校接入指南](https://myai.bupt.edu.cn/apikeys/guide)） |

如果你希望在脚本中动态读取网关地址，可在环境变量中设置：

```sh
export BUPT_BASE_URL="https://myai.bupt.edu.cn/llm-gw/v1"
# 或装有 jq 时从门户动态读取：
# export BUPT_BASE_URL="$(bupt api guide --json | jq -er '.data.base_url')"
```

## 1. 发送一次对话请求

{% tabs %}
{% tab title="Python（OpenAI SDK）" %}
安装 SDK：`python3 -m pip install openai`。设置 `max_retries=0` 可避免异常时自动重试导致重复扣费。

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ.get("BUPT_BASE_URL", "https://myai.bupt.edu.cn/llm-gw/v1"),
    api_key=os.environ["BUPT_API_KEY"],
    max_retries=0,
)

reply = client.chat.completions.create(
    model="MODEL_ID",
    messages=[{"role": "user", "content": "用一句话说明什么是向量检索。"}],
    max_tokens=128,
)
print(reply.choices[0].message.content)
```
{% endtab %}

{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL:-https://myai.bupt.edu.cn/llm-gw/v1}/chat/completions" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 BUPT_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "MODEL_ID",
    "messages": [{"role": "user", "content": "用一句话说明什么是向量检索。"}],
    "max_tokens": 128
  }'
```
{% endtab %}

{% tab title="bupt CLI" %}
无需导出明文 Key，直接用控制器保管的 `KEY_ID` 发起单轮提问（可加 `--dry-run` 仅预览请求体，不计费）：

```sh
bupt api model invoke MODEL_ID --key KEY_ID --text '用一句话说明什么是向量检索。' --max-tokens 128
```
{% endtab %}
{% endtabs %}

## 2. 多轮对话与流式输出

`bupt tui` 的**「对话调试」**工作台已原生支持流式输出与会话内多轮上下文（不写入磁盘）。需要在自己的程序里保持上下文或打字机式流式显示时，按标准 OpenAI 格式传入 `messages` 历史或开启 `stream=True`：

{% tabs %}
{% tab title="流式输出（Streaming）" %}
```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ.get("BUPT_BASE_URL", "https://myai.bupt.edu.cn/llm-gw/v1"),
    api_key=os.environ["BUPT_API_KEY"],
    max_retries=0,
)

stream = client.chat.completions.create(
    model="MODEL_ID",
    messages=[{"role": "user", "content": "列出学习 PyTorch 的 3 个步骤。"}],
    stream=True,
)
for chunk in stream:
    delta = chunk.choices[0].delta.content
    if delta:
        print(delta, end="", flush=True)
print()
```
{% endtab %}

{% tab title="多轮对话" %}
客户端自行维护历史消息列表，每次请求把之前的 `user` 与 `assistant` 消息按顺序一起发送：

```python
messages = [
    {"role": "system", "content": "你是一名简洁的计算机助教。"},
    {"role": "user", "content": "什么是过拟合？"},
    {"role": "assistant", "content": "模型在训练集上表现很好，但在未见过的测试数据上泛化能力差。"},
    {"role": "user", "content": "给我两个最常用的缓解方法。"},
]

reply = client.chat.completions.create(
    model="MODEL_ID",
    messages=messages,
    max_tokens=256,
)
print(reply.choices[0].message.content)
```
{% endtab %}
{% endtabs %}

## 3. 生成不依赖第三方包的示例代码

如果项目不方便安装 `openai` 包，可以让 `bupt` 直接生成纯 Python 标准库或 `curl` 模板（预览不会发起真实调用）：

```sh
bupt api model example MODEL_ID --text '你好' --format python
bupt api model example MODEL_ID --text '你好' --format curl
```

在工作台 `bupt tui api` → **「接入代码」**（或对话台浏览态按 `g`）里，可选择目标模型与调用密钥，一键复制 Base URL、认证 Header 或环境变量设置命令；选定密钥后，Python 标准库与 `curl` 示例代码会自动附带该密钥的 `export BUPT_API_KEY="$(bupt api key export ...)"` 准备步骤（绝不直接泄露明文），按 **`c`** 复制或按 **`s`** 保存为新文件：

![在工作台选择密钥、切换 Python 标准库与 curl 预览并复制调用代码（演示数据）](../.gitbook/assets/tui-integration.gif)

## 4. 协议支持范围与常见报错

| 能力 | 当前支持情况 |
| --- | --- |
| 文本单轮 / 多轮对话 | 支持（标准 `messages` 格式） |
| 流式输出（`stream: true`） | 支持 |
| 工具调用（Function Calling） / 图片输入 | 学校接入指南目前仅提供纯文本示例，未公布各生产模型逐项验证清单，使用前建议先做单次小额验证 |
| OpenAI Responses API / Codex 接口 | 学校目前将其标注为「生产环境未验证」 |

* **HTTP 401**：检查是否误填了 `KEY_ID`（应填导出的完整 Key），以及该 Key 是否处于启用状态。
* **HTTP 403**：检查该 Key 的授权模型列表是否包含当前 `MODEL_ID`，以及账号配额。
* **HTTP 402**：模型账户余额不足，运行 `bupt api usage --field balance` 核对并按[余额、账单与续用申请](../account/billing.md)续用。
* **`MODEL_RESULT_UNKNOWN`**：网络在收到响应前中断，网关可能已经扣费。先运行 `bupt api usage` 核账，确认可再次调用后再按错误提示加 `--resend-after REQUEST_ID` 重发（详见[错误码与断线恢复](../reference/errors.md)）。

---

**下一步**：做检索与 RAG → [向量与重排](embedding-rerank.md)，或直接[接入第三方客户端](integrations.md)。
