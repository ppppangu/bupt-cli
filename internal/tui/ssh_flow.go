package tui

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/feedback"
)

type remoteExiter interface {
	RemoteExitStatus() int
}

func findReadyRoute(routes []domain.Route, instance, node domain.ID) (domain.Route, bool) {
	for _, r := range routes {
		if r.InstanceID == instance && r.NodeID == node && r.State == "ready" {
			return r, true
		}
	}
	return domain.Route{}, false
}

func routeKindLabel(kind string) string {
	switch kind {
	case "direct":
		return "直连"
	case "relay":
		return "中继"
	default:
		return ""
	}
}

func defaultSSHAlias(name string, id domain.ID) string {
	var b strings.Builder
	prevDash := false
	for _, r := range strings.TrimSpace(name) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
			prevDash = false
		default:
			if b.Len() > 0 && !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
	}
	clean := strings.Trim(b.String(), "-._")
	if clean == "" {
		clean = string(id)
	}
	alias := "bupt-" + clean
	if len(alias) > 64 {
		alias = strings.TrimRight(alias[:64], "-._")
	}
	if !isSafeSSHAlias(alias) {
		return "bupt-" + string(id)
	}
	return alias
}

func isSafeSSHAlias(s string) bool {
	if len(s) == 0 || len(s) > 128 {
		return false
	}
	for i, r := range s {
		valid := (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-'
		if !valid || (i == 0 && (r == '-' || r == '.')) {
			return false
		}
	}
	return true
}

func (w *workspace) sshActionMeta(i domain.Instance, n domain.Node) map[string]string {
	meta := map[string]string{
		"display_name": cmp.Or(w.instanceName(i), string(i.ID)),
	}
	if n.Name != "" {
		meta["node_name"] = n.Name
	}
	if spec := resourceSummary(n.Resources); spec != "" {
		meta["spec"] = spec
	}
	if r, ok := findReadyRoute(w.report.Routes, i.ID, n.ID); ok {
		if rk := routeKindLabel(r.Kind); rk != "" {
			meta["route_kind"] = rk
		}
	}
	if mounts := instanceStoragePaths(i); len(mounts) > 0 {
		meta["mounts"] = strings.Join(mounts, " · ")
	}
	return meta
}

func (w *workspace) sshAction(i domain.Instance, n domain.Node, session string, reconnect bool) TerminalAction {
	opts := map[string]string{}
	if n.ID != "" {
		opts["node"] = string(n.ID)
	}
	if session != "" {
		opts["session"] = session
		if reconnect {
			opts["reconnect"] = "true"
		}
	}
	return TerminalAction{
		Name:    "ssh",
		Args:    []string{string(i.ID)},
		Options: opts,
		Meta:    w.sshActionMeta(i, n),
	}
}

func (w *workspace) consoleAction(i domain.Instance, n domain.Node) TerminalAction {
	opts := map[string]string{}
	if n.ID != "" {
		opts["node"] = string(n.ID)
	}
	return TerminalAction{
		Name:    "console",
		Args:    []string{string(i.ID)},
		Options: opts,
		Meta:    w.sshActionMeta(i, n),
	}
}

func (w *workspace) sftpAction(i domain.Instance, n domain.Node) TerminalAction {
	opts := map[string]string{}
	if n.ID != "" {
		opts["node"] = string(n.ID)
	}
	return TerminalAction{
		Name:    "sftp",
		Args:    []string{string(i.ID)},
		Options: opts,
		Meta:    w.sshActionMeta(i, n),
	}
}

func (w *workspace) upsertRoute(route domain.Route) {
	if route.InstanceID == "" {
		return
	}
	for idx := range w.report.Routes {
		if w.report.Routes[idx].InstanceID == route.InstanceID && w.report.Routes[idx].NodeID == route.NodeID {
			w.report.Routes[idx] = route
			return
		}
	}
	w.report.Routes = append(w.report.Routes, route)
}

func (w *workspace) sshRow(id domain.ID, n domain.Node, ready bool) row {
	i, ok := w.instance(id)
	if !ok {
		i = domain.Instance{ID: id, Name: string(id), State: "running"}
	}
	args := []string{"ssh", string(id), "--node", string(n.ID)}
	name := "连接 SSH"
	detail := n.Name
	if ready {
		if r, ok := findReadyRoute(w.report.Routes, id, n.ID); ok {
			if rk := routeKindLabel(r.Kind); rk != "" {
				detail = strings.TrimSpace(n.Name + " · " + rk)
			}
		}
	} else {
		args = []string{"compute", "instance", "prepare-ssh", string(id), "--node", string(n.ID)}
		name = "准备并连接 SSH"
		detail = strings.TrimSpace(n.Name + " · 自动写入公钥并验证通路后直接进入终端")
	}
	r := link("ssh/"+string(n.ID), name, detail, cmdline(args...), func() {
		if ready {
			w.foreground(w.sshAction(i, n, "", false))
			return
		}
		w.prepareAndConnectSSH(i, n, func(_ domain.Route) {
			w.foreground(w.sshAction(i, n, "", false))
		})
	})
	r.verb = name
	return r
}

// prepareAndConnectSSH prepares the SSH route inside the TUI (no terminal
// flash) and chains immediately into next (e.g. interactive SSH, tmux, or
// ssh-config installation) once ready.
func (w *workspace) prepareAndConnectSSH(i domain.Instance, n domain.Node, next func(domain.Route)) {
	if w.Cached {
		w.notice = "离线缓存模式无法准备 SSH，请在线运行 bupt tui"
		return
	}
	display := cmp.Or(w.instanceName(i), string(i.ID))
	nodeLabel := cmp.Or(n.Name, string(n.ID))
	args := []string{"compute", "instance", "prepare-ssh", string(i.ID)}
	params := map[string]any{"target": string(i.ID), "repair": true}
	if n.ID != "" {
		args = append(args, "--node", string(n.ID))
		params["node"] = string(n.ID)
	}
	progressView := func() content {
		return content{
			facts: []string{
				fmt.Sprintf("正在为 %s（%s）准备 SSH…", display, nodeLabel),
				"① 核验运行状态  →  ② 写入公钥并固定主机指纹  →  ③ 验证直连/中继通路",
				"按 Esc 可取消等待并返回。",
			},
			rows: []row{
				info("提示", "首次准备约需 3–10 秒，就绪后会自动衔接下一步"),
			},
		}
	}
	var prepared domain.Route
	var prepErr error
	p := &page{
		title:          "准备 SSH · " + display,
		command:        cmdline(args...),
		needsSchool:    true,
		queryMethod:    "route.get",
		readNavigation: progressView,
		build:          progressView,
	}
	p.load = func(ctx context.Context) (func() content, error) {
		var route domain.Route
		err := w.Backend.Call(ctx, "route.get", params, &route)
		prepared, prepErr = route, err
		return progressView, nil
	}
	p.onReady = func() {
		if w.current() != p {
			return
		}
		w.back()
		if prepErr != nil {
			issue := feedback.FromError("compute instance prepare-ssh", prepErr)
			w.sshFailureWithContext(i, n, w.sshAction(i, n, "", false), issue, next)
			return
		}
		w.upsertRoute(prepared)
		w.refreshStatus(false)
		if next != nil {
			next(prepared)
		} else {
			w.notice = fmt.Sprintf("%s 的 SSH 路由已就绪", display)
		}
	}
	w.push(p)
	w.loadPage(p)
}

func (w *workspace) connectHubPage(i domain.Instance) {
	runningNodes := make([]domain.Node, 0, len(i.Nodes))
	for _, n := range i.Nodes {
		if n.ID != "" && n.State != "stopped" {
			runningNodes = append(runningNodes, n)
		}
	}
	if len(runningNodes) == 1 {
		w.connectHubForNode(i.ID, runningNodes[0].ID)
		return
	}
	if len(runningNodes) == 0 {
		w.connectHubForNode(i.ID, "")
		return
	}
	display := cmp.Or(w.instanceName(i), string(i.ID))
	w.local("选择连接节点 · "+display, cmdline("ssh", string(i.ID)), func() content {
		current, ok := w.instance(i.ID)
		if !ok {
			return content{empty: "当前快照中已找不到此服务器。"}
		}
		v := content{facts: []string{"该服务器包含多个节点，请先选择要连接的节点："}}
		for _, n := range current.Nodes {
			if n.ID == "" || n.State == "stopped" {
				continue
			}
			node := n
			stateText := "SSH 未准备"
			if r, ok := findReadyRoute(w.report.Routes, current.ID, node.ID); ok {
				stateText = "SSH 已就绪"
				if rk := routeKindLabel(r.Kind); rk != "" {
					stateText += "（" + rk + "）"
				}
			}
			v.rows = append(v.rows, navLink("node-connect/"+string(node.ID), node.Name, stateText+" · "+resourceSummary(node.Resources), cmdline("ssh", string(current.ID), "--node", string(node.ID)), func() {
				w.connectHubForNode(current.ID, node.ID)
			}))
		}
		return v
	})
}

func (w *workspace) connectHubForNode(instanceID, nodeID domain.ID) {
	w.local("连接与远程开发", cmdline("ssh", string(instanceID)), func() content {
		current, ok := w.instance(instanceID)
		if !ok {
			return content{empty: "当前快照中已找不到此服务器。"}
		}
		var n domain.Node
		if nodeID != "" {
			if _, foundNode, found := w.node(instanceID, nodeID); found {
				n = foundNode
			}
		} else if len(current.Nodes) > 0 {
			n = current.Nodes[0]
		}
		if current.State != "running" || n.State == "stopped" {
			return content{empty: "当前服务器未运行，请先启动或恢复后再连接。"}
		}
		display := cmp.Or(w.instanceName(current), string(current.ID))
		route, ready := findReadyRoute(w.report.Routes, current.ID, n.ID)
		sshStatus := "SSH 尚未准备（点击将自动安装公钥并验证）"
		if ready {
			sshStatus = "SSH 已就绪"
			if rk := routeKindLabel(route.Kind); rk != "" {
				sshStatus += "（" + rk + "）"
			}
		}
		facts := []string{
			fmt.Sprintf("服务器  %s（%s） · %s", display, cmp.Or(n.Name, "主节点"), sshStatus),
			"退出任意终端都不会停机；实验结束后请回服务器详情按 x 停机并释放。",
		}
		if mounts := instanceStoragePaths(current); len(mounts) > 0 {
			facts = append(facts, "挂载路径  "+strings.Join(mounts, " · "))
		}
		target := string(current.ID)
		nodeFlag := ""
		if n.ID != "" {
			nodeFlag = "--node=" + string(n.ID)
		}
		ensureThen := func(fn func(domain.Route)) {
			if ready {
				fn(route)
				return
			}
			w.prepareAndConnectSSH(current, n, fn)
		}
		if w.Cached {
			alias := defaultSSHAlias(display, current.ID)
			return content{
				facts: append(facts, "当前为离线缓存模式，无法发起实时连接；以下为等效命令参考。"),
				rows: []row{
					sectionHeader("cached-ssh", "常用连接命令"),
					info("标准 SSH", cmdline("ssh", display)),
					info("防断线 tmux", cmdline("ssh", display, "--session", "work", "--reconnect")),
					info("VS Code 配置", cmdline("ssh-config", "install", display, "--alias", alias)),
					info("学校终端", cmdline("console", display)),
				},
			}
		}

		nodeCmd := func(base ...string) string {
			args := append([]string{}, base...)
			if nodeFlag != "" {
				args = append(args, nodeFlag)
			}
			args = append(args, target)
			return cmdline(args...)
		}

		stdTitle := "连接 SSH（标准终端）"
		if !ready {
			stdTitle = "准备并连接 SSH（标准终端）"
		}
		stdRow := primaryLink("action/ssh", stdTitle, "快速进入交互 shell，输入 exit 或 Ctrl+D 返回", nodeCmd("ssh"), func() {
			ensureThen(func(_ domain.Route) { w.foreground(w.sshAction(current, n, "", false)) })
		})
		stdRow.verb = "连接"

		tmuxRow := navLink("hub-tmux", "防断线终端（tmux 会话）", "网络抖动自动重连，适合长时间交互开发", cmdline("ssh", target, "--session", "work", "--reconnect"), func() {
			w.pickTmuxSession(current, n, ensureThen)
		})
		tmuxRow.verb = "选择会话"

		consoleRow := link("action/console", "学校终端（Web 控制台）", "走学校平台 WebSocket，校外免 VPN / 免中继应急入口", nodeCmd("console"), func() {
			w.foreground(w.consoleAction(current, n))
		})
		consoleRow.verb = "打开"

		vscodeRow := navLink("hub-vscode", "配置 VS Code / 本机 SSH", "一键写入 ~/.ssh/config 别名，支持 Remote-SSH 与 ssh 直连", cmdline("ssh-config", "install", display, "--alias", defaultSSHAlias(display, current.ID)), func() {
			w.installSSHConfigFlow(current, n)
		})
		vscodeRow.verb = "配置"

		fwdRow := link("action/forward", "端口转发", "映射远端端口到 127.0.0.1（Jupyter 8888 / TensorBoard 6006）", nodeCmd("forward"), func() {
			ensureThen(func(_ domain.Route) { w.promptPortForward(current, n) })
		})
		fwdRow.verb = "转发"

		sftpRow := link("action/sftp", "打开 SFTP", "交互式浏览、上传或下载服务器文件", nodeCmd("sftp"), func() {
			ensureThen(func(_ domain.Route) { w.foreground(w.sftpAction(current, n)) })
		})
		sftpRow.verb = "打开"

		execArgs := []string{"exec"}
		var execRow row
		if nodeFlag != "" {
			execRow = w.contextAction("运行单条远端命令", "执行单条命令后返回结果（保留退出码）", execArgs, nodeFlag, target)
		} else {
			execRow = w.contextAction("运行单条远端命令", "执行单条命令后返回结果（保留退出码）", execArgs, target)
		}

		repairRow := link("hub-repair", "重新准备 SSH", "重新写入公钥并刷新主机指纹（不重启服务器）", cmdline("compute", "instance", "prepare-ssh", target), func() {
			w.prepareAndConnectSSH(current, n, func(_ domain.Route) {
				w.notice = display + " 的 SSH 路由已重新验证就绪"
			})
		})
		repairRow.verb = "准备"

		passRow := link("hub-access", "保存实例终端密码", "仅首次自动安装公钥需要，与校园统一身份认证密码不同", "bupt auth access", func() {
			w.foreground(TerminalAction{Name: "auth access"})
		})
		passRow.verb = "设置"

		action := w.sshAction(current, n, "", false)
		diagRow := navLink("hub-doctor", "检查连接状态", "检测控制器、路由可达性与主机指纹", "bupt doctor ssh", func() {
			w.diagnosticPage(&action, nil)
		})

		return content{
			facts: facts,
			rows: []row{
				sectionHeader("hub-term", "终端会话"),
				stdRow,
				tmuxRow,
				consoleRow,
				sectionHeader("hub-dev", "本地开发与文件"),
				vscodeRow,
				fwdRow,
				sftpRow,
				execRow,
				sectionHeader("hub-diag", "诊断与修复"),
				repairRow,
				passRow,
				diagRow,
			},
		}
	})
}

func (w *workspace) pickTmuxSession(i domain.Instance, n domain.Node, ensureThen func(func(domain.Route))) {
	display := cmp.Or(w.instanceName(i), string(i.ID))
	p := &page{
		title:   "防断线终端（tmux） · " + display,
		overlay: true,
		build: func() content {
			workRow := primaryLink("tmux-work", "进入默认会话 work（断线自动重连）", "已有 work 会话会自动接回，没有则新建", cmdline("ssh", display, "--session", "work", "--reconnect"), func() {
				w.back()
				ensureThen(func(_ domain.Route) {
					w.foreground(w.sshAction(i, n, "work", true))
				})
			})
			workRow.verb = "进入"
			customRow := link("tmux-custom", "自定义会话名称…", "例如 train、debug（字母、数字、短横线）", "", func() {
				w.edit("tmux 会话名称", "work", func(raw string) error {
					name := strings.TrimSpace(raw)
					if name == "" || strings.ContainsAny(name, " \t\r\n\x00:") {
						return fmt.Errorf("请输入不含空格或冒号的会话名，如 work 或 train")
					}
					w.back()
					ensureThen(func(_ domain.Route) {
						w.foreground(w.sshAction(i, n, name, true))
					})
					return nil
				})
			})
			customRow.verb = "输入"
			return content{
				facts: []string{
					"tmux 会话在网络中断后会自动每隔 3 秒尝试重连，不中断远端程序。",
					"在会话内按 Ctrl+B 再按 D 可挂起返回；输入 exit 结束该会话。",
				},
				rows: []row{workRow, customRow},
			}
		},
	}
	w.popup(p)
}

func (w *workspace) installSSHConfigFlow(i domain.Instance, n domain.Node) {
	if w.Cached {
		w.notice = "离线缓存模式无法写入本机 SSH 配置"
		return
	}
	display := cmp.Or(w.instanceName(i), string(i.ID))
	defAlias := defaultSSHAlias(display, i.ID)
	if w.LocalAction == nil {
		cmd := cmdline("ssh-config", "install", display, "--alias", defAlias)
		w.local("配置 VS Code / 本机 SSH", cmd, func() content {
			return content{
				facts: []string{
					"在终端执行下面命令即可将受管别名写入 ~/.ssh/config（自动备份原配置）：",
					cmd,
				},
				rows: []row{
					primaryLink("copy-cmd", "复制安装命令", cmd, cmd, func() {
						w.copyFeedback(cmd, "已复制 ssh-config 安装命令")
					}),
				},
			}
		})
		return
	}
	w.edit("SSH 别名（用于 ssh <别名> 与 VS Code Remote-SSH）", defAlias, func(raw string) error {
		alias := strings.TrimSpace(raw)
		if !isSafeSSHAlias(alias) {
			return fmt.Errorf("别名仅支持字母、数字、点、下划线和短横线（不能以 - 或 . 开头）")
		}
		runInstall := func() {
			w.runSSHConfigInstall(i, n, alias)
		}
		if _, ready := findReadyRoute(w.report.Routes, i.ID, n.ID); ready {
			runInstall()
		} else {
			w.prepareAndConnectSSH(i, n, func(_ domain.Route) { runInstall() })
		}
		return nil
	})
}

type sshConfigInstallResult struct {
	Path         string   `json:"path"`
	SSHConfig    string   `json:"ssh_config"`
	Aliases      []string `json:"aliases"`
	IdentityFile string   `json:"identity_file"`
	KnownHosts   string   `json:"known_hosts"`
	Backups      []string `json:"backups"`
}

func (w *workspace) runSSHConfigInstall(i domain.Instance, n domain.Node, alias string) {
	display := cmp.Or(w.instanceName(i), string(i.ID))
	cmd := cmdline("ssh-config", "install", display, "--alias", alias)
	params := map[string]any{"target": string(i.ID), "alias": alias}
	if n.ID != "" {
		params["node"] = string(n.ID)
	}
	loadingView := func() content {
		return content{
			facts: []string{fmt.Sprintf("正在为 %s 写入 OpenSSH 配置别名 %s…", display, alias)},
			rows:  []row{info("步骤", "注册本机公钥 → 固定主机指纹 → 备份并更新 ~/.ssh/config")},
		}
	}
	var res sshConfigInstallResult
	var installErr error
	p := &page{
		title:          "配置 VS Code / 本机 SSH",
		command:        cmd,
		readNavigation: loadingView,
		build:          loadingView,
	}
	p.load = func(ctx context.Context) (func() content, error) {
		raw, err := w.LocalAction(ctx, "ssh-config.install", params)
		if err != nil {
			installErr = err
			return loadingView, nil
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			installErr = err
			return loadingView, nil
		}
		return loadingView, nil
	}
	p.onReady = func() {
		if w.current() != p {
			return
		}
		w.back()
		if installErr != nil {
			issue := feedback.FromError("ssh-config.install", installErr)
			w.sshFailureWithContext(i, n, w.sshAction(i, n, "", false), issue, func(_ domain.Route) {
				w.runSSHConfigInstall(i, n, alias)
			})
			return
		}
		finalAlias := alias
		if len(res.Aliases) > 0 && res.Aliases[0] != "" {
			finalAlias = res.Aliases[0]
		}
		sshCmd := "ssh " + finalAlias
		w.local("VS Code / 本机 SSH 已配置", cmd, func() content {
			rows := []row{
				sectionHeader("vscode-use", "立即使用"),
				primaryLink("copy-ssh", "复制 "+sshCmd, "粘贴到任意本机终端即可直接登录", sshCmd, func() {
					w.copyFeedback(sshCmd, "已复制 "+sshCmd)
				}),
				link("copy-alias", "复制主机别名 "+finalAlias, "用于 VS Code / Cursor 的 Remote-SSH 输入框", finalAlias, func() {
					w.copyFeedback(finalAlias, "已复制主机别名 "+finalAlias)
				}),
				link("test-ssh", "立即在本终端连接 SSH", "验证连接是否畅通", cmdline("ssh", string(i.ID)), func() {
					w.foreground(w.sshAction(i, n, "", false))
				}),
				sectionHeader("vscode-info", "已写入文件（原配置已自动备份）"),
				info("主机别名", finalAlias),
			}
			if res.SSHConfig != "" {
				rows = append(rows, info("OpenSSH 主配置", res.SSHConfig))
			}
			if res.Path != "" {
				rows = append(rows, info("bupt 受管配置", res.Path))
			}
			if res.KnownHosts != "" {
				rows = append(rows, info("主机指纹文件", res.KnownHosts))
			}
			if len(res.Backups) > 0 {
				rows = append(rows, info("配置备份", strings.Join(res.Backups, " · ")))
			}
			return content{
				facts: []string{
					fmt.Sprintf("已为 %s 配置好 OpenSSH 别名：%s", display, finalAlias),
					"VS Code / Cursor：按 Cmd/Ctrl+Shift+P → Remote-SSH: Connect to Host… → 选择 " + finalAlias,
					"提示：校外如直连超时，请先连接学校 VPN 或配置 SSH 中继；也可用「学校终端」应急。",
				},
				rows: rows,
			}
		})
	}
	w.push(p)
	w.loadPage(p)
}

func (w *workspace) tmuxMissingPage(action TerminalAction) {
	plain := TerminalAction{
		Name:    "ssh",
		Args:    slices.Clone(action.Args),
		Options: map[string]string{},
		Meta:    action.Meta,
	}
	if node := action.Options["node"]; node != "" {
		plain.Options["node"] = node
	}
	installCmd := "sudo apt-get update && sudo apt-get install -y tmux"
	w.local("远端未安装 tmux", "bupt ssh INSTANCE", func() content {
		goPlain := primaryLink("plain-ssh", "改用普通 SSH 连接", "不依赖 tmux，直接进入交互终端", "", func() {
			w.back()
			w.foreground(plain)
		})
		goPlain.verb = "连接"
		return content{
			facts: []string{
				"该服务器镜像未预装 tmux，因此无法启动防断线会话。",
				"你可以先用普通 SSH 进去，或在服务器上安装 tmux 后再使用防断线模式。",
			},
			rows: []row{
				sectionHeader("tmux-fix", "可选操作"),
				goPlain,
				link("copy-tmux-install", "复制安装命令（Ubuntu/Debian）", installCmd, installCmd, func() {
					w.copyFeedback(installCmd, "已复制 tmux 安装命令")
				}),
				navLink("back", "返回", "", "", w.back),
			},
		}
	})
}

func (w *workspace) sshFailure(action TerminalAction, issue feedback.Incident) {
	var inst domain.Instance
	var node domain.Node
	if len(action.Args) > 0 {
		id := domain.ID(action.Args[0])
		if found, ok := w.instance(id); ok {
			inst = found
		} else {
			inst = domain.Instance{ID: id, Name: cmp.Or(action.Meta["display_name"], action.Args[0]), State: "running"}
		}
		nodeID := domain.ID(action.Options["node"])
		if nodeID != "" {
			if _, n, ok := w.node(inst.ID, nodeID); ok {
				node = n
			} else {
				node = domain.Node{ID: nodeID, Name: action.Meta["node_name"]}
			}
		} else if len(inst.Nodes) > 0 {
			node = inst.Nodes[0]
		}
	}
	w.sshFailureWithContext(inst, node, action, issue, func(_ domain.Route) {
		w.foreground(action)
	})
}

func (w *workspace) sshFailureWithContext(inst domain.Instance, node domain.Node, action TerminalAction, issue feedback.Incident, retryAfterPrepare func(domain.Route)) {
	display := cmp.Or(action.Meta["display_name"], w.instanceName(inst), string(inst.ID))
	code := issue.Code
	w.local("SSH 连接遇到问题", "bupt doctor ssh", func() content {
		// Re-check live instance state so mid-session stop/expiry updates immediately.
		stoppedNow := false
		if current, ok := w.instance(inst.ID); ok {
			inst = current
			if current.State != "running" {
				stoppedNow = true
			}
		}

		reason := "无法建立 SSH 连接，或连接已意外中断。"
		var rows []row
		addRetry := func(primary bool) {
			makeRow := link
			if primary {
				makeRow = primaryLink
			}
			r := makeRow("retry-ssh", "重试连接", "再次尝试建立 SSH 会话", "", func() {
				w.back()
				w.foreground(action)
			})
			r.verb = "重试"
			rows = append(rows, r)
		}
		addPrepare := func(primary bool, title, detail string) {
			makeRow := link
			if primary {
				makeRow = primaryLink
			}
			r := makeRow("prepare-ssh", title, detail, cmdline("compute", "instance", "prepare-ssh", string(inst.ID)), func() {
				w.back()
				w.prepareAndConnectSSH(inst, node, retryAfterPrepare)
			})
			r.verb = "准备"
			rows = append(rows, r)
		}
		addConsole := func(primary bool) {
			if inst.ID == "" {
				return
			}
			makeRow := link
			if primary {
				makeRow = primaryLink
			}
			r := makeRow("fallback-console", "改用学校终端（校外免中继可用）", "走学校平台 WebSocket，无需直连实例内网 IP", cmdline("console", string(inst.ID)), func() {
				w.back()
				w.foreground(w.consoleAction(inst, node))
			})
			r.verb = "打开"
			rows = append(rows, r)
		}

		switch {
		case stoppedNow || code == "INSTANCE_NOT_RUNNING" || code == "NOT_FOUND":
			reason = "该服务器已停机、到期释放或不再处于运行状态，无法连接 SSH。"
			rows = append(rows, primaryLink("refresh-back", "返回并刷新服务器状态", "查看最新状态或重新启动/恢复", "", func() {
				w.back()
				w.refresh()
			}))
		case code == "CONSOLE_LOGIN_REQUIRED":
			reason = "首次自动安装 SSH 公钥需要「实例终端密码」（学校裸算力平台为实例设置的终端密码，不同于校园统一身份认证密码）。"
			saveAndRetry := primaryLink("save-access-pass", "输入实例终端密码并继续", "保存密码后立即重新准备并连接 SSH", "bupt auth access", func() {
				if w.foreground(TerminalAction{Name: "auth access"}) {
					w.back()
					w.prepareAndConnectSSH(inst, node, retryAfterPrepare)
				}
			})
			saveAndRetry.verb = "输入密码"
			rows = append(rows, saveAndRetry)
			addConsole(false)
		case code == "RELAY_REQUIRED":
			reason = "当前网络无法直连该服务器的校内 IP（校外常见）。可直接改用「学校终端」应急，或在本机连接学校 VPN / 配置 SSH 中继。"
			addConsole(true)
			addRetry(false)
			rows = append(rows, navLink("offcampus-guide", "查看校外连接说明", "学校 VPN 与 SSH 中继配置方法", "bupt help init", func() {
				w.textPage("校外连接 SSH 说明", "bupt init --mode local --relay-install", strings.Join([]string{
					"校外访问 GPU 服务器有 3 种方式：",
					"",
					"1. 立即应急（零配置）：返回点击「改用学校终端」，经学校平台 WebSocket 直接进入终端，不需要校内直连。",
					"2. 本机连接学校 VPN：接通校园 VPN 后，直接点「重试连接」或「重新准备 SSH」即可直连 10.x 内网地址。",
					"3. 配置一台个人 SSH 中继服务器（适合长期校外用 VS Code / 端口转发）：",
					"   运行 bupt init --mode local --relay-install --dry-run 查看参数，详细步骤见在线指南「脚本、CI 与远程控制器」。",
				}, "\n"))
			}))
		case code == "SSH_HOST_KEY_MISMATCH":
			reason = "服务器主机指纹与上次记录不一致（通常发生在重启、重装镜像或重新分配节点后）。确认非异常后可重新准备 SSH 以刷新指纹。"
			addPrepare(true, "重新准备 SSH（刷新主机指纹）", "重新校验并更新受信任主机公钥")
			addConsole(false)
		case code == "SSH_NOT_PREPARED" || code == "SSH_NOT_READY" || code == "ROUTE_NOT_FOUND" || code == "KEY_NOT_INSTALLED":
			reason = "该服务器的 SSH 路由尚未就绪或已失效。"
			addPrepare(true, "立即准备并连接 SSH", "写入公钥并重新验证 SSH 通路")
			addConsole(false)
		case code == "GATEWAY_AUTH_EXPIRED" || code == "AUTH_EXPIRED" || code == "AUTH_REQUIRED" || code == "PLATFORM_AUTH_EXPIRED":
			reason = "学校登录会话已过期。首次准备 SSH 或使用学校终端前需要先重新登录（已就绪的 SSH 路由平时不依赖会话）。"
			rows = append(rows, primaryLink("relogin", "重新登录学校账号", "扫码恢复 WebVPN 与算力平台会话", "bupt login", w.loginMethods))
		case code == "AGENT_NOT_RUNNING" || code == "CONTROLLER_CONNECT" || code == "CONTROLLER_UNAVAILABLE":
			reason = "本机控制器未运行或暂时无法连接，请先检查控制器状态。"
			addRetry(true)
		default:
			if code == "SSH_TRANSPORT" {
				reason = "SSH 传输已中断（可能是网络切换、校外直连超时或远端连接断开）。"
			}
			addRetry(true)
			if inst.ID != "" && action.Options["session"] == "" {
				tmuxRetry := link("retry-tmux", "改用 tmux 防断线模式重连", "断网自动重连，保护正在运行的交互会话", cmdline("ssh", display, "--session", "work", "--reconnect"), func() {
					w.back()
					w.foreground(w.sshAction(inst, node, "work", true))
				})
				tmuxRetry.verb = "tmux 重连"
				rows = append(rows, tmuxRetry)
			}
			addConsole(false)
			if inst.ID != "" {
				addPrepare(false, "重新准备 SSH", "重建路由并验证通路")
			}
		}

		rows = append(rows,
			sectionHeader("ssh-fail-more", "诊断与返回"),
			navLink("check-ssh", "检查连接状态", "执行 SSH 路由与控制器诊断", "bupt doctor ssh", func() { w.diagnosticPage(&action, nil) }),
			w.feedbackAction(issue),
			navLink("back", "返回原页面", "", "", w.back),
		)

		facts := []string{
			"服务器  " + cmp.Or(display, "未指定"),
			"原因  " + reason,
		}
		if code != "" {
			facts = append(facts, "错误码  "+code)
		}
		return content{facts: facts, rows: rows}
	})
}

func sshReturnNotice(action TerminalAction) string {
	display := cmp.Or(action.Meta["display_name"], strings.Join(action.Args, " "))
	switch action.Name {
	case "ssh":
		if display != "" {
			return fmt.Sprintf("已退出 %s 的 SSH（服务器仍在运行计费 · 按 x 可停机并释放）", display)
		}
		return "已退出 SSH（服务器仍在运行计费 · 按 x 可停机并释放）"
	case "console":
		if display != "" {
			return fmt.Sprintf("已退出 %s 的学校终端（服务器仍在运行计费 · 按 x 可停机并释放）", display)
		}
		return "已退出学校终端（服务器仍在运行计费 · 按 x 可停机并释放）"
	case "forward":
		return "已停止端口转发（服务器仍在运行）"
	case "sftp":
		return "已退出 SFTP 文件传输"
	case "auth access":
		return "已保存实例终端密码"
	default:
		return "操作已完成"
	}
}
