package tui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"bupt.local/cli/internal/domain"
)

type specBundle struct {
	ID        string
	IsDefault bool
	Values    map[string]string // wire keys: "gpu", "cpu", "memory"
	Label     string
}

type specChoiceField struct {
	FlagKey string
	Type    string
	Label   string
	Default string
	Options []string
}

type specFixedField struct {
	Type  string
	Label string
	Value string
}

type specSchema struct {
	HasGroups  bool
	MultiGroup bool
	Bundles    []specBundle
	BundleKeys []string
	Choices    []specChoiceField
	Fixed      []specFixedField
}

var runtimeChoices = []exampleChoice{
	{"30m", "30 分钟（30m）"},
	{"1h", "1 小时（1h）"},
	{"2h", "2 小时（2h）"},
	{"3h", "3 小时（3h · 平台单次默认）"},
	{"6h", "6 小时（6h）"},
	{"12h", "12 小时（12h）"},
	{"24h", "24 小时（24h）"},
	{"__custom__", "自定义时长…"},
}

type cleanupOption struct {
	id, label, detail string
}

var cleanupOptions = []cleanupOption{
	{"release", "停止并释放算力", "推荐 · 到期停止计费，磁盘保留在回收站"},
	{"stop", "仅停机（继续计费）", "保留算力预留，继续按日计费"},
	{"none", "保留运行", "到期后不自动停机"},
}

