# 快速开始：调用模型

按下面三步即可跑通模型调用：创建一把专属 API Key → 在终端里发一句测试提问 → 用 OpenAI SDK 或 `curl` 在程序里调用。

**前置条件**：已完成[安装与登录](install.md)，账号拥有可用模型积分（查看方法见[余额、账单与续用申请](../account/billing.md)）。

## 1. 查看可用模型并创建 API Key

先把模型调用 ID 记下来，然后建一把只授权该模型的 Key（方便按项目隔离和随时吊销）。

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui api`，进入**「模型与价格」**，选一个类型为「对话」的模型，记下它的**调用 ID**和输入/输出单价。
2. 返回进入**「API 密钥」**，按 **`n`** 新建，名称可填 `homework`。
3. 用方向键移到目标模型，按 **空格** 勾选，再按 **`F2`** 核对授权并确认创建。

![模拟的创建调用密钥窗口：homework 已勾选 qwen-demo，qwen-lite 未选中](../.gitbook/assets/key-scope.png)
{% endtab %}

{% tab title="命令行" %}
查出对话模型的调用 ID，然后创建一把只允许该模型的 Key（将 `MODEL_ID` 替换为实际调用 ID）：

```sh
bupt api model
bupt api key create homework --model MODEL_ID
bupt api key
```

从最后一条命令的输出中记下新密钥的 **`KEY_ID`**。
{% endtab %}
{% endtabs %}

{% hint style="info" %}
**区分 Key ID 与完整 API Key**：`bupt api key` 列表里的 `KEY_ID` 只是供 `bupt` 自身命令（如 `invoke`、`export`）识别的编号；给自己的 Python 程序或 Cursor/Cherry Studio 使用时，需要第 3 步导出的**完整 API Key 字符串**。
{% endhint %}

## 2. 先在终端发一句测试提问

不写代码，先验证模型和 Key 工作正常。

{% hint style="warning" %}
浏览目录、编辑输入和预览代码都不会产生费用；点击「发送请求」或执行 `invoke` / 外部脚本才会发起推理，按实际 Token 用量扣除模型积分。
{% endhint %}

{% tabs %}
{% tab title="工作台" %}
在 `bupt tui api` 中进入**「在线调试」→「对话」**：
1. 选好刚才的模型与调用密钥进入多轮流式对话台；
2. 在底部输入框直接输入 `GPU 和 CPU 有什么区别？`，按 **`Enter`** 发送（`Ctrl+J` / `Alt+Enter` 换行）；
3. 上方会实时流式显示模型回答、耗时与网关返回的 Token 用量（按 **`Esc`** 可切到快捷栏换模型、换 Key 或导出代码）。

![从选模型、编辑问题、选择 Key 到查看回复与 Token 用量（演示数据）](../.gitbook/assets/tui-model.gif)

![在线调试返回结果视图示例（演示数据）](../.gitbook/assets/model-reply.png)
{% endtab %}

{% tab title="命令行" %}
直接用控制器保管的 Key 发起一次单轮对话（替换 `MODEL_ID` 和 `KEY_ID`）：

```sh
bupt api model invoke MODEL_ID --key KEY_ID --text 'GPU 和 CPU 有什么区别？'
```
{% endtab %}
{% endtabs %}

## 3. 在自己的程序里接入（OpenAI 兼容）

学校模型网关兼容 **OpenAI Chat Completions** 协议。接入只需要三个值：

* **Base URL**：`https://myai.bupt.edu.cn/llm-gw/v1`（可随时运行 `bupt api guide` 核对最新地址）
* **API Key**：从控制器导出的完整 Key
* **Model ID**：第一步记下的对话模型调用 ID

### 3.1 导出完整 API Key 到环境变量

把 Key 导出到项目目录之外的私有文件（权限自动设为 `0600`），并读入当前终端的 `BUPT_API_KEY`：

```sh
bupt api key
mkdir -p -m 700 "$HOME/.config/bupt"
bupt api key export KEY_ID --file "$HOME/.config/bupt/homework.key"
export BUPT_API_KEY="$(cat "$HOME/.config/bupt/homework.key")"
```

{% hint style="warning" %}
**校外网络提示**：接下来的脚本直接向学校网关发请求。如果你在校外，请先在本机**连接学校 VPN**，否则会连接超时。切勿将 `.key` 文件提交到 Git 仓库。
{% endhint %}

### 3.2 运行第一段调用代码

{% tabs %}
{% tab title="Python（OpenAI SDK）" %}
先安装官方 SDK：`python3 -m pip install openai`。保存下面代码为 `ask.py`（替换 `MODEL_ID`）并在同一终端运行 `python3 ask.py`：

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
在同一终端直接运行（替换 `MODEL_ID`）：

```sh
curl -sS --proto '=https' "https://myai.bupt.edu.cn/llm-gw/v1/chat/completions" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 BUPT_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"MODEL_ID","messages":[{"role":"user","content":"GPU 和 CPU 有什么区别？"}],"max_tokens":128}'
```
{% endtab %}
{% endtabs %}

> **不想装第三方包？** 也可以运行 `bupt api model example MODEL_ID --text '你好' --format python`，或在工作台「在线调试」结果页选择「生成调用代码」→ **Python 标准库**，按 **`s`** 直接保存成零依赖脚本。

---

**下一步**：
* 查看所有模型类型、价格和上下文 → [模型目录与价格](../api/models.md)
* 了解流式输出、多轮对话与向量/重排接口 → [对话补全（Chat）](../api/chat.md) · [向量与重排](../api/embedding-rerank.md)
* 直接把学校模型接进编辑器或桌面聊天工具 → [接入第三方客户端](../api/integrations.md)
