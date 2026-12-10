package tui

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"bupt.local/cli/internal/domain"
	"bupt.local/cli/internal/platform"
)

func formatByteSize(bytes int64) string {
	if bytes < 0 {
		return "—"
	}
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit && exp < 3; n /= unit {
		div *= unit
		exp++
	}
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	return fmt.Sprintf("%.1f %s", float64(bytes)/float64(div), units[exp])
}

func (w *workspace) files() content {
	return content{rows: []row{
		navLink("stores", "持久存储（网盘）", "把数据集和权重保存到学校持久存储空间", "bupt compute storage stores", w.stores),
		navLink("transfer", "服务器传文件", "在本机和运行中服务器之间上传或下载文件", "bupt cp --help", w.transferTargets),
	}}
}
func (w *workspace) invalidateStorage() {
	for _, p := range w.allPages() {
		if p.queryMethod == "data.list" {
			p.stale = true
		}
	}
}

func (w *workspace) stores() { w.projectStores("") }

func (w *workspace) storesContent(stores []platform.Storage, group domain.ID) content {
	guide := "云端网盘：独立于单台服务器，关机/释放/删卡均不丢；开卡后按机型自动挂载到服务器内，适合放数据集与长期权重。"
	if group != "" {
		guide = "项目云端网盘（项目 " + string(group) + "）：项目成员共用，开卡选择该项目时自动挂载。"
	}
	v := content{
		facts: []string{guide},
		empty: "当前账号没有可浏览的云端网盘空间。",
	}
	if len(stores) > 0 {
		v.rows = append(v.rows, sectionHeader("stores-list", fmt.Sprintf("云端网盘空间（%d 个）", len(stores))))
	}
	for _, s := range stores {
		key := s.URLPath
		if key == "" {
			key = s.Name
		}
		if key == "" {
			continue
		}
		title := s.Name
		if title == "" {
			title = key
		}
		var parts []string
		if s.IsWorkDir {
			parts = append(parts, "默认工作区")
		}
		if s.HomePath != "" {
			parts = append(parts, "挂载路径 "+s.HomePath)
		}
		parts = append(parts, "回车浏览、上传与下载")
		location := platform.StoragePath{Store: key, GroupID: group}
		homePath := s.HomePath
		v.rows = append(v.rows, navLink(key, title, strings.Join(parts, " · "), cmdline(storageCommand("ls", location)...), func() { w.directoryWithMount(location, title, homePath) }))
	}
	return v
}

