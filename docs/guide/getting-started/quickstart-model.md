# 快速开始：调用模型

下面走一遍模型调用的基本流程：创建一把限定模型的 API Key，在终端试问一次，再用 Python 或 `curl` 接入自己的程序。

开始前请先完成[安装与登录](install.md)，并确认账号有剩余模型积分（查看方法见[余额、账单与续用申请](../account/billing.md)）。

## 1. 查看可用模型并创建 API Key

先记下模型的调用 ID，再创建一把只授权该模型的 Key，方便按用途区分和随时删除。

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui api`，用 `←/→` 切到**「模型与价格」**，选一个类型为「对话」的模型，记下它的调用 ID 和输入/输出单价。
2. 切回**「API 密钥」**，按 `n` 新建，填写用途名称（如 `homework`）后回车自动跳到模型列表。
3. 用方向键移到目标模型，按 `Space` 勾选，再直接按 `Enter` 弹出确认框并提交创建。

![创建 API Key 时勾选授权模型（演示数据）](../.gitbook/assets/key-scope.png)
{% endtab %}

{% tab title="命令行" %}
查出对话模型的调用 ID，再创建一把只授权该模型的 Key（将 `MODEL_ID` 替换为实际调用 ID）：

```sh
bupt api model
bupt api key create homework --model MODEL_ID
bupt api key
```

从最后一条命令的输出里记下新密钥的 `KEY_ID`。
{% endtab %}
{% endtabs %}

{% hint style="info" %}
`bupt api key` 列表里的 `KEY_ID` 只用于 `bupt` 内部命令（如 `invoke`、`export`）；写进 Python 程序或 Cursor、Cherry Studio 等客户端的，是第 3 步导出的完整 API Key。
{% endhint %}

## 2. 在终端里试问一次

先不用写代码，直接在终端确认模型和 Key 都能正常工作。

{% hint style="warning" %}
浏览模型目录和生成示例代码不扣费；发送对话请求或运行外部脚本后，会按实际 Token 用量扣除模型积分。
{% endhint %}

{% tabs %}
{% tab title="工作台" %}
在 `bupt tui api` 中按 `←/→` 切到**「对话调试」**并回车**「开始多轮流式对话」**（或在「模型与价格」点进任意模型选择「开始对话与调试」）：
1. 直接在底部输入框输入 `GPU 和 CPU 有什么区别？`，按 `Enter` 发送（若尚未选择密钥会自动弹出密钥选择或创建框；`Ctrl+J` 或 `Alt+Enter` 换行）；
2. 上方会流式显示回答、耗时和网关返回的 Token 用量；
3. 按 `Esc` 切到浏览态快捷栏后，可按 `m` 换模型、`k` 换密钥、`g` 导出接入代码或按 `t` 切换向量/相似度/重排直调任务。

![在工作台选择模型与 Key 并查看回复和 Token 用量（演示数据）](../.gitbook/assets/tui-model.gif)

![在线调试返回结果（演示数据）](../.gitbook/assets/model-reply.png)
{% endtab %}

{% tab title="命令行" %}
直接用控制器保存的 Key 发起一次单轮对话（替换 `MODEL_ID` 和 `KEY_ID`）：

```sh
bupt api model invoke MODEL_ID --key KEY_ID --text 'GPU 和 CPU 有什么区别？'
```
{% endtab %}
{% endtabs %}

## 3. 在程序里调用

学校模型网关兼容 OpenAI Chat Completions 协议，接入只需要三个值：

* **Base URL**：`https://myai.bupt.edu.cn/llm-gw/v1`（可运行 `bupt api guide` 核对最新地址）
* **API Key**：从控制器导出的完整 Key
* **Model ID**：第 1 步记下的对话模型调用 ID

### 复制或导出 API Key

* **工作台一键复制**：在 `bupt tui api` → **「API 密钥」** 点进刚建好的密钥，直接回车**「复制 API 密钥」**（快捷键 `c`）即可复制到剪贴板，粘贴给 Cursor / Cherry Studio 或设置 `BUPT_API_KEY`。
* **命令行导出到私有文件**（放到项目目录之外，权限自动设为 `0600`），并读入当前终端的 `BUPT_API_KEY`：

```sh
bupt api key
mkdir -p -m 700 "$HOME/.config/bupt"
bupt api key export KEY_ID --file "$HOME/.config/bupt/homework.key"
export BUPT_API_KEY="$(cat "$HOME/.config/bupt/homework.key")"
```

{% hint style="warning" %}
下面的代码直接向学校网关发请求。如果在校外，请先在本机连接学校 VPN，否则会超时。导出后的 `.key` 文件不要提交到 Git。
{% endhint %}

### 发送请求

{% tabs %}
{% tab title="Python（OpenAI SDK）" %}
先安装 SDK：`python3 -m pip install openai`。把下面代码保存为 `ask.py`（替换 `MODEL_ID`），在同一终端运行 `python3 ask.py`：

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url="https://myai.bupt.edu.cn/llm-gw/v1",
    api_key=os.environ["BUPT_API_KEY"],
    max_retries=0,
)

reply = client.chat.completions.create(
    model="MODEL_ID",
    messages=[{"role": "user", "content": "GPU 和 CPU 有什么区别？"}],
    max_tokens=128,
)
print(reply.choices[0].message.content)
```
{% endtab %}

{% tab title="curl" %}
在同一终端运行（替换 `MODEL_ID`）：

```sh
curl -sS --proto '=https' "https://myai.bupt.edu.cn/llm-gw/v1/chat/completions" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 BUPT_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"MODEL_ID","messages":[{"role":"user","content":"GPU 和 CPU 有什么区别？"}],"max_tokens":128}'
```
{% endtab %}
{% endtabs %}

> 如果不想安装 `openai` 包，可以运行 `bupt api model example MODEL_ID --text '你好' --format python` 生成只用 Python 标准库的脚本；在工作台按 `g`（或切到**「接入代码」**页签）可选择模型和密钥，直接复制 Base URL、认证 Header、环境变量设置命令，以及已自动嵌入密钥导出命令的 Python 标准库或 `curl` 示例（按 `c` 复制、`s` 保存）。

---

下一步：
* 查看全部模型类型、价格和上下文长度：[模型目录与价格](../api/models.md)
* 流式输出、多轮对话与向量/重排接口：[对话补全（Chat）](../api/chat.md) · [向量与重排](../api/embedding-rerank.md)
* 接入编辑器或桌面聊天客户端：[接入第三方客户端](../api/integrations.md)
