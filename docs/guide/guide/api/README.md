# 模型 API

学校提供对话、向量和重排模型。先运行 `bupt tui api`，在「模型与价格」看自己能用的模型。打开详情可以查看调用 ID、模型类型，以及学校公布的上下文和输入、输出单价。

![模拟模型目录。每行从左往右显示调用 ID、类型、输入和输出单价、健康状态及上下文](../../.gitbook/assets/model-catalog.png)

| 你要做的事 | 读这一页 |
| --- | --- |
| 第一次发请求并看到回复 | [5 分钟调通模型](../../quickstart/first-model.md) |
| 新建、导出或停用项目的密钥 | [管理 API Key](keys.md) |
| 在 Python 或 curl 中提问 | [对话模型](chat.md) |
| 给检索文本算向量，或为候选段落排序 | [向量与重排模型](embedding-rerank.md) |
| 把学校对话模型接入桌面工具 | [接入第三方工具](../../scenarios/third-party-tools.md) |

命令行也可以查询目录、单个模型和接入地址。将 `MODEL_ID` 换成列表里对应的**调用 ID**。模型的可见范围和价格以当前账号查询结果为准。

```sh
bupt api model
bupt api model --output id
bupt api model show MODEL_ID
bupt api guide
```
