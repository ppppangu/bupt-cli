# 5 分钟调通模型

先在工作台问一句话，再运行同一个问题的 Python 示例。开始前请[安装并登录](install.md)，准备可用的模型积分和本机 Python 3。积分不足时查看[账单与余额](../guide/billing.md)。

## 1. 选模型和 API Key

```sh
bupt tui api
```

打开「模型与价格」，选一个**对话模型**，记下调用 ID 和每百万 token 的输入、输出价格。回到「API 密钥」，按 **n** 新建，名字可填 `homework`。移到目标模型，按**空格**勾选，再按 **F2** 核对授权并确认。已经有已启用、由当前控制器保管且允许这个模型的 Key，可以直接选用。

![模拟的创建调用密钥窗口，homework 已勾选 qwen-demo，qwen-lite 未选中](../.gitbook/assets/key-scope.png)

## 2. 发出第一个问题

进入「在线调试」→「对话」，选好模型、调用密钥，编辑「你的问题」。输入 `GPU 和 CPU 有什么区别？`，按 Esc 保留输入，再选「发送请求」。回答和网关返回的 token 用量会显示在原页。[查看回复页静态截图](../.gitbook/assets/model-reply.png)

{% hint style="warning" %}
浏览模型、编辑问题、预览代码都不会发起推理。选择「发送请求」或运行调用脚本会发起一次新调用，按学校公布的模型价格和实际用量结算。
{% endhint %}

![从选模型、编辑输入、选择 Key 到查看回复和 token 用量，使用模拟数据](../.gitbook/assets/tui-model.gif)

## 3. 在自己的 Python 程序里接通

在结果页选择「生成调用代码」，格式选 **Python 标准库**。如果当前预览的是「环境配置与依赖」，收起它，看到程序正文后按 **s** 存成新文件 `ask.py`。

在本机终端列出 Key，把下面的 `KEY_ID` 换成刚才那把 Key 的 ID。导出命令要求文件名尚未使用，目录应位于项目之外。

```sh
bupt api key
mkdir -p -m 700 "$HOME/.config/bupt"
bupt api key export KEY_ID --file "$HOME/.config/bupt/homework.key"
export BUPT_API_KEY="$(cat "$HOME/.config/bupt/homework.key")"
```

在校外运行 `ask.py` 时，先按学校指南连接学校 VPN。在这个终端进入脚本所在目录，运行下面的命令。输出 JSON 中 `choices[0].message.content` 是模型的回答。[学校 API 接入指南](https://myai.bupt.edu.cn/apikeys/guide)

```sh
python3 ask.py
```

完整 Key 能使用你的积分。只把脚本提交到 Git，私有 Key 文件留在项目之外。[管理 API Key](../guide/api/keys.md) · [接入 Cursor、Cherry Studio 等工具](../scenarios/third-party-tools.md)
