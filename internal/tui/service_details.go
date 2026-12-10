package tui

import (
	"fmt"
	"slices"
	"strings"

	"bupt.local/cli/internal/domain"
)

func (w *workspace) lifecycleRows(v *content, i domain.Instance) {
	if w.Cached {
		return
	}
	id := string(i.ID)
	action := func(key, title, detail string) {
		args := []string{"compute", "instance", key, id}
		v.rows = append(v.rows, link(key, title, detail, cmdline(args...), func() {
			w.review(change{title: title, method: "instance." + key, args: args, params: map[string]any{"target": id}, facts: []string{i.Name + " · " + id, detail}, task: true})
		}))
	}
	if strings.Contains(i.State, "queu") {
		action("cancel-queue", "取消排队", "撤回当前正在等待的资源申请")
		return
	}
	if isInstanceTransitioning(i.State) {
		return
	}
	if i.State == "running" {
		down := withHotkey(dangerLink("down", "停止并释放算力", "停止计算计费，磁盘与环境保留在回收站", cmdline("compute", "lease", "end", id, "--cleanup", "release"), func() { w.endReview(i) }), 'x')
		down.verb = "停机释放"
		v.rows = append(v.rows, down)
		action("stop", "仅停机（继续计费）", domain.BillingNoticeStop)
		v.rows = append(v.rows, link("restart", "重启服务器", "保留当前运行时限，运行中的程序会中断", cmdline("compute", "instance", "restart", id), func() {
			w.review(change{title: "重启服务器", method: "instance.restart", args: []string{"compute", "instance", "restart", id}, params: map[string]any{"target": id}, facts: []string{"同一服务器停机并重新启动。正在运行的任务会中断。"}})
		}))
		return
	}
	if i.State == "stopped" && i.Reserved {
		if i.Managed {
			down := withHotkey(dangerLink("down", "释放算力（停止计费）", "归还计算预留并停止计费，磁盘保留在回收站", cmdline("compute", "lease", "end", id, "--cleanup", "release"), func() { w.endReview(i) }), 'x')
			down.verb = "释放算力"
			v.rows = append(v.rows, down)
		} else {
			action("release", "释放算力（停止计费）", "归还计算预留，磁盘与环境保留在回收站")
		}
	}
}
func (w *workspace) nodeSnapshots(i domain.Instance, n domain.Node) {
	id, node := string(i.ID), string(n.ID)
	args := []string{"compute", "snapshot", "ls", id, "--node", node}
	w.local("节点快照", cmdline(args...), func() content {
		current, nodeData, found := w.node(i.ID, n.ID)
		if !found {
			return content{empty: "当前实例中已找不到此节点。"}
		}
		v := content{empty: "此节点没有已记录的快照。"}
		for _, snap := range nodeData.Snapshots {
			sid := snapshotID(snap)
			if sid == "" {
				continue
			}
			name := value(snap["name"])
			v.rows = append(v.rows, navLink(sid, name, value(snap["state"]), cmdline(args...), func() {
				w.snapshotPage(i.ID, n.ID, sid, name)
			}))
		}
		if !w.Cached && canChangeSnapshots(current, nodeData) {
			v.rows = append(v.rows, link("new", "创建节点快照", "", "bupt compute snapshot create", func() {
				w.edit("快照名称", "", func(name string) error {
					if strings.TrimSpace(name) == "" {
						return fmt.Errorf("请输入快照名称")
					}
					a := []string{"compute", "snapshot", "create", "--node", node, "--", id, name}
					w.review(change{title: "创建快照", method: "snapshot.create", args: a, params: map[string]any{"target": id, "node": node, "name": name}, facts: []string{name, "实例 " + id + " · 节点 " + node}, task: true})
					return nil
				})
			}))
		}
		return v
	})
}

func snapshotID(record map[string]any) string {
	if id := value(record["eid"]); id != "" {
		return id
	}
	return value(record["id"])
}

func (w *workspace) snapshotPage(instanceID, nodeID domain.ID, sid, name string) {
	id, node := string(instanceID), string(nodeID)
	w.local(name, cmdline("compute", "snapshot", "ls", id, "--node", node), func() content {
		i, n, ok := w.node(instanceID, nodeID)
		if !ok {
			return content{empty: "当前实例中已找不到此节点。"}
		}
		index := slices.IndexFunc(n.Snapshots, func(s map[string]any) bool { return snapshotID(s) == sid })
		if index < 0 {
			return content{empty: "此快照已移除。"}
		}
		name := value(n.Snapshots[index]["name"])
		v := content{facts: []string{name, fmt.Sprintf("实例 %s · 节点 %s · 快照 %s", id, node, sid)}}
		if w.Cached || name == "" || !canChangeSnapshots(i, n) {
			return v
		}
		for _, a := range []struct {
			op, title, prompt string
			danger            bool
		}{
			{"restore", "从快照恢复", "输入快照名 " + name + " 确认恢复此快照（当前磁盘内容将被覆盖）", false},
			{"delete", "删除快照", "输入快照名 " + name + " 确认永久删除此快照", true},
		} {
			args := []string{"compute", "snapshot", a.op, "--node", node, "--", id, sid}
			makeRow := link
			if a.danger {
				makeRow = dangerLink
			}
			v.rows = append(v.rows, makeRow(a.op, a.title, name, cmdline(args...), func() {
				w.review(change{
					title:           a.title,
					method:          "snapshot." + a.op,
					args:            args,
					params:          map[string]any{"target": id, "node": node, "snapshot_id": sid},
					facts:           []string{"快照 " + name + " · " + sid, "所属服务器 " + id + " · 节点 " + node},
					deleteName:      name,
					confirmPrompt:   a.prompt,
					confirmMismatch: "快照名不匹配",
					task:            true,
				})
			}))
		}
		return v
	})
}

func canChangeSnapshots(i domain.Instance, n domain.Node) bool {
	return n.Type == "qemu" && (i.State == "stopped" || i.State == "approved")
}