func (w *workspace) projectStores(group domain.ID) {
	title := "云端网盘（持久存储）"
	if group != "" {
		title = "项目存储 · " + string(group)
	}
	w.push(queryPage(w, title, "bupt compute storage stores", "data.config", nil, true, func(stores []platform.Storage) content {
		return w.storesContent(stores, group)
	}))
}
func storageBindings(location platform.StoragePath, paths ...string) []string {
	return append([]string{"--store=" + location.Store, "--group-id=" + string(location.GroupID), "--"}, paths...)
}
func storageCommand(op string, location platform.StoragePath, paths ...string) []string {
	return append([]string{"compute", "storage", op}, storageBindings(location, paths...)...)
}
func (w *workspace) directory(dir platform.StoragePath, title string) {
	w.directoryWithMount(dir, title, "")
}
func (w *workspace) directoryWithMount(dir platform.StoragePath, title, homePath string) {
	cmd := cmdline(storageCommand("ls", dir, dir.Path)...)
	p := queryPage(w, title, cmd, "data.list", dir, true, func(files []platform.File) content {
		loc := dir.Store
		if dir.Path != "" {
			loc += " / " + dir.Path
		} else {
			loc += " / （根目录）"
		}
		facts := []string{"网盘位置  " + loc}
		if homePath != "" {
			mount := homePath
			if dir.Path != "" {
				mount = path.Join(homePath, dir.Path)
			}
			facts = append(facts, "服务器内挂载参考  "+mount+"（新建服务器后可按此目录读取）")
		}
		if dir.GroupID != "" {
			facts = append(facts, "所属项目  "+string(dir.GroupID))
		}
		v := content{facts: facts}
		files = slices.Clone(files)
		slices.SortStableFunc(files, func(a, b platform.File) int {
			if a.IsDir != b.IsDir {
				if a.IsDir {
					return -1
				}
				return 1
			}
			return strings.Compare(a.Name, b.Name)
		})
		var entries []row
		for _, f := range files {
			if !validFileName(f.Name) {
				continue
			}
			child := dir
			child.Path = path.Join(dir.Path, f.Name)
			if f.IsDir {
				entries = append(entries, navLink(f.Name, f.Name+"/", "目录", cmdline(storageCommand("ls", child, child.Path)...), func() { w.directoryWithMount(child, f.Name, homePath) }))
				continue
			}
			size := formatByteSize(f.Size)
			if f.Modified != "" {
				size += " · " + computeTime(f.Modified)
			}
			entries = append(entries, navLink(f.Name, f.Name, size, cmdline(storageCommand("pull", child, child.Path, "LOCAL")...), func() { w.fileDetails(child, f) }))
		}
		if len(entries) > 0 {
			v.rows = append(v.rows, sectionHeader("dir-entries", fmt.Sprintf("目录内容（%d 项）", len(entries))))
			v.rows = append(v.rows, entries...)
		} else {
			v.facts = append(v.facts, "当前目录为空，可直接上传文件或新建子目录。")
		}
		if !w.Cached {
			v.rows = append(v.rows,
				sectionHeader("dir-actions", "目录操作"),
				primaryLink("action/push", "上传文件到此目录…", "从本机上传大文件/数据集（支持断点续传）", cmdline(storageCommand("push", dir)...), func() { w.uploadFile(dir) }),
				link("action/mkdir", "新建子目录…", "在当前位置创建新文件夹", cmdline(storageCommand("mkdir", dir)...), func() { w.createDirectory(dir) }),
			)
			if dir.Path != "" {
				v.rows = append(v.rows, w.storageActions(dir)...)
			}
		}
		return v
	})
	w.push(p)
}
func (w *workspace) fileDetails(location platform.StoragePath, f platform.File) {
	cmd := cmdline(storageCommand("pull", location, location.Path, "LOCAL")...)
	show := func(f platform.File) content {
		c := content{rows: []row{
			sectionHeader("file-info", "文件信息"),
			info("网盘路径", location.Store+" / "+location.Path),
			info("文件大小", formatByteSize(f.Size)),
		}}
		if f.Modified != "" {
			c.rows = append(c.rows, info("修改时间", computeTime(f.Modified)))
		}
		if !w.Cached {
			c.rows = append(c.rows,
				sectionHeader("file-actions", "文件操作"),
				primaryLink("get", "下载到本机…", "指定本地保存路径并开始下载", cmd, func() {
					w.edit("本地保存路径", f.Name, func(dest string) error {
						if strings.TrimSpace(dest) == "" || dest == "-" {
							return fmt.Errorf("请输入文件路径")
						}
						w.terminalReview("下载文件", location.Path+" → "+dest, storageCommand("pull", location, location.Path, dest), TerminalAction{Name: "compute storage pull", Args: []string{location.Path, dest}, Options: map[string]string{"store": location.Store, "group-id": string(location.GroupID)}})
						return nil
					})
				}),
			)
			c.rows = append(c.rows, w.storageActions(location)...)
		}
		return c
	}
	parent := location
	parent.Path = path.Dir(location.Path)
	if parent.Path == "." {
		parent.Path = ""
	}
	p := queryPage(w, f.Name, cmd, "data.list", parent, true, func(files []platform.File) content {
		for _, fresh := range files {
			if fresh.Name == f.Name && !fresh.IsDir {
				return show(fresh)
			}
		}
		return content{empty: "文件已移动或移除，请返回目录重新选择。"}
	})
	p.build = func() content { return show(f) }
	w.push(p)
}
func (w *workspace) createDirectory(dir platform.StoragePath) {
	w.edit("新目录名", "", func(name string) error {
		name = strings.TrimSpace(name)
		if !validFileName(name) {
			return fmt.Errorf("请输入单个目录名称（不能包含 /）")
		}
		target := path.Join(dir.Path, name)
		params := map[string]any{"action": "mkdir", "store": dir.Store, "path": target, "wait": false}
		if dir.GroupID != "" {
			params["group_id"] = string(dir.GroupID)
		}
		w.reviewForm(
			formRequest{method: "data.edit", params: params, command: storageCommand("mkdir", dir, target)},
			true,
			"新建目录",
			"存储空间  "+dir.Store,
			"新建路径  "+target,
		)
		return nil
	})
}
func (w *workspace) uploadFile(dir platform.StoragePath) {
	w.edit("本机文件路径", "", func(local string) error {
		local = strings.TrimSpace(local)
		if local == "" || local == "-" {
			return fmt.Errorf("请输入本机文件路径")
		}
		w.edit("上传到网盘后的文件名", filepath.Base(local), func(name string) error {
			name = strings.TrimSpace(name)
			if !validFileName(name) {
				return fmt.Errorf("请输入单个文件名（不能包含 /）")
			}
			target := path.Join(dir.Path, name)
			opts := map[string]string{"store": dir.Store}
			if dir.GroupID != "" {
				opts["group-id"] = string(dir.GroupID)
			}
			w.terminalReview(
				"上传文件到云端网盘",
				local+" → "+dir.Store+" / "+target,
				storageCommand("push", dir, local, target),
				TerminalAction{Name: "compute storage push", Args: []string{local, target}, Options: opts},
			)
			return nil
		})
		return nil
	})
}