func splitConstraintOptions(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func formatMiBValue(raw string) string {
	raw = strings.TrimSpace(raw)
	n, err := strconv.ParseFloat(raw, 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return raw
	}
	if n == 0 {
		return "0 MiB"
	}
	if n >= 1024 {
		gib := n / 1024.0
		// Show clean GiB when exact or up to 2 decimal places (e.g. 6144 -> 6 GiB, 1536 -> 1.5 GiB).
		if math.Abs(gib*100-math.Round(gib*100)) < 1e-6 {
			return strconv.FormatFloat(gib, 'f', -1, 64) + " GiB"
		}
	}
	return strconv.FormatFloat(n, 'f', -1, 64) + " MiB"
}

func formatGPUOption(raw string) string {
	raw = strings.TrimSpace(raw)
	parts := strings.Split(raw, ":")
	if len(parts) == 2 || len(parts) == 3 {
		if fraction, err := strconv.ParseFloat(parts[0], 64); err == nil && fraction > 0 && parts[1] != "" {
			name := parts[0] + " 张 " + parts[1]
			if len(parts) == 2 {
				return name
			}
			if _, err := strconv.ParseUint(parts[2], 10, 64); err == nil {
				return name + "（显存 " + formatMiBValue(parts[2]) + "）"
			}
		}
	}
	if n, err := strconv.ParseFloat(raw, 64); err == nil {
		if n == 0 {
			return "无 GPU"
		}
		return strconv.FormatFloat(n, 'f', -1, 64) + " 卡 GPU"
	}
	return "GPU " + raw
}

func formatConstraintValue(typ, raw string) string {
	raw = strings.TrimSpace(raw)
	switch typ {
	case "GPU":
		return formatGPUOption(raw)
	case "CPU":
		if _, err := strconv.ParseFloat(raw, 64); err == nil {
			return raw + " 核"
		}
		return raw
	case "Memory":
		return formatMiBValue(raw)
	case "AccelDisk":
		return formatMiBValue(raw)
	case "BindCPU":
		if strings.EqualFold(raw, "true") {
			return "是（绑定 CPU）"
		}
		if strings.EqualFold(raw, "false") {
			return "否"
		}
		return raw
	default:
		return raw
	}
}

func formatBundleSegment(typ, raw string) string {
	switch typ {
	case "GPU":
		return formatGPUOption(raw)
	case "CPU":
		return formatConstraintValue("CPU", raw) + " CPU"
	case "Memory":
		return formatMiBValue(raw) + " 内存"
	default:
		return constraintFieldLabel(typ) + " " + formatConstraintValue(typ, raw)
	}
}

func constraintFieldLabel(typ string) string {
	switch typ {
	case "GPU":
		return "GPU"
	case "CPU":
		return "CPU"
	case "Memory":
		return "内存"
	case "AccelDisk":
		return "加速磁盘"
	case "BindCPU":
		return "CPU 绑核"
	case "CPUArch":
		return "CPU 架构"
	default:
		return typ
	}
}

func constraintWireKey(typ string) string {
	switch typ {
	case "GPU":
		return "gpu"
	case "CPU":
		return "cpu"
	case "Memory":
		return "memory"
	case "AccelDisk":
		return "disk"
	case "BindCPU":
		return "bindCpu"
	case "CPUArch":
		return "cpuArch"
	default:
		return ""
	}
}

func parseSpecSchema(spec domain.Spec) specSchema {
	groups := constraintGroups(spec.Options["resourceConstraints"])
	if len(groups) == 0 {
		return specSchema{}
	}
	if len(groups) > 1 {
		return specSchema{HasGroups: true, MultiGroup: true}
	}
	var g specGroup
	for _, grp := range groups {
		g = grp
	}
	schema := specSchema{HasGroups: true}
	type fieldInfo struct {
		typ, val string
		opts     []string
	}
	byType := map[string]fieldInfo{}
	var order []string
	for _, c := range g.Constraints {
		if c.Type == "" {
			continue
		}
		byType[c.Type] = fieldInfo{typ: c.Type, val: strings.TrimSpace(c.Value), opts: splitConstraintOptions(c.Options)}
		order = append(order, c.Type)
	}

	// Match controller's aligned bundle rule (internal/control/resources.go:305-327).
	bundleTypes := []string{}
	count := -1
	aligned := true
	for _, typ := range []string{"GPU", "CPU", "Memory"} {
		f, ok := byType[typ]
		if !ok || len(f.opts) == 0 {
			continue
		}
		bundleTypes = append(bundleTypes, typ)
		if count < 0 {
			count = len(f.opts)
		} else if count != len(f.opts) {
			aligned = false
		}
	}
	inBundle := map[string]bool{}
	if aligned && len(bundleTypes) > 1 && count > 0 {
		for _, typ := range bundleTypes {
			inBundle[typ] = true
			if key := constraintWireKey(typ); key != "" {
				schema.BundleKeys = append(schema.BundleKeys, key)
			}
		}
		buildBundle := func(vals map[string]string, isDefault bool) specBundle {
			parts := make([]string, 0, len(bundleTypes))
			for _, typ := range bundleTypes {
				parts = append(parts, formatBundleSegment(typ, vals[constraintWireKey(typ)]))
			}
			return specBundle{
				IsDefault: isDefault,
				Values:    vals,
				Label:     strings.Join(parts, " · "),
			}
		}
		seen := map[string]bool{}
		bundleSignature := func(vals map[string]string) string {
			parts := make([]string, 0, len(bundleTypes))
			for _, typ := range bundleTypes {
				parts = append(parts, vals[constraintWireKey(typ)])
			}
			return strings.Join(parts, "|")
		}
		defVals := map[string]string{}
		for _, typ := range bundleTypes {
			defVals[constraintWireKey(typ)] = byType[typ].val
		}
		defSig := bundleSignature(defVals)
		hasDefInOptions := false
		for i := 0; i < count; i++ {
			vals := map[string]string{}
			for _, typ := range bundleTypes {
				vals[constraintWireKey(typ)] = byType[typ].opts[i]
			}
			sig := bundleSignature(vals)
			if sig == defSig {
				hasDefInOptions = true
			}
		}
		if !hasDefInOptions {
			seen[defSig] = true
			b := buildBundle(defVals, true)
			b.ID = "default"
			schema.Bundles = append(schema.Bundles, b)
		}
		for i := 0; i < count; i++ {
			vals := map[string]string{}
			for _, typ := range bundleTypes {
				vals[constraintWireKey(typ)] = byType[typ].opts[i]
			}
			sig := bundleSignature(vals)
			if seen[sig] {
				continue
			}
			seen[sig] = true
			b := buildBundle(vals, sig == defSig)
			b.ID = strconv.Itoa(i)
			schema.Bundles = append(schema.Bundles, b)
		}
	}

	preferredOrder := []string{"GPU", "CPU", "Memory", "AccelDisk", "BindCPU", "CPUArch"}
	orderedTypes := make([]string, 0, len(order))
	for _, typ := range preferredOrder {
		if _, ok := byType[typ]; ok {
			orderedTypes = append(orderedTypes, typ)
		}
	}
	for _, typ := range order {
		if !slices.Contains(orderedTypes, typ) {
			orderedTypes = append(orderedTypes, typ)
		}
	}
	for _, typ := range orderedTypes {
		if inBundle[typ] {
			continue
		}
		f := byType[typ]
		wire := constraintWireKey(typ)
		if len(f.opts) > 0 && wire != "" {
			opts := make([]string, 0, len(f.opts)+1)
			if f.val != "" && !slices.Contains(f.opts, f.val) {
				opts = append(opts, f.val)
			}
			for _, o := range f.opts {
				if !slices.Contains(opts, o) {
					opts = append(opts, o)
				}
			}
			schema.Choices = append(schema.Choices, specChoiceField{
				FlagKey: wire,
				Type:    typ,
				Label:   constraintFieldLabel(typ),
				Default: f.val,
				Options: opts,
			})
		} else {
			schema.Fixed = append(schema.Fixed, specFixedField{
				Type:  typ,
				Label: constraintFieldLabel(typ),
				Value: formatConstraintValue(typ, f.val),
			})
		}
	}
	return schema
}

func (s specSchema) selectedBundle(resources map[string]string) (specBundle, bool) {
	if len(s.Bundles) == 0 {
		return specBundle{}, false
	}
	anyOverride := false
	for _, k := range s.BundleKeys {
		if resources[k] != "" {
			anyOverride = true
			break
		}
	}
	if !anyOverride {
		for _, b := range s.Bundles {
			if b.IsDefault {
				return b, true
			}
		}
		return s.Bundles[0], true
	}
	for _, b := range s.Bundles {
		match := true
		for _, k := range s.BundleKeys {
			if v := resources[k]; v != "" && v != b.Values[k] {
				match = false
				break
			}
		}
		if match {
			return b, true
		}
	}
	return specBundle{}, false
}

func (s specSchema) applyBundle(resources map[string]string, b specBundle, keepDefaults bool) {
	for _, k := range s.BundleKeys {
		if b.IsDefault && !keepDefaults {
			delete(resources, k)
		} else {
			resources[k] = b.Values[k]
		}
	}
}

func parseOptionFloat(raw string) (float64, bool) {
	head, _, _ := strings.Cut(strings.TrimSpace(raw), ":")
	n, err := strconv.ParseFloat(head, 64)
	if err != nil || n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return 0, false
	}
	return n, true
}

