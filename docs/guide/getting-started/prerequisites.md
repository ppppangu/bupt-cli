# 开始前：额度与网络

安装前先了解两件事：平台的积分怎么算，以及在校外哪些操作需要连 VPN。

## 1. 两套平台与积分

「人人有算力」包含两个独立网站，均使用校园统一身份认证登录，`bupt` 一次登录会同时接入两边：

* **模型门户**（[myai.bupt.edu.cn](https://myai.bupt.edu.cn/)）：对话、向量与重排模型 API、API Key 管理和模型余额。
* **裸算力平台**（[gpuhub.bupt.edu.cn](https://gpuhub.bupt.edu.cn/)）：GPU/CPU 实例模板、配额、持久存储与实例账单。

### 免费额度

* 学生首次用统一身份认证登录平台后，会自动发放 2,000 点积分（有效期 1 年，到期清零），分成两份：1,000 点大模型 Token 积分（仅用于模型 API）和 1,000 点 GPU 裸算力积分（仅用于 GPU 实例）。
* 两类积分分开扣减，不能混用；模型积分用完时，不能拿 GPU 积分来抵。
* 如果首次登录后没有自动到账，可以去[北邮网上服务大厅](https://service.bupt.edu.cn/)提交申请。后续余额低于 100 点也可以在线申请续用，见[余额、账单与续用申请](../account/billing.md)。
* 首次访问模型目录前如果平台要求确认服务协议，运行 `bupt agreement` 查看并同意即可；教职工账号可运行 `bupt agreement --refresh` 查看对应条款。

{% hint style="info" %}
以上学生额度说明依据《北邮“人人有算力”平台用户协议》学生版（`2026-09-16b`）整理，实际价格、配额和生效规则以平台当前查询结果为准。
{% endhint %}

## 2. 校外网络要求

在校外用 `bupt login` 扫 WebVPN 二维码，只对 `bupt` 自身的管理命令生效，不会把整台电脑接进校园网。不同场景的网络要求如下：

| 场景 | 校内网 | 校外网 |
| --- | --- | --- |
| 用 `bupt` 查模型、建 Key、查账单、开关 GPU | 直接可用 | 不用另连 VPN，`bupt login` 时扫一次 WebVPN 二维码即可 |
| 运行自己的 Python / `curl` 代码，或在 Cursor、Cherry Studio 中调模型 API | 直接可用 | 本机需先连接学校 VPN（请求直连学校网关，不经过 `bupt` 的 WebVPN） |
| 通过 SSH 登录 GPU 实例、传文件（`cp`）或端口转发（`forward`） | 可直连实例地址 | 需要实例具备校外可达的直连地址，或配置一台 SSH 中继（见[脚本、CI 与远程控制器](../advanced/automation.md)） |

{% hint style="tip" %}
在校外用 `bupt tui api` 在线调试或执行 `bupt api model invoke` 时，请求会经 `bupt` 的 WebVPN 会话发出，不用另开 VPN；但把 API Key 导出给自己的脚本或第三方客户端后，运行它们的电脑必须能直连学校模型网关。
{% endhint %}

## 3. 运行环境

* 电脑：macOS、Linux，或已安装 WSL2 的 Windows（提供 `x86_64` 和 `arm64` 预编译二进制）。
* 手机：用于扫码完成统一身份认证；在校外还需要微信已绑定学校企业微信（用于 WebVPN 扫码）。

---

下一步：[安装与登录](install.md)。
