# 连接、端口转发与文件传输

实例启动后，你可以用原生 SSH 登录、配合 `tmux` 断线重连、接入 VS Code Remote-SSH、安全转发 Jupyter/TensorBoard 端口，或通过 `cp` / 持久存储传输代码与数据集。

> **网络提示**：校内网通常可直连实例 SSH；校外连接需要实例具备可达的直连地址，或已配置好 SSH 中继（见[脚本、CI 与远程控制器](../advanced/automation.md#3-配置校外-ssh-中继保留本机控制器)）。多节点实例均支持用 `--node NODE_ID` 指定节点。

## 1. SSH 登录、断线重连与单条命令

先确保实例通过 SSH 验证，再进入远端终端（在工作台详情页按 **`s`** 可一步完成准备并直连；按 **`c`** 进入**「更多连接方式」**可直接选择 `tmux` 防断线会话、一键配置 VS Code、打开校外免中继的「学校终端」或 SFTP）：

```sh
bupt compute instance wait lab
bupt ssh lab
```

* **防断线交互会话（推荐）**：如果网络不稳定或需要在远端保持交互式窗口，可使用实例内的 `tmux` 托管会话：

```sh
bupt ssh lab --session work --reconnect
```

* **只执行一条命令（不进交互终端）**：适合检查显卡、目录或快速装包，`bupt exec` 会原样透传远端输出和退出码：

```sh
bupt exec lab -- nvidia-smi
bupt exec lab -- pwd
```

## 2. 用 VS Code（Remote-SSH）连接

在安装有 VS Code Remote-SSH 所用 OpenSSH 客户端的环境里，可在工作台服务器详情页按 **`c` →「配置 VS Code / 本机 SSH」**一键写入别名并复制 `ssh bupt-<实例名>`；也可以用命令行安装托管 SSH 配置（会自动备份原有 `~/.ssh/config` 并在顶部写入受管 Include）：

```sh
bupt ssh-config install lab --alias bupt-lab
ssh bupt-lab
```

终端验证 `ssh bupt-lab` 能直接连上后，在 VS Code 命令面板执行 **Remote-SSH: Connect to Host…** 并选择 `bupt-lab` 即可。

> 在 WSL2 中使用 `bupt` 时，请确保 VS Code Remote-SSH 读取的是生成该别名的同一份 SSH 配置文件（参考[VS Code Remote-SSH 文档](https://code.visualstudio.com/docs/remote/ssh)）。

## 3. 端口转发（Jupyter / TensorBoard / Web UI）

在实例上启动了 Jupyter Notebook（如 `8888` 端口）或 TensorBoard（如 `6006` 端口）时，用 `bupt forward` 将远端端口安全映射到本机回环地址（默认仅监听 `127.0.0.1`，不对外网暴露）：

```sh
bupt forward lab 8888 --local 127.0.0.1:18888
```

保持该终端运行，然后在本机浏览器打开 `http://127.0.0.1:18888`。不指定 `--local` 时会自动分配一个本机随机端口并在终端打印。

## 4. 上传与下载文件（`bupt cp` / `sftp`）

> 在工作台按 `3` 进入**「存储资源」**，已按用途清晰区分**「服务器直传」**（传到某台运行中服务器的本地磁盘）与**「云端网盘」**（独立持久存储，新建服务器后自动挂载）。

`lab:路径` 表示实例上的路径，相对路径默认以远端用户主目录为基准，也可写绝对路径：

```sh
bupt cp ./train.py lab:train.py               # 上传单个文件
bupt cp lab:result.txt ./result.txt           # 下载单个文件
bupt cp -r ./src lab:src                      # 递归上传目录
bupt cp -r lab:checkpoints ./checkpoints      # 递归下载目录
```

* **防覆盖保护**：默认拒绝覆盖已存在的目标文件，确定覆盖时显式加上 `--overwrite`；
* **目录复制限制**：`-r` 不跟随符号链接（遇到软链会报错）；代码目录包含大量 `.git` 历史或缓存文件时，建议只拷贝源码目录或先打包再传输；
* **交互式浏览传输**：也可以使用 `bupt sftp lab` 打开轻量 SFTP 交互命令行。

## 5. 学校持久存储（大数据集与长期权重）

实例磁盘随实例释放进入回收站且属于临时存储。对于反复使用的大数据集，或者希望作业自动释放前安全落盘的模型权重，建议使用学校**持久存储**（走平台存储接口，支持 SHA-256 校验与断点续传，需要学校会话有效）：

```sh
# 1. 查看账号可用的持久存储空间
bupt compute storage stores

# 2. 列出目录、上传大文件、下载结果（将 STORE 替换为实际存储名称）
bupt compute storage ls --store STORE
bupt compute storage push ./dataset.tar datasets/dataset.tar --store STORE
bupt compute storage pull results/best.pt ./best.pt --store STORE
```

* 上传中断后，再次执行相同的 `push` 命令会自动续传（也可用 `--upload-id` 显式指定上次的上传回执）；
* 从标准输入流式上传时将本地路径写为 `-` 并提供 `--size 字节数`；
* 在实例内部读取持久存储时，请按所选模板说明中的挂载路径访问。

## 连不上时怎么排查

| 现象 | 原因与处理方式 |
| --- | --- |
| 仍在审批、排队或启动 | 用 `bupt compute instance show lab` 核对状态，或用原操作 ID 运行 `bupt compute instance wait --operation OPERATION_ID` |
| 提示需要**实例终端密码** | 这是学校裸算力平台用于首次向实例注入 SSH 公钥的终端密码（**不同于**校园统一身份认证密码）。在交互终端运行 `bupt auth access` 隐藏输入并保存后，重新运行 `bupt compute instance wait lab` |
| 实例已运行但缺少 SSH 路由 | 确认 `bupt auth status` 有效后，运行 `bupt compute instance prepare-ssh lab` 修复路由再重连（不重新分配算力） |
| 校内可连，校外超时 | 应急可在工作台按 `c` 选**「学校终端（Web 控制台）」**（或运行 `bupt console lab`）经平台 WebSocket 直接进入；长期使用请连接学校 VPN 或配置 SSH 中继，再用 `bupt exec lab -- hostname` 验证 |

---

**下一步**：提交不怕断网的长时间后台作业，并学会在跑一半时续期 → [后台作业与时长续期](jobs.md)。