func validFileName(name string) bool {
	return strings.TrimSpace(name) != "" && name != "." && name != ".." && !strings.ContainsAny(name, "/\\\x00\r\n")
}

func (w *workspace) storageActions(location platform.StoragePath) []row {
	baseName := path.Base(location.Path)
	renameRow := link("action/compute/storage/rename", "重命名…", "输入新名称并确认", cmdline(storageCommand("rename", location, location.Path)...), func() {
		w.edit("输入新名称（原名 "+baseName+"）", baseName, func(newName string) error {
			newName = strings.TrimSpace(newName)
			if !validFileName(newName) {
				return fmt.Errorf("请输入单个新名称（不能包含 /）")
			}
			params := map[string]any{"action": "rename", "store": location.Store, "path": location.Path, "new_name": newName, "wait": false}
			if location.GroupID != "" {
				params["group_id"] = string(location.GroupID)
			}
			w.reviewForm(
				formRequest{method: "data.edit", params: params, command: storageCommand("rename", location, location.Path, newName)},
				true,
				"重命名",
				"存储空间  "+location.Store,
				"原路径  "+location.Path,
				"新名称  "+newName,
			)
			return nil
		})
	})
	removeRow := dangerLink("action/compute/storage/rm", "删除…", "需输入原名称确认删除（不可恢复）", cmdline(storageCommand("rm", location, location.Path)...), func() {
		w.edit("输入原名称 "+baseName+" 确认删除", "", func(confirm string) error {
			if strings.TrimSpace(confirm) != baseName {
				return fmt.Errorf("名称不匹配，请输入 %s", baseName)
			}
			params := map[string]any{"action": "remove", "store": location.Store, "path": location.Path, "confirm": baseName, "wait": false}
			if location.GroupID != "" {
				params["group_id"] = string(location.GroupID)
			}
			w.reviewForm(
				formRequest{method: "data.edit", params: params, command: storageCommand("rm", location, location.Path)},
				true,
				"删除网盘文件",
				"存储空间  "+location.Store,
				"删除路径  "+location.Path,
				"注意：删除后无法恢复。",
			)
			return nil
		})
	})
	return []row{renameRow, removeRow}
}

func (w *workspace) transferTargetsContent() content {
	v := content{
		facts: []string{"通过 SSH 直接在本机与运行中服务器之间互传文件（适合代码与小文件；写入服务器本地盘仅该机可见，大数据集建议放云端网盘）。"},
		empty: "当前没有可连接的运行中服务器。在「2 算力服务器」启动并准备好 SSH 后即可直传文件。",
	}
	var targetRows []row
	for _, route := range w.report.Routes {
		if route.State != "ready" {
			continue
		}
		id := string(route.InstanceID)
		node := string(route.NodeID)
		name := route.Name
		targetRows = append(targetRows, navLink(id+"/"+node, name, "节点 "+node+" · "+label(route.Kind)+" · 回车上传或下载", cmdline("cp", "--node", node, "LOCAL", id+":PATH"), func() {
			w.local(name+" · 服务器直传", "bupt cp --help", func() content {
				c := content{rows: []row{
					sectionHeader("cp-paths", "服务器目录参考"),
					info("默认目录", "~/ （用户主目录，适合放训练脚本和代码）"),
				}}
				if inst, ok := w.instance(domain.ID(id)); ok {
					for _, mount := range instanceStoragePaths(inst) {
						c.rows = append(c.rows, info("已挂载存储", mount))
					}
				}
				c.rows = append(c.rows,
					sectionHeader("cp-ops", "文件传输"),
					primaryLink("push", "上传文件到服务器", "本机 → 服务器指定路径", cmdline("cp", "--node", node, "LOCAL", id+":PATH"), func() { w.copyForm(id, node, true, nil) }),
					navLink("pull", "从服务器下载文件", "服务器指定路径 → 本机", cmdline("cp", "--node", node, id+":PATH", "LOCAL"), func() { w.copyForm(id, node, false, nil) }),
				)
				return c
			})
		}))
	}
	if len(targetRows) > 0 {
		v.rows = append(v.rows, sectionHeader("cp-targets", fmt.Sprintf("可直传的运行中服务器（%d 台）", len(targetRows))))
		v.rows = append(v.rows, targetRows...)
	}
	return v
}

