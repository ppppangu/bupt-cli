# 向量与重排模型

做检索时，**向量模型**把文本转换成可比较的数字向量，用于找出一批候选。**重排模型**接收问题和这些候选，返回相关度排序。两种任务各用对应类型的模型和已授权的 Key。

在 `bupt tui api` →「模型与价格」查当前账号的模型、价格和已公布的上下文。工作台「在线调试」里对应的任务是「文本向量」「语义相似度」和「重排序」。向量维度可从返回的向量长度读取，学校给出的输入上限按所选模型查看。

**选择模型时注意输入长度。** 学校在 2026 年 11 月 20 日的重排模型公告中列出，`bge-reranker-v2-m3` 的输入上限是 8,192 token，`bge-reranker-large` 是 512 token。向量模型 `bge-large-zh-v1.5` 也有 512 token 上限。公告说明，这两个 512 token 模型在输入超限时返回 HTTP 413。[学校公告「新模型上线：2 个重排序（Rerank）模型」](https://myai.bupt.edu.cn/news)

开始前按[对话模型](chat.md)设置网关环境变量 `BUPT_BASE_URL`，按[管理 API Key](keys.md)设置 `BUPT_API_KEY`。将 `EMBEDDING_ID` 和 `RERANK_ID` 分别换成目录里对应类型的调用 ID。以下请求按实际用量结算。

## 为两段文本取向量

{% tabs %}
{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL%/}/embeddings" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 Key}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"EMBEDDING_ID","input":["图书馆几点开门？","几点可以进图书馆？"],"encoding_format":"float"}'
```

`data` 中每一项的 `index` 对应输入顺序，`embedding` 是该段文本的向量。
{% endtab %}

{% tab title="Python（OpenAI SDK）" %}
在已安装 `openai` 的 Python 环境中运行。

```python
import os
from openai import OpenAI

client = OpenAI(
    base_url=os.environ["BUPT_BASE_URL"],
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
{% endtabs %}

工作台选择「语义相似度」时，学校网关返回两个向量，bupt 在本机计算并显示余弦相似度。

## 为候选段落排序

{% tabs %}
{% tab title="curl" %}
```sh
curl -sS --proto '=https' "${BUPT_BASE_URL%/}/rerank" \
  -H "Authorization: Bearer ${BUPT_API_KEY:?请先导出 Key}" \
  -H 'Content-Type: application/json' \
  -d '{"model":"RERANK_ID","query":"在哪里借书？","documents":["食堂供应早餐。","图书馆服务台办理借阅。"],"top_n":1}'
```
{% endtab %}

{% tab title="Python（requests）" %}
在项目的 Python 环境中安装 `python3 -m pip install requests`。重排直接调用学校的 `/rerank` 端点。

```python
import os
import requests

reply = requests.post(
    os.environ["BUPT_BASE_URL"].rstrip("/") + "/rerank",
    headers={"Authorization": "Bearer " + os.environ["BUPT_API_KEY"]},
    json={
        "model": "RERANK_ID",
        "query": "在哪里借书？",
        "documents": ["食堂供应早餐。", "图书馆服务台办理借阅。"],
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
{% endtabs %}

读取 `results` 中的 `index` 和 `relevance_score`。`index` 从 0 开始，指向原始候选，`top_n` 决定返回几条。bupt 的调试表单每次接收 1–16 段非空向量文本，或一个问题和 1–16 段候选文本。需要长文本时另查模型的上下文限制。

也可以运行 `bupt api model example RERANK_ID --format python`，用同一接口生成只依赖 Python 标准库的示例。
