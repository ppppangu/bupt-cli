# 连接与传文件

先确认实例已经启动。SSH 在校内可以走直连地址，校外需要仍可达的直连地址或已配置的 SSH 中继。通过 WebVPN 完成网页登录后，实例的 SSH 端口仍需这样的网络通路。[本地控制器与可选中继](https://github.com/ppppangu/bupt-cli/blob/main/docs/usage.md#本地控制器--可选的-ssh-中继)

## 登录，或只跑一条命令

在本机运行下面的命令。`wait` 默认等到通过 SSH 验证。进入远端后可以用 `hostname` 或 `nvidia-smi` 检查节点，输入 `exit` 回到本机。

```sh
bupt compute instance wait lab
bupt ssh lab
```

如果只想看 GPU 或登录用户的起始目录，直接在本机运行即可。

```sh
bupt exec lab -- nvidia-smi
bupt exec lab -- pwd
```

## 上传和下载

`lab:路径` 表示实例上的文件。相对路径以远端登录用户的主目录为基准，也可以使用绝对路径。下面每行是一个独立的例子。

```sh
bupt cp ./train.py lab:train.py
bupt cp lab:result.txt ./result.txt
bupt cp -r ./src lab:src
bupt cp -r lab:checkpoints ./checkpoints
```

目录使用 `-r` 或 `--recursive`。遇到符号链接时递归复制会报错。默认保护已有文件，如需替换某个目标可显式加 `--overwrite`。对于反复使用的大数据集，若账号有学校持久存储，可以用 `bupt compute storage stores` 查看空间，预先上传数据，并按所选模板的挂载说明读取。[存储与文件命令](https://github.com/ppppangu/bupt-cli/blob/main/docs/usage.md#后台作业长连接与文件)

## 用 VS Code 连接

在安装 VS Code Remote-SSH 所用的 SSH 客户端环境里，为已就绪的实例显式安装 OpenSSH 配置。安装器会备份已有配置，再向 `~/.ssh/config` 添加托管的 Include。

```sh
bupt ssh-config install lab --alias bupt-lab
ssh bupt-lab
```

命令行连通后，在 VS Code 命令面板选择 **Remote-SSH: Connect to Host…**，选 `bupt-lab`。如果在 WSL2 里安装了 bupt，确认 Remote-SSH 读取的是生成该别名的 SSH 配置。[VS Code Remote-SSH 文档](https://code.visualstudio.com/docs/remote/ssh)

## 连不上时

| 情况 | 下一步 |
| --- | --- |
| 仍在审批、排队或启动 | `bupt compute instance show lab` 看状态，按原操作 ID 续等 |
| 提示需要实例终端密码 | 在交互终端运行 `bupt auth access`，按提示填实例密码，再等待 SSH 就绪 |
| 已运行但缺少 SSH 路由 | 保持学校会话有效，运行 `bupt compute instance prepare-ssh lab` 后重连。多节点用 `--node NODE_ID` |
| 校内可连，校外超时 | 检查直连地址可达性或中继配置，从当前网络再试 `bupt exec lab -- hostname` |
