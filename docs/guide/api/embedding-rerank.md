# 向量与重排

在检索增强生成（RAG）或语义搜索中，通常分两步配合使用：
1. **向量模型（Embedding）**：把文本转成数值向量，用于从海量文档中快速召回候选段落。
2. **重排模型（Rerank）**：把用户问题和召回出的候选段落一起打分，按相关度从高到低精排。

使用前请先在 `bupt api model` 中找到对应类型的 `EMBEDDING_ID` 与 `RERANK_ID`，并准备好已授权这些模型的 API Key（见[API Key 管理](keys.md)）。

{% hint style="warning" %}
**注意单条输入长度上限（避免 HTTP 413）**
不同模型的上下文上限差异很大。根据学校模型公告：
* `bge-reranker-v2-m3`：上限 **8,192 token**；
* `bge-reranker-large` 与 `bge-large-zh-v1.5`：上限均为 **512 token**，输入超限时会直接返回 **HTTP 413**。

长文档检索前请先切块，并通过 `bupt api model show MODEL_ID` 核对当前模型限制。
{% endhint %}

## 1. 文本向量（Embeddings）

端点：`POST /embeddings`（兼容 OpenAI Embeddings 接口）。向量维度可从返回的 `len(embedding)` 直接读取。

{% tabs %}
{% tab title="Python（OpenAI SDK）" %}
```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ.get("BUPT_BASE_URL", "https://myai.bupt.edu.cn/llm-gw/v1"),
    api_key=os.environ["BUPT_API_KEY"],
    max_retries=0,
)

reply = client.embeddings.create(
    model="EMBEDDING_ID",
    input=["图书馆几点开门？", "几点可以进图书馆？"],
    encoding_format="float",
)
for item in reply.data:
    print(item.index, len(item.embedding))
```
{% endtab %}

{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL:-https://myai.bupt.edu.cn/llm-gw/v1}/embeddings" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 BUPT_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "EMBEDDING_ID",
    "input": ["图书馆几点开门？", "几点可以进图书馆？"],
    "encoding_format": "float"
  }'
```

返回结果中 `data[].index` 对应输入顺序，`data[].embedding` 为该段文本的向量。
{% endtab %}

{% tab title="bupt CLI" %}
传入两段 `--text` 时，`bupt` 还会自动在本地计算并展示两段文本的余弦相似度：

```sh
bupt api model invoke EMBEDDING_ID --key KEY_ID \
  --text '图书馆几点开门？' \
  --text '几点可以进图书馆？'
```
{% endtab %}
{% endtabs %}

在工作台 `bupt tui api` → 按 `←/→` 切到**「对话调试」**页签，可直接进入**「文本向量直调」**和**「语义相似度直调」**（或在对话台浏览态按 `t` 切换，支持 1–16 段非空文本），直接调用模型并返回向量维度与余弦相似度结果；如果只需要生成不扣费的调用代码，请切到**「接入代码」**页签。

## 2. 候选重排（Rerank）

端点：`POST /rerank`。OpenAI 官方 SDK 不含此端点，Python 程序建议直接用 `requests` 或 `bupt api model example` 生成的标准库代码调用。

{% tabs %}
{% tab title="Python（requests）" %}
先安装 `python3 -m pip install requests`：

```python
import os
import requests

base_url = os.environ.get("BUPT_BASE_URL", "https://myai.bupt.edu.cn/llm-gw/v1").rstrip("/")
reply = requests.post(
    f"{base_url}/rerank",
    headers={"Authorization": f"Bearer {os.environ['BUPT_API_KEY']}"},
    json={
        "model": "RERANK_ID",
        "query": "在哪里借书？",
        "documents": [
            "食堂供应早餐。",
            "图书馆服务台办理借阅。",
        ],
        "top_n": 1,
    },
    timeout=90,
    allow_redirects=False,
)
reply.raise_for_status()
for item in reply.json()["results"]:
    print(item["index"], item["relevance_score"])
```
{% endtab %}

{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL:-https://myai.bupt.edu.cn/llm-gw/v1}/rerank" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 BUPT_API_KEY}" \
  -H 'Content-Type: application/json' \
  -d '{
    "model": "RERANK_ID",
    "query": "在哪里借书？",
    "documents": ["食堂供应早餐。", "图书馆服务台办理借阅。"],
    "top_n": 1
  }'
```
{% endtab %}

{% tab title="bupt CLI" %}
```sh
bupt api model invoke RERANK_ID --key KEY_ID \
  --query '在哪里借书？' \
  --document '食堂供应早餐。' \
  --document '图书馆服务台办理借阅。' \
  --top 1
```
{% endtab %}
{% endtabs %}

返回的 `results` 按相关度降序排列：`index` 从 `0` 开始指向原始 `documents` 下标，`relevance_score` 为相关度分数，`top_n` 控制返回条数。

同样可以在工作台「对话调试」中选择**「重排序直调」**直接发请求查看每条候选的相关度得分，或运行 `bupt api model example RERANK_ID --format python`（及工作台「接入代码」）生成只依赖 Python 标准库的调用代码。

---

**下一步**：把学校模型接入日常桌面聊天或编程工具 → [接入第三方客户端](integrations.md)。
