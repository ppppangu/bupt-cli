# 管理 API Key

校园账号用来登录平台。一把 API Key 则授权程序使用指定的模型。每个项目可以单独建一把，只勾选需要的模型，换密钥时就只需更新这个项目。

## 新建并检查授权

{% tabs %}
{% tab title="工作台" %}
运行 `bupt tui api`，进入「API 密钥」，按 **n** 新建。名称可填 `homework`，用空格勾选需要的模型，按 **F2** 核对授权。确认后在列表里检查启用状态、模型范围和控制器保管状态。[查看模型勾选示例](../../.gitbook/assets/key-scope.png)
{% endtab %}

{% tab title="命令行" %}
先查模型，将 `MODEL_ID` 换成实际调用 ID。允许多个模型时重复传 `--model`。创建后在 Key 列表里找到对应的 `KEY_ID`。

```sh
bupt api model --output id
bupt api key create homework --model MODEL_ID
bupt api key
bupt api key show KEY_ID
```
{% endtab %}
{% endtabs %}

`bupt api model invoke` 接受 **Key ID**。若返回 `MODEL_KEY_SCOPE`，检查 Key 是否仍启用并允许目标模型。网页上创建的 Key 可能只有掩码，当前控制器须保管完整值才能代你发送模型请求或导出。

## 给程序导出完整 Key

在本机的私有目录选择一个**新文件名**，将 `KEY_ID` 换成实际值。导出命令以 `0600` 创建文件，已有同名文件时会报错。

```sh
mkdir -p -m 700 "$HOME/.config/bupt"
bupt api key export KEY_ID --file "$HOME/.config/bupt/homework.key"
export BUPT_API_KEY="$(cat "$HOME/.config/bupt/homework.key")"
```

在同一个终端启动 Python 或 curl，它们就能读取 `BUPT_API_KEY`。给桌面客户端配置时用文件里的完整值。密钥文件放在项目目录之外，截图、聊天和提交记录里只展示掩码。

## 停用、删除或处理泄露

怀疑密钥泄露时先运行 `bupt api key disable KEY_ID`，然后查看最近调用。新建替代 Key，更新使用它的程序，确认新的调用成功后再处理旧 Key。

```sh
bupt api usage --days 7
```

临时停用的 Key 可以用 `bupt api key enable KEY_ID` 恢复。永久删除使用 `bupt api key delete KEY_ID --confirm KEY_ID`，两个 `KEY_ID` 都填同一个真实 ID。删除本机导出文件只会清掉本机副本。
