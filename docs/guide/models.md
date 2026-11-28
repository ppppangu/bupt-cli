---
description: "在工作台里试一次模型对话，然后接进自己的程序。"
---

# 调模型

平台上的模型已经部署好了，你不用管环境和显卡，拿 API 调就行。每次调用按 token 计费。浏览列表和编辑提问不收钱，点「发送请求」才扣。

## 先在工作台里试一下

运行 `bupt tui api` 进入模型 API 界面。

1. 打开「模型与价格」，挑一个**对话**模型，记一下价格。向量模型和重排模型不能直接聊天，别选错。
2. 打开「API 密钥」，新建一把 Key（随便起个名字，比如 `research`），勾上你刚选的模型。已有能用的 Key 就跳过。
3. 回到「在线调试」→「对话」，选模型、选 Key，输入一个问题（比如「GPU 和 CPU 有什么区别？」），点「发送请求」。

右边会显示模型的回答和这次用了多少 token。

![工作台里的模型回复](.gitbook/assets/model-reply.png)

## 接进自己的程序

在结果页点「生成调用代码」，选 Python 或 curl。工作台会根据你刚才的模型和问题生成示例代码，预览不会真的发请求。

在终端里导出 API Key：

```sh
# 查你的 Key ID
bupt api key

# 导出完整密钥到文件（别传进 git）
bupt api key export KEY_ID --file ./research.key

# 设环境变量
export BUPT_API_KEY="$(cat ./research.key)"
```

把 `KEY_ID` 换成实际的 ID。

回到工作台，按 `s` 把代码存成文件（比如 `ask.py`），然后在设好环境变量的终端里运行：

```sh
python3 ask.py
```

拿到回复就说明接通了。每运行一次就是一次新调用。

想看花了多少钱，去[查账单](usage.md)。