func computeQuotaSummary(caps []domain.Capacity) (line string, instanceFull bool, instanceText string) {
	if len(caps) == 0 {
		return "", false, ""
	}
	var parts []string
	seen := map[string]bool{}
	for _, want := range []string{"实例", "GPU", "CPU", "内存"} {
		for _, c := range caps {
			if c.Resource != want || seen[want] {
				continue
			}
			seen[want] = true
			txt := c.Amounts()
			if want == "实例" {
				instanceText = txt
				if c.Limit != nil && *c.Limit >= 0 && c.Used != nil && *c.Used+1 > *c.Limit+1e-6 {
					instanceFull = true
					txt += "（已满）"
				}
			}
			parts = append(parts, want+" "+txt)
		}
	}
	if len(parts) == 0 {
		return "", false, ""
	}
	return "当前配额  " + strings.Join(parts, " · "), instanceFull, instanceText
}

func quotaExceedWarning(caps []domain.Capacity, values map[string]string) string {
	if len(caps) == 0 || len(values) == 0 {
		return ""
	}
	const eps = 1e-6
	var over []string
	check := func(resName, raw string, divisor float64, unit string) {
		if raw == "" {
			return
		}
		req, ok := parseOptionFloat(raw)
		if !ok || req <= eps {
			return
		}
		req /= divisor
		for _, c := range caps {
			if c.Resource != resName || c.Limit == nil || *c.Limit < 0 {
				continue
			}
			limit := *c.Limit
			if req > limit+eps {
				over = append(over, fmt.Sprintf("%s 上限 %s%s", resName, strconv.FormatFloat(limit, 'f', -1, 64), unit))
			} else if c.Used != nil {
				avail := max(0, limit-*c.Used)
				if req > avail+eps {
					over = append(over, fmt.Sprintf("%s 剩余 %s%s", resName, strconv.FormatFloat(avail, 'f', -1, 64), unit))
				}
			}
			return
		}
	}
	check("GPU", values["gpu"], 1, " 卡")
	check("CPU", values["cpu"], 1, " 核")
	check("内存", values["memory"], 1024, " GiB")
	if len(over) == 0 {
		return ""
	}
	return "超出配额（" + strings.Join(over, " / ") + "）"
}