func (w *workspace) transferTargets() {
	w.local("服务器直传", "bupt cp --help", w.transferTargetsContent)
}
func (w *workspace) uploadToInstance(i domain.Instance) {
	origin := w.current()
	options := func() content {
		v := content{empty: "当前没有就绪节点，请返回服务器详情准备 SSH。"}
		current, ok := w.instance(i.ID)
		if !ok || w.Cached {
			return v
		}
		run := w.instanceRun(current)
		for _, route := range w.report.Routes {
			if route.InstanceID != i.ID {
				continue
			}
			n, ok := w.verifiedNode(current, route)
			if !ok {
				continue
			}
			name := n.Name
			if name == "" {
				name = string(n.ID)
			}
			detail := "SSH 就绪"
			if run != nil && run.NodeID == n.ID {
				detail += " · 本次任务节点"
			}
			v.rows = append(v.rows, link(string(n.ID), name, detail, "", func() {
				w.copyForm(string(i.ID), string(n.ID), true, func(dest string) {
					w.uploadedToInstance(origin, i.ID, n.ID, name, dest)
				})
			}))
		}
		return v
	}
	if choices := options(); len(choices.rows) == 1 {
		choices.rows[0].open()
		return
	}
	w.local("选择接收文件的节点", "bupt cp --help", options)
	if run := w.instanceRun(i); run != nil && run.NodeID != "" {
		w.current().key = string(run.NodeID)
	}
}

func (w *workspace) uploadedToInstance(origin *page, instance, node domain.ID, name, path string) {
	for len(w.pages) > 1 && w.current() != origin {
		w.back()
	}
	if origin.filter != "" {
		w.clearFilter(origin)
	}
	origin.key = "ssh/" + string(node)
	w.notice = "已上传到 " + name + " · " + path
	current, ok := w.instance(instance)
	if !ok {
		return
	}
	run := w.instanceRun(current)
	switch {
	case run != nil && run.NodeID != "" && run.NodeID != node:
		w.notice += " · 后台任务使用节点 " + string(run.NodeID)
	case current.Managed && current.State == "running":
		origin.key = "job"
		w.notice += " · 可直接提交后台任务"
	case current.State == "running":
		origin.key = "start"
		w.notice += " · 设置运行期限后可提交任务"
	}
}

func (w *workspace) copyForm(id, node string, upload bool, after func(string)) {
	if w.Cached {
		w.notice = "当前为缓存浏览模式"
		return
	}
	fromLabel, toLabel := "服务器源文件路径", "本机保存路径"
	if upload {
		fromLabel, toLabel = "本机源文件路径", "服务器目标路径"
	}
	w.edit(fromLabel, "", func(source string) error {
		if source == "" || upload && source == "-" {
			return fmt.Errorf("请填写%s", fromLabel)
		}
		w.edit(toLabel, "", func(destination string) error {
			if destination == "" || !upload && destination == "-" {
				return fmt.Errorf("请填写%s", toLabel)
			}
			src, dst := id+":"+source, destination
			if upload {
				src, dst = source, id+":"+destination
			}
			args := []string{"cp", "--node", node, "--", src, dst}
			w.terminalConfirmation("传输文件", src+" → "+dst, args, func() {
				if w.foreground(TerminalAction{Name: "cp", Args: []string{src, dst}, Options: map[string]string{"node": node}}) && after != nil {
					after(destination)
				}
			})
			return nil
		})
		return nil
	})
}
