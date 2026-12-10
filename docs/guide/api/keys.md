# API Key 管理

校园账号用于登录平台，**API Key** 用于授权程序或第三方工具调用指定模型。建议按项目或客户端分别创建独立 Key，只勾选所需模型，方便追踪账单并在泄露时单独停用。

{% hint style="info" %}
**先分清两个编号**：
* **Key ID**：`bupt api key` 列表里的编号，**仅用于 `bupt` 自身命令**（例如 `bupt api model invoke --key KEY_ID` 或 `bupt api key export KEY_ID`）。
* **完整 API Key**：导出后的密钥字符串，用于填写到 Python、`curl`、Cursor、Cherry Studio 等客户端的 `Authorization: Bearer ...` 中。
{% endhint %}

## 1. 创建并核对授权

学校仅在创建瞬间返回一次完整密钥值。通过 `bupt` 创建时，所选控制器会立即加密保管完整值；如果某把 Key 是在学校网页端创建的，控制器通常只看得到掩码，**不能**代发请求或导出（但仍可查询状态、停用或删除）。

{% tabs %}
{% tab title="工作台" %}
1. 运行 `bupt tui api`，默认位于**「API 密钥」**页签，按 **`n`** 新建。
2. 填写用途名称（如 `homework`）后回车自动跳至模型列表，用方向键与 **`Space`** 勾选允许调用的模型，直接按 **`Enter`** 弹出确认框并提交创建。
3. 创建完成后，工作台会提供「查看刚创建的密钥」入口供立即复制；之后随时可在**「API 密钥」**列表点进该密钥，按 **`c`**（或直接回车**「复制 API 密钥」**）一键复制到剪贴板，也可选择**「查看完整密钥」**（关闭即隐藏）或导出到私有文件。

![模拟的创建调用密钥窗口：homework 仅授权了 qwen-demo](../.gitbook/assets/key-scope.png)
{% endtab %}

{% tab title="命令行" %}
将 `MODEL_ID` 替换为实际调用 ID；需要授权多个模型时重复传入 `--model`：

```sh
bupt api model --output id
bupt api key create homework --model MODEL_ID
bupt api key
bupt api key show KEY_ID
```
{% endtab %}
{% endtabs %}

如果调用时返回 `MODEL_KEY_SCOPE`，说明该 Key 已停用或未勾选目标模型；返回 `KEY_NOT_STORED`，说明当前控制器未保管该 Key 的完整值。

## 2. 复制或导出完整 Key 给程序与客户端

{% tabs %}
{% tab title="工作台（一键复制）" %}
在 `bupt tui api` → **「API 密钥」** 中选中本控制器保管的密钥按 `Enter` 进入详情：
* **一键复制**：直接回车**「复制 API 密钥」**（或按快捷键 **`c`**），完整密钥会直接写入剪贴板（不在界面滞留明文）；
* **临时明文查看**：在不支持剪贴板同步的远端终端里，可点**「查看完整密钥」**弹出临时窗口，关闭即隐藏；
* **导出到私有文件**：也可点**「导出密钥到私有文件…」**保存为 `0600` 权限文件。
{% endtab %}

{% tab title="命令行" %}
选择一个**项目目录之外的新文件路径**导出，命令会自动将文件权限设为 `0600`（若目标文件已存在会报错以防误覆盖）：

```sh
mkdir -p -m 700 "$HOME/.config/bupt"
bupt api key export KEY_ID --file "$HOME/.config/bupt/homework.key"
export BUPT_API_KEY="$(cat "$HOME/.config/bupt/homework.key")"
```
{% endtab %}
{% endtabs %}

* 在同一终端运行 Python 或 `curl`，程序即可通过 `BUPT_API_KEY` 读取密钥；
* 需要接入管道传给剪贴板或凭据管理器时，可显式使用 `--file -`；
* 给 Cursor、Cherry Studio 等桌面客户端配置时，填入导出文件中的完整值；
* 不要将密钥文件放入 Git 仓库，截图、提问或报错反馈中只保留掩码或 `KEY_ID`。

## 3. 停用、删除与泄露处理

怀疑某把 Key 泄露时，按下面顺序止损：

1. **立即停用**：
   ```sh
   bupt api key disable KEY_ID
   ```
2. **核查异常消耗**：
   ```sh
   bupt api usage --days 7
   ```
3. **轮换替换**：新建一把替代 Key，更新程序和客户端配置并验证新请求成功。
4. **永久删除旧 Key**（两个 `KEY_ID` 均填真实编号）：
   ```sh
   bupt api key delete KEY_ID --confirm KEY_ID
   ```

> 仅删除本地导出的 `.key` 文件**不会**撤销学校服务端的 Key。如果是临时停用，后续可用 `bupt api key enable KEY_ID` 重新启用。

---

**下一步**：开始写代码调用模型 → [对话补全（Chat）](chat.md) 或 [向量与重排](embedding-rerank.md)。