func (w *workspace) pickRuntimeDuration(title, current string, apply func(string)) {
	selected := current
	inPresets := false
	for _, c := range runtimeChoices {
		if c.id == current {
			inPresets = true
			break
		}
	}
	if current != "" && !inPresets {
		selected = "__custom__"
	}
	w.picker(title, func() content {
		v := content{facts: []string{"选择本次运行上限（到期自动按清理策略处理），也可选择自定义时长。"}}
		for _, c := range runtimeChoices {
			choice := c
			detail := ""
			if choice.id == current {
				detail = "当前已选"
			} else if choice.id == "__custom__" && current != "" && !inPresets {
				detail = "当前 " + current
			}
			v.rows = append(v.rows, link(choice.id, choice.label, detail, "", func() {
				w.back()
				if choice.id == "__custom__" {
					w.edit("自定义运行时长（如 45m、90m、4h）", current, func(s string) error {
						apply(strings.TrimSpace(s))
						return nil
					})
					return
				}
				apply(choice.id)
			}))
		}
		return v
	})
	idx := slices.IndexFunc(runtimeChoices, func(c exampleChoice) bool { return c.id == selected })
	if idx >= 0 {
		w.move(idx)
	}
}

func (w *workspace) pickCleanupMode(current string, apply func(string)) {
	w.picker("选择到期自动处理", func() content {
		v := content{facts: []string{"到期后控制器自动执行以下动作（推荐「停止并释放算力」避免持续扣费）。"}}
		for _, opt := range cleanupOptions {
			o := opt
			detail := o.detail
			if o.id == current {
				detail = "当前已选 · " + detail
			}
			v.rows = append(v.rows, link(o.id, o.label, detail, "", func() {
				w.back()
				apply(o.id)
			}))
		}
		return v
	})
	idx := slices.IndexFunc(cleanupOptions, func(o cleanupOption) bool { return o.id == current })
	if idx >= 0 {
		w.move(idx)
	}
}

func (w *workspace) pickSpecBundle(d *draft, schema specSchema) {
	w.pickSpecBundleMode(d, schema, false)
}

func (w *workspace) pickSpecBundleMode(d *draft, schema specSchema, keepDefaults bool) {
	caps := w.effectiveCapacity(d)
	cur, hasCur := schema.selectedBundle(d.resources)
	w.picker("选择规格档位", func() content {
		v := content{facts: []string{"以下为学校当前模板实时提供的可选档位，选中后自动刷新日价估算。"}}
		if line, _, _ := computeQuotaSummary(caps); line != "" {
			v.facts = append(v.facts, line)
		}
		for _, b := range schema.Bundles {
			bundle := b
			var tags []string
			if hasCur && bundle.ID == cur.ID {
				tags = append(tags, "当前已选")
			}
			if bundle.IsDefault {
				tags = append(tags, "模板默认")
			}
			if d.group == "" {
				if warn := quotaExceedWarning(caps, bundle.Values); warn != "" {
					tags = append(tags, warn)
				}
			}
			v.rows = append(v.rows, link("bundle/"+bundle.ID, bundle.Label, strings.Join(tags, " · "), "", func() {
				w.back()
				schema.applyBundle(d.resources, bundle, keepDefaults)
				w.loadDraftQuote(d)
			}))
		}
		return v
	})
	if hasCur {
		idx := slices.IndexFunc(schema.Bundles, func(b specBundle) bool { return b.ID == cur.ID })
		if idx >= 0 {
			w.move(idx)
		}
	}
}

func (w *workspace) pickSpecChoiceField(d *draft, f specChoiceField) {
	w.pickSpecChoiceFieldMode(d, f, false)
}

