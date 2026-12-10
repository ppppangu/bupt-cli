# 模型目录与价格

北邮模型门户提供**对话（Chat）**、**向量（Embedding）**和**重排（Rerank）**三类模型。可用模型清单、上下文长度与单价会随学校调整而变化，请始终以当前账号实时查询的结果为准。

## 查看模型与单价

{% tabs %}
{% tab title="工作台" %}
运行 `bupt tui api`，按 `←/→` 切到**「模型与价格」**。列表自左向右展示调用 ID、模型类型、每百万 Token 输入/输出单价、健康状态和上下文长度。顶部支持按任务类型筛选（随时可切回「全部任务」）和排序，按 `/` 可关键字筛选；选中任意模型按 `Enter` 查看详情、直接发起调试或为其创建限定 Key。

![模拟模型目录：展示调用 ID、类型、输入/输出单价、健康状态及上下文长度](../.gitbook/assets/model-catalog.png)
{% endtab %}

{% tab title="命令行" %}
```sh
bupt api model                    # 查看全部可用模型及单价
bupt api model --output id        # 仅逐行输出模型调用 ID（适合脚本）
bupt api model show MODEL_ID      # 查看单个模型的详细信息
bupt api guide                    # 查看门户公布的网关 Base URL
```

> 门户目录默认缓存 1 分钟以减轻接口限流；需要强制拉取最新数据时加 `--refresh`，离线查看上次快照可加 `--cached`。
{% endtab %}
{% endtabs %}

## 按任务选择对应文档

| 模型类型 | 适用场景 | 网关端点 | 阅读文档 |
| --- | --- | --- | --- |
| **对话** | 问答、写作、代码生成、多轮聊天 | `POST /chat/completions` | [对话补全（Chat）](chat.md) |
| **向量** | 文本向量化、语义相似度、RAG 召回 | `POST /embeddings` | [向量与重排](embedding-rerank.md#1-文本向量embeddings) |
| **重排** | 对检索出的候选段落做相关性精排 | `POST /rerank` | [向量与重排](embedding-rerank.md#2-候选重排rerank) |

也可以运行 `bupt api leaderboard` 查看平台排行榜，或用 `bupt api leaderboard display` 管理本人的榜单展示设置。

---

**下一步**：为你的项目创建一把受限密钥 → [API Key 管理](keys.md)。