func (w *workspace) pickSpecChoiceFieldMode(d *draft, f specChoiceField, keepDefaults bool) {
	caps := w.effectiveCapacity(d)
	current := d.resources[f.FlagKey]
	if current == "" {
		current = f.Default
	}
	w.picker("选择"+f.Label, func() content {
		v := content{facts: []string{"从学校当前模板提供的选项中选择" + f.Label + "。"}}
		for _, opt := range f.Options {
			val := opt
			var tags []string
			if val == current {
				tags = append(tags, "当前已选")
			}
			if val == f.Default {
				tags = append(tags, "模板默认")
			}
			if d.group == "" {
				if warn := quotaExceedWarning(caps, map[string]string{f.FlagKey: val}); warn != "" {
					tags = append(tags, warn)
				}
			}
			v.rows = append(v.rows, link(val, formatConstraintValue(f.Type, val), strings.Join(tags, " · "), "", func() {
				w.back()
				if val == f.Default && !keepDefaults {
					delete(d.resources, f.FlagKey)
				} else {
					d.resources[f.FlagKey] = val
				}
				w.loadDraftQuote(d)
			}))
		}
		return v
	})
	idx := slices.Index(f.Options, current)
	if idx >= 0 {
		w.move(idx)
	}
}

func (w *workspace) effectiveCapacity(d *draft) []domain.Capacity {
	if d != nil && len(d.capacity) > 0 {
		return d.capacity
	}
	return w.report.Capacity
}

// specEstimatePicker lets users compare live daily prices across the template's
// actual selectable bundles/options without typing raw resource strings.
func (w *workspace) specEstimatePicker(s domain.Spec) {
	schema := parseSpecSchema(s)
	if !schema.HasGroups || schema.MultiGroup || (len(schema.Bundles) == 0 && len(schema.Choices) == 0) {
		w.estimate(&draft{spec: s})
		return
	}
	d := &draft{spec: s, resources: map[string]string{}, capacity: w.report.Capacity}
	p := &page{
		title:   "按档位查日价 · " + strings.TrimSpace(s.Name+" "+s.Version),
		command: cmdline("compute", "catalog", "estimate", "--spec-id", string(s.ID)),
		build: func() content {
			v := content{facts: []string{"选择不同规格档位，实时向学校查询每日积分报价。"}}
			if d.quote != nil {
				v.facts = append(v.facts, d.quote.label())
			}
			v.rows = append(v.rows, sectionHeader("est-spec", "选择规格"))
			if len(schema.Bundles) > 0 {
				cur, _ := schema.selectedBundle(d.resources)
				detail := cur.Label
				if cur.IsDefault {
					detail += "（模板默认）"
				}
				r := link("bundle", "规格档位", detail, "", func() { w.pickSpecBundle(d, schema) })
				r.verb = "选择"
				v.rows = append(v.rows, r)
			}
			for _, ch := range schema.Choices {
				field := ch
				val := d.resources[field.FlagKey]
				if val == "" {
					val = field.Default
				}
				detail := formatConstraintValue(field.Type, val)
				if d.resources[field.FlagKey] == "" {
					detail += "（模板默认）"
				}
				r := link("choice/"+field.FlagKey, field.Label, detail, "", func() { w.pickSpecChoiceField(d, field) })
				r.verb = "选择"
				v.rows = append(v.rows, r)
			}
			v.rows = append(v.rows,
				sectionHeader("est-go", "下一步"),
				primaryLink("create", "按此规格新建服务器…", "带着所选规格进入新建服务器表单", cmdline("compute", "instance", "create", "NAME", "--spec-id", string(s.ID)), func() {
					w.createFormWithResources(s, d.resources)
				}),
				link("refresh-est", "重新查询报价", "再次向学校拉取当前配置的实时日价", cmdline("compute", "catalog", "estimate", "--spec-id", string(s.ID)), func() { w.loadDraftQuote(d) }),
			)
			return v
		},
	}
	w.push(p)
	w.attachDraftQuote(p, d)
}

// resizeNodeForm loads the instance's live template spec and offers choice-based
// resource resizing (plus QEMU disk expansion when supported), avoiding free-text
// CPU/GPU/Memory inputs.
func (w *workspace) resizeNodeForm(i domain.Instance, n domain.Node) {
	canResize := (!i.Reserved || i.ReserveType == "no") && slices.Contains([]string{"stopped", "approved", "pending_approval", "queuing", "reserve_queuing"}, i.State)
	canGrow := n.Type == "qemu" && (i.State == "stopped" || i.State == "approved")
	target, nodeID := string(i.ID), string(n.ID)
	if !canResize || i.SpecID == "" {
		w.contextAction("调整节点规格", "指定 QEMU 磁盘的目标总容量", []string{"compute", "instance", "resize"}, "--node="+nodeID, target).open()
		return
	}
	d := &draft{spec: domain.Spec{ID: i.SpecID}, resources: map[string]string{}, capacity: w.report.Capacity}
	p := queryPage(w, "调整节点规格", cmdline("compute", "instance", "resize", "--node="+nodeID, target), "spec.show", map[string]any{"target": i.SpecID}, true, func(spec domain.Spec) content {
		d.spec = spec
		schema := parseSpecSchema(spec)
		v := content{facts: []string{"服务器 " + i.Name + " · 节点 " + n.Name}}
		if cur := resourceSummary(n.Resources); cur != "" {
			v.facts = append(v.facts, "当前配置  "+cur)
		}
		if d.quote != nil {
			v.facts = append(v.facts, d.quote.label())
		}
		if len(schema.Bundles) == 0 && len(schema.Choices) == 0 {
			v.facts = append(v.facts, "当前模板未开放可调规格选项。")
			if canGrow {
				v.rows = append(v.rows, w.contextAction("扩容 QEMU 磁盘", "输入目标磁盘总容量（GB）", []string{"compute", "instance", "resize"}, "--node="+nodeID, target))
			}
			return v
		}
		v.rows = append(v.rows, sectionHeader("resize-pick", "选择目标规格（模板实时选项）"))
		if len(schema.Bundles) > 0 {
			detail := "点击选择目标档位"
			if len(d.resources) > 0 {
				if cur, ok := schema.selectedBundle(d.resources); ok {
					detail = cur.Label
				}
			}
			r := link("bundle", "规格档位", detail, "", func() { w.pickSpecBundleMode(d, schema, true) })
			r.verb = "选择"
			v.rows = append(v.rows, r)
		}
		for _, ch := range schema.Choices {
			field := ch
			val := d.resources[field.FlagKey]
			detail := "保持当前（回车选择）"
			if val != "" {
				detail = formatConstraintValue(field.Type, val)
			}
			r := link("choice/"+field.FlagKey, field.Label, detail, "", func() { w.pickSpecChoiceFieldMode(d, field, true) })
			r.verb = "选择"
			v.rows = append(v.rows, r)
		}
		args := []string{"compute", "instance", "resize", "--node=" + nodeID}
		vals := map[string]string{"node": nodeID}
		var summary []string
		if len(schema.Bundles) > 0 {
			if cur, ok := schema.selectedBundle(d.resources); ok {
				summary = append(summary, cur.Label)
			}
		}
		for _, ch := range schema.Choices {
			if val := d.resources[ch.FlagKey]; val != "" {
				summary = append(summary, ch.Label+" "+formatConstraintValue(ch.Type, val))
			}
		}
		for _, k := range orderedKeys(d.resources) {
			if val := d.resources[k]; val != "" {
				vals[k] = val
				args = append(args, "--"+k+"="+val)
				if len(summary) == 0 {
					summary = append(summary, k+"="+val)
				}
			}
		}
		args = append(args, "--", target)
		v.rows = append(v.rows, sectionHeader("resize-go", "提交改配"))
		v.rows = append(v.rows, primaryLink("apply-resize", "核对并调整规格", "预览后确认提交给学校平台", cmdline(args...), func() {
			if len(d.resources) == 0 {
				w.notice = "请先选择一个与当前不同的目标规格档位"
				return
			}
			op := formOperations["compute instance resize"]
			req, err := formParams(op.form([]string{"compute", "instance", "resize"}), []string{target}, vals)
			if err != nil {
				w.notice = err.Error()
				return
			}
			req.command = args
			w.reviewForm(req, true, "调整节点规格", "服务器  "+i.Name+" · 节点 "+n.Name, "目标规格  "+strings.Join(summary, " · "))
		}))
		if canGrow {
			v.rows = append(v.rows, sectionHeader("resize-disk", "磁盘扩容"),
				w.contextAction("扩容 QEMU 磁盘", "单独输入目标磁盘总容量（GB）", []string{"compute", "instance", "resize"}, "--node="+nodeID, target))
		}
		return v
	})
	w.push(p)
	w.attachDraftQuote(p, d)
}
